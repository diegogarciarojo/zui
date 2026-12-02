// Package vcapi reads the public 2b2t.vc API: queue lengths, the ETA equation,
// the non-prio session limit and the tablist (prio per online player).
package vcapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const DefaultBaseURL = "https://api.2b2t.vc"

// ErrNoData is returned when the API answers 204: it has no current measurement.
var ErrNoData = errors.New("2b2t.vc has no data")

type Queue struct {
	Prio    int       `json:"prio"`
	Regular int       `json:"regular"`
	Time    time.Time `json:"time"`
}

type EtaEquation struct {
	Factor float64 `json:"factor"`
	Pow    float64 `json:"pow"`
}

type TablistEntry struct {
	PlayerName string `json:"playerName"`
	UUID       string `json:"uuid"`
	Prio       bool   `json:"prio"`
	Bot        bool   `json:"bot"`
}

type TablistInfo struct {
	Count        int            `json:"count"`
	PrioCount    int            `json:"prioCount"`
	NonPrioCount int            `json:"nonPrioCount"`
	Players      []TablistEntry `json:"players"`
}

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func New() *Client {
	return &Client{BaseURL: DefaultBaseURL, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// maxBody bounds a reply; /tablist/info is the largest one used (a few hundred players).
const maxBody = 4 << 20

func (c *Client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.BaseURL, "/")+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Z-UI")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return ErrNoData
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("2b2t.vc %s: HTTP %d", path, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return ErrNoData
	}
	return json.Unmarshal(body, out)
}

func (c *Client) Queue(ctx context.Context) (Queue, error) {
	var q Queue
	return q, c.get(ctx, "/queue", &q)
}

func (c *Client) EtaEquation(ctx context.Context) (EtaEquation, error) {
	var e EtaEquation
	return e, c.get(ctx, "/queue/eta-equation", &e)
}

func (c *Client) SessionLimitHours(ctx context.Context) (int, error) {
	var r struct {
		Hours int `json:"hours"`
	}
	return r.Hours, c.get(ctx, "/limits/session-time-limit", &r)
}

func (c *Client) Tablist(ctx context.Context) (TablistInfo, error) {
	var t TablistInfo
	return t, c.get(ctx, "/tablist/info", &t)
}

// Snapshot is the cached view of the API the panel works with.
type Snapshot struct {
	Queue          *Queue       `json:"queue"`
	QueueAt        int64        `json:"queueAt"`
	Equation       *EtaEquation `json:"equation"`
	SessionLimitH  int          `json:"sessionLimitHours"`
	TablistAt      int64        `json:"tablistAt"`
	TablistPlayers int          `json:"tablistPlayers"`
	LastError      string       `json:"lastError"`
	// prioByUUID holds the tablist's prio flag of every online player.
	prioByUUID map[string]bool
}

// Cache refreshes the API on its own schedule and serves the last good values.
type Cache struct {
	client *Client
	mu     sync.RWMutex
	snap   Snapshot
}

func NewCache(client *Client) *Cache {
	return &Cache{client: client, snap: Snapshot{SessionLimitH: 8}}
}

func (c *Cache) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snap
}

// TablistPrio reports the tablist's prio flag for an online account.
func (c *Cache) TablistPrio(uuid string) (prio, known bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	prio, known = c.snap.prioByUUID[normalizeUUID(uuid)]
	return prio, known
}

func normalizeUUID(u string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(u)), "-", "")
}

// RefreshQueue updates the queue lengths (called every few minutes).
func (c *Cache) RefreshQueue(ctx context.Context) error {
	q, err := c.client.Queue(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.snap.LastError = err.Error()
		return err
	}
	c.snap.Queue = &q
	c.snap.QueueAt = time.Now().Unix()
	c.snap.LastError = ""
	return nil
}

// RefreshSlow updates the equation, the session limit and the tablist.
func (c *Cache) RefreshSlow(ctx context.Context) error {
	var errs []error
	if e, err := c.client.EtaEquation(ctx); err == nil && e.Factor > 0 && e.Pow > 0 {
		c.mu.Lock()
		c.snap.Equation = &e
		c.mu.Unlock()
	} else if err != nil {
		errs = append(errs, err)
	}
	if h, err := c.client.SessionLimitHours(ctx); err == nil && h > 0 {
		c.mu.Lock()
		c.snap.SessionLimitH = h
		c.mu.Unlock()
	} else if err != nil {
		errs = append(errs, err)
	}
	if t, err := c.client.Tablist(ctx); err == nil {
		m := make(map[string]bool, len(t.Players))
		for _, p := range t.Players {
			m[normalizeUUID(p.UUID)] = p.Prio
		}
		c.mu.Lock()
		c.snap.prioByUUID = m
		c.snap.TablistAt = time.Now().Unix()
		c.snap.TablistPlayers = len(t.Players)
		c.mu.Unlock()
	} else if !errors.Is(err, ErrNoData) {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
