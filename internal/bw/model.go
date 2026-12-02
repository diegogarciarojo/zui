// Package bw is betterWaking: it decides when each non-prio 2b2t account plays.
// The package is pure (no I/O) so every rule can be tested with a clock.
package bw

import (
	"math"
	"slices"
	"time"
)

// Phase is where an account is in its play/queue cycle (architecture §6.1).
type Phase string

const (
	Playing      Phase = "playing"
	Queued       Phase = "queued"
	Held         Phase = "held"
	Reconnecting Phase = "reconnecting"
	Idle         Phase = "idle"
	Unknown      Phase = "unknown"
	Excluded     Phase = "excluded"
)

// Mode is the goal of a plan (architecture §6.4).
type Mode string

const (
	MaxPlaytime Mode = "maxPlaytime"
	Spread      Mode = "spread"
	Together    Mode = "together"
	Staggered   Mode = "staggered"
)

// Config is one plan's settings; the general plan and every group have their own.
type Config struct {
	Mode              Mode     `json:"mode"`
	SpacingMin        int      `json:"spacingMin"`
	Anchors           []string `json:"anchors"`
	ResetMaxInvestMin int      `json:"resetMaxInvestMin"`
	DailyBudgetMin    int      `json:"dailyBudgetMin"`
	ActionCooldownMin int      `json:"actionCooldownMin"`
	IdleConnectMin    int      `json:"idleConnectMin"`
	ToleranceMin      int      `json:"toleranceMin"`
}

func DefaultConfig() Config {
	return Config{
		Mode:              Spread,
		SpacingMin:        30,
		ResetMaxInvestMin: 15,
		DailyBudgetMin:    60,
		ActionCooldownMin: 10,
		IdleConnectMin:    3,
		ToleranceMin:      20,
	}
}

// Normalize fills unset or out-of-range values with the defaults.
func (c Config) Normalize() Config {
	d := DefaultConfig()
	switch c.Mode {
	case MaxPlaytime, Spread, Together, Staggered:
	default:
		c.Mode = d.Mode
	}
	clamp := func(v *int, def, lo, hi int) {
		if *v == 0 {
			*v = def
		}
		*v = min(max(*v, lo), hi)
	}
	clamp(&c.SpacingMin, d.SpacingMin, 1, 24*60)
	clamp(&c.ResetMaxInvestMin, d.ResetMaxInvestMin, 1, 120)
	clamp(&c.DailyBudgetMin, d.DailyBudgetMin, 1, 24*60)
	clamp(&c.ActionCooldownMin, d.ActionCooldownMin, 1, 24*60)
	clamp(&c.IdleConnectMin, d.IdleConnectMin, 1, 120)
	clamp(&c.ToleranceMin, d.ToleranceMin, 1, 240)
	anchors := c.Anchors[:0:0]
	for _, a := range c.Anchors {
		if _, _, ok := parseClock(a); ok && !slices.Contains(anchors, a) {
			anchors = append(anchors, a)
		}
	}
	c.Anchors = anchors
	return c
}

func parseClock(s string) (h, m int, ok bool) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, 0, false
	}
	return t.Hour(), t.Minute(), true
}

// QueueModel predicts how long the regular queue takes (architecture §6.3).
type QueueModel struct {
	Factor       float64
	Pow          float64
	Velocity     float64 // positions per second seen on the fleet; 0 when unknown
	RegularLen   int
	SessionLimit time.Duration
}

// FallbackFactor/FallbackPow apply when 2b2t.vc never answered (analysis §3.2).
const (
	FallbackFactor = 199.0
	FallbackPow    = 1.0
)

// Wait is the expected time from queue position p to joining the game.
func (m QueueModel) Wait(p int) time.Duration {
	if p <= 0 {
		return 0
	}
	factor, pow := m.Factor, m.Pow
	if factor <= 0 || pow <= 0 {
		factor, pow = FallbackFactor, FallbackPow
	}
	eq := factor * math.Pow(float64(p), pow)
	sec := eq
	if m.Velocity > 0 {
		sec = 0.6*float64(p)/m.Velocity + 0.4*eq
	}
	return time.Duration(sec * float64(time.Second))
}

// NewWait is the wait of an account that joins the end of the queue now.
func (m QueueModel) NewWait() time.Duration {
	return m.Wait(max(m.RegularLen, 1))
}

func (m QueueModel) limit() time.Duration {
	if m.SessionLimit <= 0 {
		return 8 * time.Hour
	}
	return m.SessionLimit
}

// Cycle is one full play + queue round of a non-prio account.
func (m QueueModel) Cycle() time.Duration {
	return m.limit() + m.NewWait()
}
