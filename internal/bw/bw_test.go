package bw

import (
	"math"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 2, 18, 0, 0, 0, time.UTC)

// model600: 199 s per position, 600 in queue -> a new account waits ~33h10m.
var model600 = QueueModel{Factor: 199, Pow: 1, RegularLen: 600, SessionLimit: 8 * time.Hour}

func decisionsFor(p Plan, id int) []Decision {
	var out []Decision
	for _, d := range p.Decisions {
		if d.AccountId == id {
			out = append(out, d)
		}
	}
	return out
}

func slotFor(t *testing.T, p Plan, id int) Slot {
	t.Helper()
	for _, s := range p.Slots {
		if s.AccountId == id {
			return s
		}
	}
	t.Fatalf("no slot for account %d", id)
	return Slot{}
}

func TestSpreadSplitsTwoAccountsWithAHoldNotADisconnect(t *testing.T) {
	cfg := Config{Mode: Spread, DailyBudgetMin: 60}
	accs := []Account{
		{Id: 1, Phase: Playing, Remaining: time.Hour},
		{Id: 2, Phase: Playing, Remaining: time.Hour},
	}
	p := Compute(t0, cfg, time.UTC, accs, model600, GroupState{})
	if len(p.Decisions) != 1 {
		t.Fatalf("want exactly one decision, got %+v", p.Decisions)
	}
	d := p.Decisions[0]
	if d.Action != ActHold || d.Disruptive {
		t.Fatalf("want a non-disruptive hold, got %+v", d)
	}
	// Budget caps the first step at 60 min: until = now + remaining + 60m.
	if want := t0.Add(2 * time.Hour).Unix(); d.Until != want {
		t.Fatalf("hold until %v, want %v", time.Unix(d.Until, 0), time.Unix(want, 0))
	}
	if d.Cost != time.Hour {
		t.Fatalf("cost %v, want 1h", d.Cost)
	}
}

func TestPendingHoldIsNotResentEveryTick(t *testing.T) {
	cfg := Config{Mode: Spread, DailyBudgetMin: 60}
	accs := []Account{
		{Id: 1, Phase: Playing, Remaining: time.Hour},
		{Id: 2, Phase: Playing, Remaining: time.Hour, PendingHoldAfterKick: t0.Add(2 * time.Hour),
			PendingHoldCost: time.Hour, BudgetUsed: time.Hour},
	}
	first := Compute(t0, cfg, time.UTC, accs, model600, GroupState{})
	held := first.Decisions
	// Whichever account the plan moves, the one already holding must not get it again.
	for _, d := range held {
		if d.AccountId == 2 && d.Action == ActHold && d.Until == t0.Add(2*time.Hour).Unix() {
			t.Fatalf("the pending hold was sent again: %+v", d)
		}
	}
}

func TestAdvancedQueueIsNeverRestarted(t *testing.T) {
	cfg := Config{Mode: Together, DailyBudgetMin: 600}
	// Two accounts play; the queued one would start ~2h earlier than them.
	accs := []Account{
		{Id: 1, Phase: Playing, Remaining: time.Hour},
		{Id: 2, Phase: Playing, Remaining: time.Hour},
		{Id: 3, Phase: Queued, Position: 582, Invested: 2 * time.Hour},
	}
	p := Compute(t0, cfg, time.UTC, accs, model600, GroupState{})
	if got := decisionsFor(p, 3); len(got) != 0 {
		t.Fatalf("a queue with 2h invested got %+v", got)
	}
	if s := slotFor(t, p, 3); s.Status != "protected" {
		t.Fatalf("slot status %q, want protected", s.Status)
	}
}

