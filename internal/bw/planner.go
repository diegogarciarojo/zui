package bw

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Account is the planner's view of one proxy (Excluded proxies are never passed in).
type Account struct {
	Id              int
	Phase           Phase
	Remaining       time.Duration // Playing: time left in the session
	Position        int           // Queued
	Invested        time.Duration // Queued: time already spent in this queue
	HoldUntil       time.Time     // Held
	IdleSince       time.Time
	PlayerConnected bool
	// KnownStart is the last prediction of an Unknown account, which keeps its slot.
	KnownStart time.Time

	PendingHoldAfterKick time.Time
	PendingEndAt         time.Duration
	BudgetUsed           time.Duration // today, PendingHoldCost included
	PendingHoldCost      time.Duration
	LastDisruptive       time.Time
}

// GroupState is what a plan remembers between ticks.
type GroupState struct {
	LastDisruptive       time.Time
	PauseDisruptiveUntil time.Time
}

type Action string

const (
	ActConnect    Action = "connect"
	ActHold       Action = "hold"
	ActHoldNow    Action = "holdNow"
	ActEndSession Action = "endSessionAt"
	ActRequeue    Action = "requeue"
)

// Decision is one directive for one proxy; Cost is the change to its daily budget.
type Decision struct {
	AccountId  int           `json:"accountId"`
	Action     Action        `json:"action"`
	Until      int64         `json:"until,omitempty"`
	Remaining  int64         `json:"remaining,omitempty"`
	Wait       int64         `json:"wait,omitempty"`
	MaxInvest  int64         `json:"maxInvest,omitempty"`
	Cost       time.Duration `json:"-"`
	Disruptive bool          `json:"disruptive"`
	Reason     string        `json:"reason"`
}

// Slot is one row of the plan timeline shown in the panel.
type Slot struct {
	AccountId int       `json:"accountId"`
	Phase     Phase     `json:"phase"`
	NextStart time.Time `json:"nextStart"`
	Offset    int64     `json:"offsetSeconds"`
	Status    string    `json:"status"`
}

type Plan struct {
	Cycle     time.Duration `json:"-"`
	Slots     []Slot        `json:"slots"`
	Decisions []Decision    `json:"decisions"`
}

const (
	// MinOffline matches Z-LK: shorter offline time keeps the queue skip.
	MinOffline = 75 * time.Second
	// perAccountDisruptiveGap: one disconnect per account every 6 h (rule D).
	perAccountDisruptiveGap = 6 * time.Hour
	// sameDirective: a re-planned value this close to the pending one is not re-sent.
	sameDirective = 2 * time.Minute
)

// PredictStart is when the account will next enter the game if nobody acts (§6.2).
func PredictStart(now time.Time, a Account, m QueueModel) (time.Time, bool) {
	wn := m.NewWait()
	switch a.Phase {
	case Playing:
		return now.Add(a.Remaining + wn), true
	case Queued:
		return now.Add(m.Wait(a.Position)), true
	case Held:
		return a.HoldUntil.Add(wn), true
	case Idle, Reconnecting:
		return now.Add(wn), true
	case Unknown:
		return a.KnownStart, !a.KnownStart.IsZero()
	}
	return time.Time{}, false
}

type entry struct {
	acc   Account
	start time.Time
	phase time.Duration // start relative to now, modulo the cycle
}

// wrap maps x into (-c/2, c/2].
func wrap(x, c time.Duration) time.Duration {
	if c <= 0 {
		return x
	}
	r := x % c
	if r <= -c/2 {
		r += c
	} else if r > c/2 {
		r -= c
	}
	return r
}

func mod(x, c time.Duration) time.Duration {
	r := x % c
	if r < 0 {
		r += c
	}
	return r
}

