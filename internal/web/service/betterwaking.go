package service

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"sync"
	"time"

	"z-ui/internal/bw"
	"z-ui/internal/database"
	"z-ui/internal/database/model"
	"z-ui/internal/logger"
	"z-ui/internal/zenlace"
)

const (
	// bwWarmup: after a panel start, proxies get time to report before decisions.
	bwWarmup = 2 * time.Minute
	// restartPause: no disconnects for 30 min after a 2b2t restart (§7 case 5).
	restartPause = 30 * time.Minute
	// unknownKeep: an unreachable proxy keeps its slot this long (§7 case 10).
	unknownKeep       = 12 * time.Hour
	directiveTimeout  = 15 * time.Second
	defaultRegularLen = 500
)

type budgetState struct {
	day            string
	used           time.Duration
	pendingHold    time.Duration
	lastDisruptive time.Time
}

// PlanView is one plan (general or group) as the panel shows it.
type PlanView struct {
	GroupId int       `json:"groupId"`
	Name    string    `json:"name"`
	Enabled bool      `json:"enabled"`
	Config  bw.Config `json:"config"`
	At      int64     `json:"at"`
	Note    string    `json:"note"`
	Plan    bw.Plan   `json:"plan"`
}

type ModelView struct {
	Factor          float64 `json:"factor"`
	Pow             float64 `json:"pow"`
	Velocity        float64 `json:"velocity"`
	Regular         int     `json:"regular"`
	Prio            int     `json:"prio"`
	QueueAt         int64   `json:"queueAt"`
	NewWaitSec      int64   `json:"newWaitSeconds"`
	CycleSec        int64   `json:"cycleSeconds"`
	SessionLimitSec int64   `json:"sessionLimitSeconds"`
	Source          string  `json:"source"`
}

type BwStatus struct {
	Enabled    bool       `json:"enabled"`
	Config     bw.Config  `json:"config"`
	TimeZone   string     `json:"timeZone"`
	Model      ModelView  `json:"model"`
	StormUntil int64      `json:"stormUntil"`
	PauseUntil int64      `json:"pauseUntil"`
	StartedAt  int64      `json:"startedAt"`
	LastTick   int64      `json:"lastTick"`
	Plans      []PlanView `json:"plans"`
	LastError  string     `json:"lastError"`
}

type BwService struct {
	mu          sync.Mutex
	started     time.Time
	velocity    *bw.Velocity
	storm       *bw.Storm
	groups      map[int]*bw.GroupState
	budgets     map[int]*budgetState
	plans       map[int]PlanView
	pauseUntil  time.Time
	lastTick    time.Time
	historyRead bool
	settings    SettingService
	proxies     ProxyService
}

// BetterWaking is the panel's single planner instance.
var BetterWaking = &BwService{
	started:  time.Now(),
	velocity: bw.NewVelocity(),
	storm:    bw.NewStorm(),
	groups:   map[int]*bw.GroupState{},
	budgets:  map[int]*budgetState{},
	plans:    map[int]PlanView{},
}

func parseConfig(raw string) bw.Config {
	cfg := bw.DefaultConfig()
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	return cfg.Normalize()
}

func (b *BwService) GeneralConfig() (bool, bw.Config) {
	on, _ := b.settings.GetBwEnabled()
	raw, _ := b.settings.GetBwConfig()
	return on, parseConfig(raw)
}

func (b *BwService) SaveGeneral(enabled bool, cfg bw.Config) error {
	raw, _ := json.Marshal(cfg.Normalize())
	if err := b.settings.SetBwConfig(string(raw)); err != nil {
		return err
	}
	return b.settings.SetBwEnabled(enabled)
}

