package zenlace

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"z-ui/internal/logger"

	"github.com/gin-gonic/gin"
	ws "github.com/gorilla/websocket"
)

// RevokedHeader marks a 401 that means "unlinked", not "try again later".
const RevokedHeader = "X-Zenlace"

var upgrader = ws.Upgrader{
	ReadBufferSize:  16 << 10,
	WriteBufferSize: 16 << 10,
	// Z-LK is not a browser and sends no Origin; a browser page must not dial in.
	CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == "" },
}

// enrollLimiter allows a few failed enrollments per IP every 10 minutes.
type enrollLimiter struct {
	mu    sync.Mutex
	fails map[string][]time.Time
}

const (
	enrollWindow   = 10 * time.Minute
	enrollMaxFails = 5
)

func (l *enrollLimiter) blocked(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	recent := l.fails[ip][:0]
	for _, t := range l.fails[ip] {
		if now.Sub(t) < enrollWindow {
			recent = append(recent, t)
		}
	}
	l.fails[ip] = recent
	return len(recent) >= enrollMaxFails
}

func (l *enrollLimiter) fail(ip string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fails[ip] = append(l.fails[ip], now)
}

var limiter = &enrollLimiter{fails: map[string][]time.Time{}}

// EnrollHandler answers POST <base>/zenlace/enroll.
func (h *Hub) EnrollHandler(c *gin.Context) {
	ip := c.ClientIP()
	now := time.Now()
	if limiter.blocked(ip, now) {
		c.JSON(http.StatusTooManyRequests, gin.H{"msg": "too many failed attempts, try again in 10 minutes"})
		return
	}
	var req EnrollRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.TokenID == "" || req.TokenSecret == "" {
		c.JSON(http.StatusBadRequest, gin.H{"msg": "malformed enrollment request"})
		return
	}
	id, credential, err := Enroll(req, now)
	if err != nil {
		if errors.Is(err, ErrTokenInvalid) {
			limiter.fail(ip, now)
			logger.Warningf("zenlace: rejected enrollment from %s (%s)", ip, req.Username)
			c.JSON(http.StatusUnauthorized, gin.H{"msg": "zenlace token expired or invalid"})
			return
		}
		logger.Error("zenlace enroll:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "panel error"})
		return
	}
	h.Kick(id)
	logger.Infof("zenlace: proxy %d (%s) enrolled from %s", id, req.Username, ip)
	c.JSON(http.StatusOK, gin.H{"proxyId": id, "credential": credential, "panelName": "Z-UI"})
}

// SocketHandler answers GET <base>/zenlace/ws.
func (h *Hub) SocketHandler(c *gin.Context) {
	proxy, revoked, err := Authenticate(c.GetHeader("Authorization"))
	if err != nil {
		if revoked {
			c.Header(RevokedHeader, "revoked")
			c.String(http.StatusUnauthorized, "revoked")
			return
		}
		c.String(http.StatusUnauthorized, "unauthorized")
		return
	}
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	h.Attach(conn, proxy.Id, c.ClientIP())
}
