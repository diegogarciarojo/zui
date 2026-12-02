package zenlace

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"z-ui/internal/bw"
	"z-ui/internal/database"
	"z-ui/internal/database/model"
	"z-ui/internal/logger"

	ws "github.com/gorilla/websocket"
)

const (
	writeWait    = 15 * time.Second
	pingPeriod   = 30 * time.Second
	readDeadline = 90 * time.Second
	// maxMessage bounds one frame; the command tree of a large install is the biggest.
	maxMessage   = 8 << 20
	maxAvatar    = 256 << 10
	stateDBEvery = 30 * time.Second
	// CloseRevoked tells Z-LK the user unlinked it (ZenlaceClient: 4401 "revoked").
	CloseRevoked = 4401
)

// Live is the in-memory view of one proxy, fed by its zenlace.
type Live struct {
	LinkUp           bool         `json:"linkUp"`
	RemoteIP         string       `json:"remoteIp"`
	ConnectedAt      int64        `json:"connectedAt"`
	StateAt          int64        `json:"stateAt"`
	State            bw.LiveState `json:"-"`
	RawState         json.RawMessage
	HasState         bool   `json:"-"`
	LastDisconnect   int64  `json:"lastDisconnect"`
	DisconnectClass  string `json:"disconnectClass"`
	DisconnectReason string `json:"disconnectReason"`
	ConnectFailures  int    `json:"connectFailures"`
	IdleSince        int64  `json:"idleSince"`
}

// Event is what the hub reports to its listener (betterWaking).
type Event struct {
	ProxyId int
	Kind    string
	Data    map[string]any
	At      time.Time
}

type session struct {
	proxyId  int
	conn     *ws.Conn
	send     chan []byte
	done     chan struct{}
	once     sync.Once
	mu       sync.Mutex
	pending  map[string]chan json.RawMessage
	lastSave time.Time
}

func (s *session) close() {
	s.once.Do(func() { close(s.done) })
}

// Hub holds every connected proxy.
type Hub struct {
	mu       sync.RWMutex
	sessions map[int]*session
	live     map[int]*Live
	seq      atomic.Int64

	// OnEvent and OnChange are set once at start-up.
	OnEvent  func(Event)
	OnChange func()
}

func NewHub() *Hub {
	return &Hub{sessions: map[int]*session{}, live: map[int]*Live{}}
}

var defaultHub = NewHub()

func Default() *Hub { return defaultHub }

func (h *Hub) changed() {
	if h.OnChange != nil {
		h.OnChange()
	}
}

func (h *Hub) liveOf(id int) *Live {
	l := h.live[id]
	if l == nil {
		l = &Live{}
		h.live[id] = l
	}
	return l
}

// Snapshot copies the live view of a proxy.
func (h *Hub) Snapshot(id int) (Live, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	l := h.live[id]
	if l == nil {
		return Live{}, false
	}
	return *l, true
}

// Counts returns how many proxies hold a live link and how many of those are in-game.
func (h *Hub) Counts() (linked, inGame int) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for id := range h.sessions {
		linked++
		if l := h.live[id]; l != nil && l.HasState && l.State.Online {
			inGame++
		}
	}
	return linked, inGame
}

func (h *Hub) Connected(id int) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.sessions[id] != nil
}

// RestoreState seeds the live view from the database after a panel restart;
// the link itself stays down until the proxy dials in.
func (h *Hub) RestoreState(id int, raw string, at int64) {
	if raw == "" {
		return
	}
	var st bw.LiveState
	if json.Unmarshal([]byte(raw), &st) != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	l := h.liveOf(id)
	if !l.HasState {
		l.State, l.RawState, l.HasState, l.StateAt = st, json.RawMessage(raw), true, at
	}
}

// Attach takes over an upgraded connection of an authenticated proxy.
func (h *Hub) Attach(conn *ws.Conn, proxyId int, remoteIP string) {
	s := &session{proxyId: proxyId, conn: conn, send: make(chan []byte, 64),
		done: make(chan struct{}), pending: map[string]chan json.RawMessage{}}
	h.mu.Lock()
	if old := h.sessions[proxyId]; old != nil {
		old.close()
	}
	h.sessions[proxyId] = s
	l := h.liveOf(proxyId)
	l.LinkUp, l.RemoteIP, l.ConnectedAt = true, remoteIP, time.Now().Unix()
	h.mu.Unlock()
	h.changed()
	logger.Infof("zenlace: proxy %d linked from %s", proxyId, remoteIP)

	h.sendTo(s, map[string]any{"t": "welcome", "panelName": "Z-UI", "time": time.Now().Unix()})
	go h.writeLoop(s)
	h.readLoop(s)
}

func (h *Hub) writeLoop(s *session) {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = s.conn.Close()
	}()
	for {
		select {
		case <-s.done:
			return
		case msg := <-s.send:
			_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := s.conn.WriteMessage(ws.TextMessage, msg); err != nil {
				s.close()
				return
			}
		case <-ticker.C:
			_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := s.conn.WriteMessage(ws.PingMessage, nil); err != nil {
				s.close()
				return
			}
		}
	}
}