// QueueModel blends 2b2t.vc's equation with the fleet's measured speed.
func (b *BwService) QueueModel(now time.Time) (bw.QueueModel, ModelView) {
	snap := VC.Snapshot()
	m := bw.QueueModel{Factor: bw.FallbackFactor, Pow: bw.FallbackPow, SessionLimit: time.Duration(snap.SessionLimitH) * time.Hour}
	view := ModelView{Source: "fallback"}
	if snap.Equation != nil {
		m.Factor, m.Pow = snap.Equation.Factor, snap.Equation.Pow
		view.Source = "2b2t.vc"
	}
	if v, ok := b.velocity.Estimate(now); ok {
		m.Velocity = v
		view.Source += "+fleet"
	}
	if snap.Queue != nil {
		m.RegularLen, view.Prio, view.QueueAt = snap.Queue.Regular, snap.Queue.Prio, snap.QueueAt
	}
	if m.RegularLen <= 0 {
		m.RegularLen = b.fleetRegularLen()
	}
	view.Factor, view.Pow, view.Velocity, view.Regular = m.Factor, m.Pow, m.Velocity, m.RegularLen
	view.NewWaitSec = int64(m.NewWait() / time.Second)
	view.CycleSec = int64(m.Cycle() / time.Second)
	view.SessionLimitSec = int64(m.SessionLimit / time.Second)
	return m, view
}

// fleetRegularLen is the queue length the proxies themselves see.
func (b *BwService) fleetRegularLen() int {
	rows, err := b.proxies.linked()
	if err != nil {
		return defaultRegularLen
	}
	var lens []int
	for _, p := range rows {
		if l, ok := zenlace.Default().Snapshot(p.Id); ok && l.HasState && l.State.QueueRegular > 0 {
			lens = append(lens, l.State.QueueRegular)
		}
	}
	if len(lens) == 0 {
		return defaultRegularLen
	}
	slices.Sort(lens)
	return lens[len(lens)/2]
}

func (b *BwService) dayKey(now time.Time) string {
	return now.In(b.settings.GetZenithTimeZone()).Format("2006-01-02")
}

func (b *BwService) budgetOf(id int, now time.Time) *budgetState {
	bs := b.budgets[id]
	if bs == nil {
		bs = &budgetState{}
		b.budgets[id] = bs
	}
	if day := b.dayKey(now); bs.day != day {
		bs.day, bs.used, bs.pendingHold = day, 0, 0
	}
	return bs
}

// readHistory restores today's budgets and recent disconnects after a restart.
func (b *BwService) readHistory(now time.Time) {
	var evs []model.ProxyEvent
	database.GetDB().Where("source = ? AND at > ?", model.EventSourceBw, now.Add(-24*time.Hour).Unix()).Find(&evs)
	for _, e := range evs {
		var d struct {
			Cost       int64 `json:"costSeconds"`
			Disruptive bool  `json:"disruptive"`
			Ok         bool  `json:"ok"`
		}
		if json.Unmarshal([]byte(e.Detail), &d) != nil || !d.Ok {
			continue
		}
		at := time.Unix(e.At, 0)
		bs := b.budgetOf(e.ProxyId, now)
		if b.dayKey(at) == bs.day {
			bs.used += time.Duration(d.Cost) * time.Second
		}
		if d.Disruptive && at.After(bs.lastDisruptive) {
			bs.lastDisruptive = at
		}
	}
}

func (b *BwService) groupState(id int) *bw.GroupState {
	gs := b.groups[id]
	if gs == nil {
		gs = &bw.GroupState{}
		b.groups[id] = gs
	}
	return gs
}

type member struct {
	proxy model.Proxy
	acc   bw.Account
}