func abs(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// alignTo returns the offsets that move the sorted entries onto base+k*step,
// choosing among the given bases the one that costs least in total.
func alignTo(es []entry, bases []time.Duration, step, c time.Duration) []time.Duration {
	var best []time.Duration
	bestCost := time.Duration(math.MaxInt64)
	for _, base := range bases {
		offs := make([]time.Duration, len(es))
		var cost time.Duration
		for k, e := range es {
			offs[k] = wrap(base+time.Duration(k)*step-e.phase, c)
			cost += abs(offs[k])
		}
		if cost < bestCost {
			best, bestCost = offs, cost
		}
	}
	return best
}

// anchorPhases are the next occurrences of the anchor clock times (up to 3 days
// ahead), as phases relative to now.
func anchorPhases(now time.Time, loc *time.Location, anchors []string, c time.Duration) []time.Duration {
	if loc == nil {
		loc = time.UTC
	}
	var out []time.Duration
	local := now.In(loc)
	for day := range 3 {
		for _, a := range anchors {
			h, m, ok := parseClock(a)
			if !ok {
				continue
			}
			t := time.Date(local.Year(), local.Month(), local.Day()+day, h, m, 0, 0, loc)
			if t.Before(now) {
				continue
			}
			out = append(out, mod(t.Sub(now), c))
		}
	}
	return out
}

// offsets computes d_i for every entry (sorted by phase) according to the mode.
func offsets(now time.Time, cfg Config, loc *time.Location, es []entry, c time.Duration) []time.Duration {
	n := len(es)
	if n == 0 || cfg.Mode == MaxPlaytime {
		return make([]time.Duration, n)
	}
	var step time.Duration
	switch cfg.Mode {
	case Spread:
		if n < 2 {
			return make([]time.Duration, n)
		}
		step = c / time.Duration(n)
	case Staggered:
		step = time.Duration(cfg.SpacingMin) * time.Minute
	case Together:
		step = 0
	}
	var bases []time.Duration
	if cfg.Mode != Spread && len(cfg.Anchors) > 0 {
		bases = anchorPhases(now, loc, cfg.Anchors, c)
	}
	if len(bases) == 0 {
		for i, e := range es {
			bases = append(bases, e.phase-time.Duration(i)*step)
		}
	}
	return alignTo(es, bases, step, c)
}

// Compute runs one planning tick for one group (or the general plan).
func Compute(now time.Time, cfg Config, loc *time.Location, accounts []Account, m QueueModel, gs GroupState) Plan {
	cfg = cfg.Normalize()
	c := m.Cycle()
	plan := Plan{Cycle: c}

	var es []entry
	for _, a := range accounts {
		if s, ok := PredictStart(now, a, m); ok {
			es = append(es, entry{acc: a, start: s, phase: mod(s.Sub(now), c)})
		}
	}
	sort.SliceStable(es, func(i, j int) bool { return es[i].phase < es[j].phase })
	offs := offsets(now, cfg, loc, es, c)

	tol := max(time.Duration(cfg.ToleranceMin)*time.Minute, c*3/100)
	budget := time.Duration(cfg.DailyBudgetMin) * time.Minute
	resetMax := time.Duration(cfg.ResetMaxInvestMin) * time.Minute
	var disruptive []Decision

	for i, e := range es {
		a, d := e.acc, offs[i]
		slot := Slot{AccountId: a.Id, Phase: a.Phase, NextStart: e.start, Offset: int64(d / time.Second), Status: "ok"}
		avail := budget - a.BudgetUsed
		holdAvail := budget - (a.BudgetUsed - a.PendingHoldCost)
		late, early := d > tol, d < -tol
		var dec *Decision

		switch a.Phase {
		case Unknown, Reconnecting:
			slot.Status = "waiting"
		case Idle:
			if late && avail > 0 {
				delay := min(d, avail)
				dec = &Decision{Action: ActHoldNow, Until: now.Add(delay).Unix(), Cost: delay,
					Reason: fmt.Sprintf("%s: stay offline %s before queueing", cfg.Mode, fmtDur(delay))}
			} else if now.Sub(a.IdleSince) >= time.Duration(cfg.IdleConnectMin)*time.Minute {
				dec = &Decision{Action: ActConnect, Reason: "idle with nothing scheduled: connect"}
			}
		case Playing:
			switch {
			case late:
				delay := min(d, holdAvail)
				if delay <= 0 {
					slot.Status = "postponed"
					break
				}
				until := now.Add(a.Remaining + delay)
				if abs(until.Sub(a.PendingHoldAfterKick)) < sameDirective {
					slot.Status = "scheduled"
					break
				}
				dec = &Decision{Action: ActHold, Until: until.Unix(), Cost: delay - a.PendingHoldCost,
					Reason: fmt.Sprintf("%s: wait %s after the session ends", cfg.Mode, fmtDur(delay))}
			case early && !a.PlayerConnected:
				cut := min(-d, a.Remaining, avail)
				if cut < tol/2 {
					slot.Status = "postponed"
					break
				}
				if abs(cut-a.PendingEndAt) < sameDirective {
					slot.Status = "scheduled"
					break
				}
				disruptive = append(disruptive, Decision{AccountId: a.Id, Action: ActEndSession,
					Remaining: int64(cut / time.Second), Wait: int64(MinOffline / time.Second), Cost: cut, Disruptive: true,
					Reason: fmt.Sprintf("%s: end the session %s early", cfg.Mode, fmtDur(cut))})
				slot.Status = "candidate"
			case !late && !early:
				if a.PendingHoldAfterKick.After(now) {
					dec = &Decision{Action: ActHold, Until: 0, Cost: -a.PendingHoldCost, Reason: "back in place: hold cleared"}
				} else if a.PendingEndAt > 0 {
					dec = &Decision{Action: ActEndSession, Remaining: 0, Reason: "back in place: early end cleared"}
				}
			}
		case Queued:
			if !late {
				if early {
					slot.Status = "postponed"
				}
				break
			}
			if a.Invested >= resetMax || a.PlayerConnected {
				slot.Status = "protected"
				break
			}
			delay := min(d, avail)
			if delay < a.Invested+MinOffline {
				slot.Status = "postponed"
				break
			}
			disruptive = append(disruptive, Decision{AccountId: a.Id, Action: ActRequeue,
				Wait: int64((delay - a.Invested) / time.Second), MaxInvest: int64(resetMax / time.Second),
				Cost: delay, Disruptive: true,
				Reason: fmt.Sprintf("%s: restart a %s-old queue and wait %s", cfg.Mode, fmtDur(a.Invested), fmtDur(delay-a.Invested))})
			slot.Status = "candidate"
		case Held:
			switch {
			case late && avail > 0:
				delay := min(d, avail)
				dec = &Decision{Action: ActHoldNow, Until: a.HoldUntil.Add(delay).Unix(), Cost: delay,
					Reason: fmt.Sprintf("%s: extend the wait by %s", cfg.Mode, fmtDur(delay))}
			case early:
				until := a.HoldUntil.Add(d)
				if until.Before(now.Add(MinOffline)) {
					until = now.Add(MinOffline)
				}
				if a.HoldUntil.Sub(until) >= sameDirective {
					dec = &Decision{Action: ActHoldNow, Until: until.Unix(),
						Reason: fmt.Sprintf("%s: shorten the wait by %s", cfg.Mode, fmtDur(a.HoldUntil.Sub(until)))}
				}
			}
		}
		if dec != nil {
			dec.AccountId = a.Id
			plan.Decisions = append(plan.Decisions, *dec)
			slot.Status = string(dec.Action)
		}
		plan.Slots = append(plan.Slots, slot)
	}

	if pick, ok := pickDisruptive(now, cfg, gs, accounts, disruptive); ok {
		plan.Decisions = append(plan.Decisions, pick)
		for i := range plan.Slots {
			if plan.Slots[i].AccountId == pick.AccountId {
				plan.Slots[i].Status = string(pick.Action)
			}
		}
	}
	return plan
}

// pickDisruptive enforces rule D: at most one disconnect per plan per cooldown,
// none during a pause, none on an account disrupted in the last 6 h.
func pickDisruptive(now time.Time, cfg Config, gs GroupState, accounts []Account, cands []Decision) (Decision, bool) {
	if len(cands) == 0 || now.Before(gs.PauseDisruptiveUntil) ||
		now.Sub(gs.LastDisruptive) < time.Duration(cfg.ActionCooldownMin)*time.Minute {
		return Decision{}, false
	}
	last := make(map[int]time.Time, len(accounts))
	for _, a := range accounts {
		last[a.Id] = a.LastDisruptive
	}
	var best Decision
	found := false
	for _, c := range cands {
		if now.Sub(last[c.AccountId]) < perAccountDisruptiveGap {
			continue
		}
		if !found || c.Cost > best.Cost {
			best, found = c, true
		}
	}
	return best, found
}

func fmtDur(d time.Duration) string {
	d = d.Round(time.Minute)
	h, m := int(d.Hours()), int(d.Minutes())%60
	if h == 0 {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dh%02dm", h, m)
}