func (h *Hub) readLoop(s *session) {
	defer h.drop(s)
	s.conn.SetReadLimit(maxMessage)
	_ = s.conn.SetReadDeadline(time.Now().Add(readDeadline))
	s.conn.SetPongHandler(func(string) error {
		return s.conn.SetReadDeadline(time.Now().Add(readDeadline))
	})
	for {
		_, data, err := s.conn.ReadMessage()
		if err != nil {
			return
		}
		_ = s.conn.SetReadDeadline(time.Now().Add(readDeadline))
		h.handle(s, data)
		select {
		case <-s.done:
			return
		default:
		}
	}
}

func (h *Hub) drop(s *session) {
	s.close()
	h.mu.Lock()
	if h.sessions[s.proxyId] == s {
		delete(h.sessions, s.proxyId)
		h.liveOf(s.proxyId).LinkUp = false
	}
	h.mu.Unlock()
	s.mu.Lock()
	for id, ch := range s.pending {
		close(ch)
		delete(s.pending, id)
	}
	s.mu.Unlock()
	logger.Infof("zenlace: proxy %d link closed", s.proxyId)
	h.changed()
}

func (h *Hub) sendTo(s *session, msg any) bool {
	raw, err := json.Marshal(msg)
	if err != nil {
		return false
	}
	select {
	case s.send <- raw:
		return true
	case <-s.done:
		return false
	case <-time.After(writeWait):
		return false
	}
}

type inbound struct {
	T             string          `json:"t"`
	Id            string          `json:"id"`
	Kind          string          `json:"kind"`
	At            int64           `json:"at"`
	Data          map[string]any  `json:"data"`
	State         json.RawMessage `json:"state"`
	Hash          string          `json:"hash"`
	Png           string          `json:"png"`
	Tree          json.RawMessage `json:"tree"`
	InstanceId    string          `json:"instanceId"`
	PluginVersion string          `json:"pluginVersion"`
	ZenithVersion string          `json:"zenithVersion"`
	McVersion     string          `json:"mcVersion"`
	TreeHash      string          `json:"treeHash"`
}

func (h *Hub) handle(s *session, data []byte) {
	var m inbound
	if json.Unmarshal(data, &m) != nil {
		return
	}
	db := database.GetDB()
	switch m.T {
	case "hello":
		db.Model(&model.Proxy{}).Where("id = ?", s.proxyId).Updates(map[string]any{
			"plugin_version": m.PluginVersion, "zenith_version": m.ZenithVersion,
			"mc_version": m.McVersion, "tree_hash": m.TreeHash, "last_seen": time.Now().Unix(),
		})
		var n int64
		db.Model(&model.CommandTree{}).Where("hash = ?", m.TreeHash).Count(&n)
		if n == 0 && m.TreeHash != "" {
			h.sendTo(s, map[string]any{"t": "getTree", "id": "tree-" + strconv.FormatInt(h.seq.Add(1), 10)})
		}
	case "state":
		h.onState(s, m.State)
	case "event":
		h.onEvent(s, m)
	case "avatar":
		png, err := base64.StdEncoding.DecodeString(m.Png)
		if err == nil && len(png) > 0 && len(png) <= maxAvatar {
			db.Model(&model.Proxy{}).Where("id = ?", s.proxyId).
				Updates(map[string]any{"avatar": png, "avatar_hash": m.Hash})
			h.changed()
		}
	case "tree":
		h.saveTree(m)
		h.deliver(s, m.Id, data)
	case "result":
		h.deliver(s, m.Id, data)
	}
}

func (h *Hub) onState(s *session, raw json.RawMessage) {
	var st bw.LiveState
	if len(raw) == 0 || json.Unmarshal(raw, &st) != nil {
		return
	}
	now := time.Now()
	h.mu.Lock()
	l := h.liveOf(s.proxyId)
	wasConnected := l.HasState && l.State.Connected
	l.State, l.RawState, l.HasState, l.StateAt = st, append(json.RawMessage(nil), raw...), true, now.Unix()
	if st.Connected {
		l.IdleSince = 0
	} else if wasConnected || l.IdleSince == 0 {
		l.IdleSince = now.Unix()
	}
	if st.Online {
		l.ConnectFailures = 0
	}
	h.mu.Unlock()
	if now.Sub(s.lastSave) >= stateDBEvery {
		s.lastSave = now
		updates := map[string]any{"state": string(raw), "last_seen": now.Unix()}
		if st.Username != "" {
			updates["username"] = st.Username
		}
		if st.UUID != "" {
			updates["uuid"] = st.UUID
		}
		database.GetDB().Model(&model.Proxy{}).Where("id = ?", s.proxyId).Updates(updates)
	}
	h.changed()
}