// Tick runs one planning round for the general plan and every group (§6.5).
func (b *BwService) Tick(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lastTick = now
	if !b.historyRead {
		b.readHistory(now)
		b.historyRead = true
	}
	rows, err := b.proxies.linked()
	if err != nil {
		logger.Warning("betterWaking: list proxies:", err)
		return
	}
	groups, _ := b.proxies.groups()
	hub := zenlace.Default()

	for _, p := range rows {
		l, ok := hub.Snapshot(p.Id)
		prio, _ := EffectivePrio(&p, l)
		if ok && l.HasState && l.State.InQueue && !prio {
			b.velocity.Add(p.Id, time.Unix(l.StateAt, 0), l.State.QueuePosition)
		} else {
			b.velocity.Add(p.Id, now, 0)
		}
	}

	model_, _ := b.QueueModel(now)
	globalOn, generalCfg := b.GeneralConfig()
	snap := VC.Snapshot()
	if snap.Queue == nil || now.Unix()-snap.QueueAt > 15*60 {
		b.storm.Extend(now)
	}
	stormUntil := b.storm.Until()

	members := map[int][]member{}
	for _, p := range rows {
		live, _ := hub.Snapshot(p.Id)
		groupId, enabled := 0, globalOn
		if g, ok := groups[p.GroupId]; ok {
			groupId, enabled = g.Id, globalOn && g.BwEnabled
		}
		phase, _ := bw.Classify(now, proxyFacts(&p, live, enabled))
		if phase == bw.Excluded {
			continue
		}
		bs := b.budgetOf(p.Id, now)
		acc := bw.AccountFrom(p.Id, phase, statePtr(live), time.Unix(live.IdleSince, 0))
		acc.BudgetUsed, acc.PendingHoldCost, acc.LastDisruptive = bs.used, bs.pendingHold, bs.lastDisruptive
		if phase == bw.Unknown {
			if !live.HasState || now.Sub(time.Unix(live.StateAt, 0)) > unknownKeep {
				continue
			}
			at := time.Unix(live.StateAt, 0)
			lastPhase, _ := bw.Classify(at, bw.Facts{BwEnabled: true, LinkUp: true, State: statePtr(live), StateAt: at})
			past := bw.AccountFrom(p.Id, lastPhase, statePtr(live), at)
			if s, ok := bw.PredictStart(at, past, model_); ok {
				acc.KnownStart = s
			}
		}
		members[groupId] = append(members[groupId], member{proxy: p, acc: acc})
	}

	plans := map[int]PlanView{}
	plans[0] = PlanView{GroupId: 0, Name: "general", Enabled: globalOn, Config: generalCfg, At: now.Unix()}
	for _, g := range groups {
		plans[g.Id] = PlanView{GroupId: g.Id, Name: g.Name, Enabled: globalOn && g.BwEnabled, Config: parseConfig(g.BwConfig), At: now.Unix()}
	}
	loc := b.settings.GetZenithTimeZone()
	for gid, pv := range plans {
		ms := members[gid]
		if !pv.Enabled || len(ms) == 0 {
			plans[gid] = pv
			continue
		}
		accs := make([]bw.Account, len(ms))
		for i, m := range ms {
			accs[i] = m.acc
		}
		gs := b.groupState(gid)
		if b.pauseUntil.After(gs.PauseDisruptiveUntil) {
			gs.PauseDisruptiveUntil = b.pauseUntil
		}
		pv.Plan = bw.Compute(now, pv.Config, loc, accs, model_, *gs)
		switch {
		case now.Before(stormUntil):
			pv.Note = "storm"
			pv.Plan.Decisions = nil
		case now.Sub(b.started) < bwWarmup:
			pv.Note = "warmup"
			pv.Plan.Decisions = nil
		}
		for _, d := range pv.Plan.Decisions {
			b.execute(now, gs, d)
		}
		plans[gid] = pv
	}
	b.plans = plans
}

func statePtr(l zenlace.Live) *bw.LiveState {
	if !l.HasState {
		return nil
	}
	st := l.State
	return &st
}

