package web

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"z-ui/internal/database/dbtest"
	"z-ui/internal/web/global"

	"github.com/gin-gonic/gin"
	"github.com/robfig/cron/v3"
)

// newTestEngine builds the real panel router on a throwaway database.
func newTestEngine(t *testing.T) *gin.Engine {
	t.Helper()
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "z-ui.db"))

	previous := global.GetWebServer()
	s := NewServer()
	s.cron = cron.New(cron.WithLocation(time.Local), cron.WithSeconds())
	global.SetWebServer(s)
	t.Cleanup(func() {
		s.cancel()
		global.SetWebServer(previous)
	})

	engine, err := s.initRouter()
	if err != nil {
		t.Fatalf("init router: %v", err)
	}
	return engine
}

// Z-LK has no panel session: if the zenlace routes ever end up behind the login
// or CSRF middleware, enrollment answers 404/403 and every proxy stays unlinked.
func TestZenlaceRoutesBypassPanelAuthButAPIDoesNot(t *testing.T) {
	engine := newTestEngine(t)
	do := func(method, path, body string, header map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		for k, v := range header {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w
	}

	enroll := do(http.MethodPost, "/zenlace/enroll", `{"tokenId":"x","tokenSecret":"y","instanceId":"i"}`,
		map[string]string{"Content-Type": "application/json"})
	if enroll.Code != http.StatusUnauthorized || !strings.Contains(enroll.Body.String(), "msg") {
		t.Fatalf("enroll with a bad token: got %d %q, want 401 with a msg", enroll.Code, enroll.Body.String())
	}

	socket := do(http.MethodGet, "/zenlace/ws", "", map[string]string{"Authorization": "Bearer 1.nope"})
	if socket.Code != http.StatusUnauthorized {
		t.Fatalf("socket with a bad credential: got %d, want 401", socket.Code)
	}

	list := do(http.MethodGet, "/panel/api/proxies/list", "", map[string]string{"X-Requested-With": "XMLHttpRequest"})
	if list.Code != http.StatusUnauthorized {
		t.Fatalf("proxies list without a session: got %d, want 401", list.Code)
	}
}