func (h *Hub) onEvent(s *session, m inbound) {
	at := time.Now()
	if m.At > 0 && abs64(m.At-at.Unix()) < 600 {
		at = time.Unix(m.At, 0)
	}
	class, _ := m.Data["class"].(string)
	h.mu.Lock()
	l := h.liveOf(s.proxyId)
	switch m.Kind {
	case "disconnect":
		l.LastDisconnect, l.DisconnectClass = at.Unix(), class
		l.DisconnectReason, _ = m.Data["reason"].(string)
	case "loginFailed":
		l.ConnectFailures++
	case "online":
		l.ConnectFailures = 0
	case "connect":
		l.DisconnectClass = ""
	}
	h.mu.Unlock()
	detail, _ := json.Marshal(m.Data)
	database.GetDB().Create(&model.ProxyEvent{ProxyId: s.proxyId, At: at.Unix(),
		Source: model.EventSourcePlugin, Kind: m.Kind, Class: class, Detail: string(detail)})
	if h.OnEvent != nil {
		h.OnEvent(Event{ProxyId: s.proxyId, Kind: m.Kind, Data: m.Data, At: at})
	}
	h.changed()
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func (h *Hub) saveTree(m inbound) {
	if len(m.Tree) == 0 {
		return
	}
	var t struct {
		Hash string `json:"hash"`
	}
	if json.Unmarshal(m.Tree, &t) != nil || t.Hash == "" {
		return
	}
	row := model.CommandTree{Hash: t.Hash, ZenithVersion: m.ZenithVersion, Tree: string(m.Tree), UpdatedAt: time.Now().Unix()}
	db := database.GetDB()
	var n int64
	db.Model(&model.CommandTree{}).Where("hash = ?", t.Hash).Count(&n)
	if n == 0 {
		db.Create(&row)
	}
}

func (h *Hub) deliver(s *session, id string, data []byte) {
	if id == "" {
		return
	}
	s.mu.Lock()
	ch := s.pending[id]
	delete(s.pending, id)
	s.mu.Unlock()
	if ch != nil {
		ch <- append([]byte(nil), data...)
	}
}

var ErrNotLinked = errors.New("the proxy is not connected to the panel")

// Request sends a message with a fresh id and waits for the plugin's answer.
func (h *Hub) Request(ctx context.Context, proxyId int, msg map[string]any) (json.RawMessage, error) {
	h.mu.RLock()
	s := h.sessions[proxyId]
	h.mu.RUnlock()
	if s == nil {
		return nil, ErrNotLinked
	}
	id := strconv.FormatInt(h.seq.Add(1), 10)
	ch := make(chan json.RawMessage, 1)
	s.mu.Lock()
	s.pending[id] = ch
	s.mu.Unlock()
	msg["id"] = id
	if !h.sendTo(s, msg) {
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		return nil, ErrNotLinked
	}
	select {
	case res, ok := <-ch:
		if !ok {
			return nil, ErrNotLinked
		}
		return res, nil
	case <-ctx.Done():
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		return nil, ctx.Err()
	}
}

// Command runs one ZenithProxy command line, exactly as typed in Discord.
func (h *Hub) Command(ctx context.Context, proxyId int, line string) (json.RawMessage, error) {
	return h.Request(ctx, proxyId, map[string]any{"t": "cmd", "line": line})
}

// Directive sends one betterWaking directive (architecture §6.6).
func (h *Hub) Directive(ctx context.Context, proxyId int, kind string, args map[string]any) (json.RawMessage, error) {
	msg := map[string]any{"t": "dir", "kind": kind}
	for k, v := range args {
		msg[k] = v
	}
	return h.Request(ctx, proxyId, msg)
}

func (h *Hub) RequestTree(ctx context.Context, proxyId int) (json.RawMessage, error) {
	return h.Request(ctx, proxyId, map[string]any{"t": "getTree"})
}

// AskState asks the plugin for a fresh state message (no answer expected).
func (h *Hub) AskState(proxyId int) {
	h.mu.RLock()
	s := h.sessions[proxyId]
	h.mu.RUnlock()
	if s != nil {
		h.sendTo(s, map[string]any{"t": "getState"})
	}
}

// Unlink tells a connected proxy it was removed and closes its link.
func (h *Hub) Unlink(proxyId int) {
	h.mu.Lock()
	s := h.sessions[proxyId]
	delete(h.sessions, proxyId)
	delete(h.live, proxyId)
	h.mu.Unlock()
	if s != nil {
		h.sendTo(s, map[string]any{"t": "unlinked"})
		_ = s.conn.WriteControl(ws.CloseMessage, ws.FormatCloseMessage(CloseRevoked, "revoked"), time.Now().Add(writeWait))
		s.close()
	}
	h.changed()
}

// Kick closes a proxy's current link, e.g. after it enrolled again.
func (h *Hub) Kick(proxyId int) {
	h.mu.RLock()
	s := h.sessions[proxyId]
	h.mu.RUnlock()
	if s != nil {
		s.close()
	}
}