// execute sends one decision and books its cost only when Z-LK accepted it.
func (b *BwService) execute(now time.Time, gs *bw.GroupState, d bw.Decision) {
	args := map[string]any{}
	switch d.Action {
	case bw.ActHold, bw.ActHoldNow:
		args["until"] = d.Until
	case bw.ActEndSession:
		args["remaining"], args["wait"] = d.Remaining, d.Wait
	case bw.ActRequeue:
		args["wait"], args["maxInvest"] = d.Wait, d.MaxInvest
	}
	ctx, cancel := context.WithTimeout(context.Background(), directiveTimeout)
	defer cancel()
	raw, err := zenlace.Default().Directive(ctx, d.AccountId, string(d.Action), args)
	var res struct {
		Ok    bool   `json:"ok"`
		Msg   string `json:"msg"`
		Error string `json:"error"`
	}
	if err == nil {
		_ = json.Unmarshal(raw, &res)
	} else {
		res.Error = err.Error()
	}
	if res.Ok {
		bs := b.budgetOf(d.AccountId, now)
		bs.used += d.Cost
		switch {
		case d.Action == bw.ActHold:
			bs.pendingHold += d.Cost
		case d.Disruptive:
			bs.lastDisruptive = now
			gs.LastDisruptive = now
		}
	}
	RecordEvent(d.AccountId, model.EventSourceBw, string(d.Action), "", map[string]any{
		"reason": d.Reason, "until": d.Until, "remaining": d.Remaining, "wait": d.Wait,
		"costSeconds": int64(d.Cost / time.Second), "disruptive": d.Disruptive,
		"ok": res.Ok, "msg": res.Msg, "error": res.Error,
	})
}

// OnEvent reacts to plugin events: restarts pause disconnects, mass drops start a storm.
func (b *BwService) OnEvent(e zenlace.Event) {
	switch e.Kind {
	case "restart":
		b.mu.Lock()
		b.pauseUntil = e.At.Add(restartPause)
		b.mu.Unlock()
	case "disconnect":
		class, _ := e.Data["class"].(string)
		if class == bw.ClassSessionEnd {
			b.mu.Lock()
			if bs := b.budgets[e.ProxyId]; bs != nil {
				bs.pendingHold = 0
			}
			b.mu.Unlock()
		}
		if class != bw.ClassUnexpected && class != bw.ClassRestart {
			return
		}
		rows, err := b.proxies.linked()
		if err != nil {
			return
		}
		active := 0
		for _, p := range rows {
			if l, ok := zenlace.Default().Snapshot(p.Id); ok && l.LinkUp {
				active++
			}
		}
		if b.storm.Drop(e.ProxyId, e.At, active) {
			logger.Warning("betterWaking: mass disconnect detected, freezing plans")
		}
	}
}

// unixOrZero keeps "never happened" as 0: Go's zero time is year 1, which the UI would render as a date.
func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func (b *BwService) Status() BwStatus {
	now := time.Now()
	on, cfg := b.GeneralConfig()
	_, mv := b.QueueModel(now)
	b.mu.Lock()
	defer b.mu.Unlock()
	st := BwStatus{Enabled: on, Config: cfg, TimeZone: b.settings.GetZenithTimeZone().String(), Model: mv,
		StormUntil: unixOrZero(b.storm.Until()), PauseUntil: unixOrZero(b.pauseUntil), StartedAt: unixOrZero(b.started),
		LastTick: unixOrZero(b.lastTick), LastError: VC.Snapshot().LastError}
	for _, pv := range b.plans {
		st.Plans = append(st.Plans, pv)
	}
	sort.Slice(st.Plans, func(i, j int) bool { return st.Plans[i].GroupId < st.Plans[j].GroupId })
	return st
}

// PrepareProxies hands proxies to betterWaking: activeHours off and
// autoReconnect on, so ZenithProxy does not fight the plan (principle 8).
func (b *BwService) PrepareProxies(ids []int) {
	for _, id := range ids {
		l, ok := zenlace.Default().Snapshot(id)
		if !ok || !l.LinkUp || !l.HasState {
			continue
		}
		go func(id int, st bw.LiveState) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if st.ActiveHoursEnabled {
				_, _ = b.proxies.Command(ctx, id, "activeHours off")
			}
			if !st.AutoReconnectEnabled {
				_, _ = b.proxies.Command(ctx, id, "autoReconnect on")
			}
		}(id, l.State)
	}
}