func TestFreshQueueIsRestartedWithinBudget(t *testing.T) {
	cfg := Config{Mode: Together, DailyBudgetMin: 60}
	accs := []Account{
		{Id: 1, Phase: Playing, Remaining: time.Hour},
		{Id: 2, Phase: Playing, Remaining: time.Hour},
		{Id: 3, Phase: Queued, Position: 582, Invested: 5 * time.Minute},
	}
	p := Compute(t0, cfg, time.UTC, accs, model600, GroupState{})
	got := decisionsFor(p, 3)
	if len(got) != 1 || got[0].Action != ActRequeue || !got[0].Disruptive {
		t.Fatalf("want one requeue, got %+v", got)
	}
	// delay = min(~2h, 60m budget); the 5 invested minutes count toward it.
	if got[0].Wait != int64((55 * time.Minute).Seconds()) {
		t.Fatalf("wait %ds, want 3300s", got[0].Wait)
	}
	if got[0].MaxInvest != int64((15 * time.Minute).Seconds()) {
		t.Fatalf("maxInvest %d, want 900", got[0].MaxInvest)
	}
}

func TestOnlyOneDisconnectPerCooldown(t *testing.T) {
	cfg := Config{Mode: Together, DailyBudgetMin: 600}
	accs := []Account{
		{Id: 1, Phase: Playing, Remaining: time.Hour},
		{Id: 2, Phase: Playing, Remaining: time.Hour},
		{Id: 3, Phase: Playing, Remaining: time.Hour},
		{Id: 4, Phase: Queued, Position: 582, Invested: 5 * time.Minute},
		{Id: 5, Phase: Queued, Position: 570, Invested: 5 * time.Minute},
	}
	count := func(p Plan) int {
		n := 0
		for _, d := range p.Decisions {
			if d.Disruptive {
				n++
			}
		}
		return n
	}
	if n := count(Compute(t0, cfg, time.UTC, accs, model600, GroupState{})); n != 1 {
		t.Fatalf("%d disruptive decisions, want 1", n)
	}
	recent := GroupState{LastDisruptive: t0.Add(-5 * time.Minute)}
	if n := count(Compute(t0, cfg, time.UTC, accs, model600, recent)); n != 0 {
		t.Fatalf("%d disruptive decisions inside the cooldown, want 0", n)
	}
	paused := GroupState{PauseDisruptiveUntil: t0.Add(time.Minute)}
	if n := count(Compute(t0, cfg, time.UTC, accs, model600, paused)); n != 0 {
		t.Fatalf("%d disruptive decisions during a pause, want 0", n)
	}
}

func TestUnknownAccountKeepsItsSlotButGetsNoOrders(t *testing.T) {
	cfg := Config{Mode: Spread, DailyBudgetMin: 60}
	accs := []Account{
		{Id: 1, Phase: Unknown, KnownStart: t0.Add(34 * time.Hour)},
		{Id: 2, Phase: Idle, IdleSince: t0.Add(-time.Hour)},
	}
	p := Compute(t0, cfg, time.UTC, accs, model600, GroupState{})
	if got := decisionsFor(p, 1); len(got) != 0 {
		t.Fatalf("unknown account got %+v", got)
	}
	if s := slotFor(t, p, 1); s.Status != "waiting" {
		t.Fatalf("unknown slot status %q", s.Status)
	}
}

func TestIdleConnectsOnlyAfterGrace(t *testing.T) {
	cfg := Config{Mode: MaxPlaytime}
	fresh := []Account{{Id: 1, Phase: Idle, IdleSince: t0.Add(-time.Minute)}}
	if p := Compute(t0, cfg, time.UTC, fresh, model600, GroupState{}); len(p.Decisions) != 0 {
		t.Fatalf("connected after 1 minute idle: %+v", p.Decisions)
	}
	stale := []Account{{Id: 1, Phase: Idle, IdleSince: t0.Add(-4 * time.Minute)}}
	p := Compute(t0, cfg, time.UTC, stale, model600, GroupState{})
	if len(p.Decisions) != 1 || p.Decisions[0].Action != ActConnect {
		t.Fatalf("want connect, got %+v", p.Decisions)
	}
}

