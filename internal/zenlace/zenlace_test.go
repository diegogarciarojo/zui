package zenlace

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"z-ui/internal/database/dbtest"

	"github.com/gin-gonic/gin"
	ws "github.com/gorilla/websocket"
)

func newPanel(t *testing.T) (*Hub, *httptest.Server) {
	t.Helper()
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "z-ui.db"))
	gin.SetMode(gin.TestMode)
	h := NewHub()
	r := gin.New()
	r.POST("/base/zenlace/enroll", h.EnrollHandler)
	r.GET("/base/zenlace/ws", h.SocketHandler)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return h, srv
}

type enrollAnswer struct {
	ProxyId    int    `json:"proxyId"`
	Credential string `json:"credential"`
	Msg        string `json:"msg"`
}

func enroll(t *testing.T, srv *httptest.Server, token, instance string) (int, enrollAnswer) {
	t.Helper()
	p, err := DecodeToken(token)
	if err != nil {
		t.Fatalf("decode token: %v", err)
	}
	body, _ := json.Marshal(EnrollRequest{TokenID: p.ID, TokenSecret: p.Secret, InstanceID: instance, Username: "Steve"})
	resp, err := http.Post(srv.URL+"/base/zenlace/enroll", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var a enrollAnswer
	_ = json.NewDecoder(resp.Body).Decode(&a)
	return resp.StatusCode, a
}

func dial(srv *httptest.Server, id int, cred string) (*ws.Conn, *http.Response, error) {
	h := http.Header{}
	h.Set("Authorization", "Bearer "+strconv.Itoa(id)+"."+cred)
	return ws.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/base/zenlace/ws", h)
}

func TestTokenRoundTripMatchesPluginFormat(t *testing.T) {
	tok := EncodeToken(TokenPayload{URL: "https://p.example:2053/x/", ID: "id", Secret: "s", Pin: ""})
	if !strings.HasPrefix(tok, "zlk1.") || strings.ContainsAny(tok, "+/=") {
		t.Fatalf("token %q is not zlk1.<base64url>", tok)
	}
	p, err := DecodeToken(tok)
	if err != nil || p.URL != "https://p.example:2053/x/" || p.ID != "id" || p.Secret != "s" {
		t.Fatalf("decoded %+v, %v", p, err)
	}
}

func TestEnrollRejectsExpiredAndReplacedTokens(t *testing.T) {
	_, srv := newPanel(t)
	old, _, err := GenerateToken(time.Hour, srv.URL+"/base/", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := GenerateToken(time.Hour, srv.URL+"/base/", ""); err != nil {
		t.Fatal(err)
	}
	if code, _ := enroll(t, srv, old, "i-1"); code != http.StatusUnauthorized {
		t.Fatalf("replaced token answered %d, want 401", code)
	}
	short, _, _ := GenerateToken(time.Nanosecond, srv.URL+"/base/", "")
	time.Sleep(1100 * time.Millisecond)
	if code, _ := enroll(t, srv, short, "i-1"); code != http.StatusUnauthorized {
		t.Fatalf("expired token answered %d, want 401", code)
	}
}

func TestTokenIsReusableAndReenrollKeepsTheProxy(t *testing.T) {
	_, srv := newPanel(t)
	tok, _, _ := GenerateToken(time.Hour, srv.URL+"/base/", "")
	code, first := enroll(t, srv, tok, "i-1")
	if code != http.StatusOK || first.ProxyId == 0 || first.Credential == "" {
		t.Fatalf("enroll: %d %+v", code, first)
	}
	_, other := enroll(t, srv, tok, "i-2")
	_, again := enroll(t, srv, tok, "i-1")
	if other.ProxyId == first.ProxyId {
		t.Fatal("a second instance reused the first proxy")
	}
	if again.ProxyId != first.ProxyId || again.Credential == first.Credential {
		t.Fatalf("re-enroll: id %d (want %d), credential rotated=%v", again.ProxyId, first.ProxyId, again.Credential != first.Credential)
	}
	if _, resp, err := dial(srv, first.ProxyId, first.Credential); err == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatal("the replaced credential still opens the link")
	}
}

func TestCommandRoundTripAndUnlinkRevokes(t *testing.T) {
	h, srv := newPanel(t)
	tok, _, _ := GenerateToken(time.Hour, srv.URL+"/base/", "")
	_, a := enroll(t, srv, tok, "i-1")

	conn, _, err := dial(srv, a.ProxyId, a.Credential)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	// Fake Z-LK: answer every cmd with a result carrying the same id.
	go func() {
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var m map[string]any
			_ = json.Unmarshal(data, &m)
			if m["t"] == "cmd" {
				_ = conn.WriteJSON(map[string]any{"t": "result", "id": m["id"], "ok": true, "lines": []string{"echo " + m["line"].(string)}})
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := h.Command(ctx, a.ProxyId, "activeHours")
	if err != nil {
		t.Fatalf("command: %v", err)
	}
	if !strings.Contains(string(res), "echo activeHours") {
		t.Fatalf("result %s", res)
	}

	// A wrong credential is a plain 401 the plugin keeps retrying.
	if _, resp, err := dial(srv, a.ProxyId, "nope"); err == nil || resp.Header.Get(RevokedHeader) != "" {
		t.Fatalf("wrong credential: err=%v revoked header=%q", err, resp.Header.Get(RevokedHeader))
	}

	if err := MarkUnlinked(a.ProxyId, time.Now()); err != nil {
		t.Fatal(err)
	}
	h.Unlink(a.ProxyId)
	_, resp, err := dial(srv, a.ProxyId, a.Credential)
	if err == nil || resp.StatusCode != http.StatusUnauthorized || resp.Header.Get(RevokedHeader) != "revoked" {
		t.Fatalf("after unlink: err=%v status=%v header=%q", err, resp.StatusCode, resp.Header.Get(RevokedHeader))
	}
}
