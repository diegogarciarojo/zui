package vcapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// fakeVC answers like api.2b2t.vc; once `down` is set every endpoint returns 204,
// which the real API does while its collectors restart.
func fakeVC(t *testing.T, down *atomic.Bool) *Cache {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/queue":
			_, _ = w.Write([]byte(`{"prio":12,"regular":431,"time":"2026-12-02T18:00:00Z"}`))
		case "/queue/eta-equation":
			_, _ = w.Write([]byte(`{"factor":181.5,"pow":0.92}`))
		case "/limits/session-time-limit":
			_, _ = w.Write([]byte(`{"hours":6}`))
		case "/tablist/info":
			_, _ = w.Write([]byte(`{"count":2,"players":[
				{"playerName":"A","uuid":"0f3b4c1e-1111-2222-3333-444455556666","prio":true,"bot":false},
				{"playerName":"B","uuid":"aaaabbbbccccddddeeeeffff00001111","prio":false,"bot":false}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return NewCache(&Client{BaseURL: srv.URL + "/", HTTP: srv.Client()})
}

func TestCacheParsesTheAPIAndKeepsLastGoodValuesOn204(t *testing.T) {
	var down atomic.Bool
	c := fakeVC(t, &down)
	ctx := context.Background()

	if err := c.RefreshQueue(ctx); err != nil {
		t.Fatalf("RefreshQueue: %v", err)
	}
	if err := c.RefreshSlow(ctx); err != nil {
		t.Fatalf("RefreshSlow: %v", err)
	}
	s := c.Snapshot()
	if s.Queue == nil || s.Queue.Regular != 431 || s.Queue.Prio != 12 {
		t.Fatalf("queue = %+v, want regular 431 prio 12", s.Queue)
	}
	if s.Equation == nil || s.Equation.Factor != 181.5 || s.Equation.Pow != 0.92 {
		t.Fatalf("equation = %+v", s.Equation)
	}
	if s.SessionLimitH != 6 || s.TablistPlayers != 2 {
		t.Fatalf("session limit %d h, tablist %d players; want 6 and 2", s.SessionLimitH, s.TablistPlayers)
	}

	// Z-LK reports dashed UUIDs and 2b2t.vc may not: both spellings must match.
	if prio, known := c.TablistPrio("0F3B4C1E111122223333444455556666"); !known || !prio {
		t.Fatalf("prio player: prio=%v known=%v", prio, known)
	}
	if prio, known := c.TablistPrio("aaaabbbb-cccc-dddd-eeee-ffff00001111"); !known || prio {
		t.Fatalf("regular player: prio=%v known=%v", prio, known)
	}
	if _, known := c.TablistPrio("ffffffff-ffff-ffff-ffff-ffffffffffff"); known {
		t.Fatal("an offline player was reported as known")
	}

	down.Store(true)
	if err := c.RefreshQueue(ctx); !errors.Is(err, ErrNoData) {
		t.Fatalf("RefreshQueue on 204: err = %v, want ErrNoData", err)
	}
	if err := c.RefreshSlow(ctx); !errors.Is(err, ErrNoData) {
		t.Fatalf("RefreshSlow on 204: err = %v, want ErrNoData", err)
	}
	after := c.Snapshot()
	if after.Queue == nil || after.Queue.Regular != 431 || after.Equation.Factor != 181.5 || after.SessionLimitH != 6 {
		t.Fatalf("a 204 wiped the cached values: %+v", after)
	}
	if prio, known := c.TablistPrio("0f3b4c1e-1111-2222-3333-444455556666"); !known || !prio {
		t.Fatal("a 204 tablist dropped the known prio flags")
	}
}