func TestClassify(t *testing.T) {
	live := &LiveState{Connected: true, Online: true}
	base := Facts{BwEnabled: true, LinkUp: true, State: live, StateAt: t0}
	cases := []struct {
		name   string
		mutate func(f *Facts)
		want   Phase
	}{
		{"playing", func(f *Facts) {}, Playing},
		{"prio wins over everything", func(f *Facts) { f.Prio = true }, Excluded},
		{"link down", func(f *Facts) { f.LinkUp = false }, Unknown},
		{"stale state", func(f *Facts) { f.StateAt = t0.Add(-4 * time.Minute) }, Unknown},
		{"activeHours on", func(f *Facts) { f.State = &LiveState{ActiveHoursEnabled: true} }, Excluded},
		{"held", func(f *Facts) { f.State = &LiveState{PendingConnectAt: t0.Add(time.Hour).Unix()} }, Held},
		{"manual disconnect", func(f *Facts) {
			f.State = &LiveState{}
			f.DisconnectClass = ClassManual
			f.LastDisconnect = t0.Add(-time.Hour)
		}, Excluded},
		{"just dropped", func(f *Facts) {
			f.State = &LiveState{}
			f.DisconnectClass = ClassUnexpected
			f.LastDisconnect = t0.Add(-30 * time.Second)
		}, Reconnecting},
		{"idle", func(f *Facts) {
			f.State = &LiveState{}
			f.LastDisconnect = t0.Add(-time.Hour)
		}, Idle},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := base
			c.mutate(&f)
			if got, _ := Classify(t0, f); got != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestVelocityMedianIgnoresRequeues(t *testing.T) {
	v := NewVelocity()
	// Account 1: 60 positions in 30 min; account 2: 30 positions in 30 min.
	for i := 0; i <= 30; i += 5 {
		at := t0.Add(time.Duration(i) * time.Minute)
		v.Add(1, at, 600-2*i)
		v.Add(2, at, 300-i)
	}
	// Account 3 was requeued: its position jumped up, so only the new run counts (too short).
	v.Add(3, t0, 100)
	v.Add(3, t0.Add(25*time.Minute), 50)
	v.Add(3, t0.Add(30*time.Minute), 590)
	got, ok := v.Estimate(t0.Add(30 * time.Minute))
	if !ok {
		t.Fatal("no estimate")
	}
	want := (60.0/1800 + 30.0/1800) / 2
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("velocity %v, want %v", got, want)
	}
}

func TestWaitBlendsFleetSpeed(t *testing.T) {
	m := QueueModel{Factor: 199, Pow: 1, Velocity: 0.01}
	// 0.6*100/0.01 + 0.4*199*100 = 6000 + 7960 s.
	if got := m.Wait(100); got != 13960*time.Second {
		t.Fatalf("wait %v", got)
	}
	if got := (QueueModel{}).Wait(10); got != 1990*time.Second {
		t.Fatalf("fallback wait %v", got)
	}
}

func TestStormNeedsHalfTheFleet(t *testing.T) {
	s := NewStorm()
	if s.Drop(1, t0, 10) {
		t.Fatal("one drop out of ten started a storm")
	}
	for id := 2; id <= 4; id++ {
		s.Drop(id, t0.Add(time.Minute), 10)
	}
	if !s.Drop(5, t0.Add(2*time.Minute), 10) {
		t.Fatal("five drops out of ten in 2 minutes did not start a storm")
	}
	if !s.Until().After(t0.Add(20 * time.Minute)) {
		t.Fatalf("storm ends at %v", s.Until())
	}
}

func TestAnchorPicksNextOccurrence(t *testing.T) {
	loc, err := time.LoadLocation("America/Mexico_City")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	c := 41 * time.Hour
	// 18:00 UTC is 12:00 in Mexico City: 16:00 local is 4h ahead.
	got := anchorPhases(t0, loc, []string{"16:00"}, c)
	if len(got) == 0 || got[0] != 4*time.Hour {
		t.Fatalf("anchor phases %v", got)
	}
}
