package bw

import (
	"slices"
	"sync"
	"time"
)

// VelocityWindow is how far back queue positions are used (§6.3).
const (
	VelocityWindow  = time.Hour
	minVelocitySpan = 20 * time.Minute
)

type posSample struct {
	at  time.Time
	pos int
}

// Velocity measures how fast the regular queue moves, from the positions of
// the fleet's own queued accounts.
type Velocity struct {
	mu      sync.Mutex
	samples map[int][]posSample
}

func NewVelocity() *Velocity {
	return &Velocity{samples: map[int][]posSample{}}
}

// Add records a position; a position that grows starts a new run, since the
// account was requeued or 2b2t reshuffled the queue.
func (v *Velocity) Add(id int, at time.Time, pos int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	s := v.samples[id]
	if pos <= 0 {
		delete(v.samples, id)
		return
	}
	if n := len(s); n > 0 && pos > s[n-1].pos {
		s = s[:0]
	}
	s = append(s, posSample{at, pos})
	cut := 0
	for cut < len(s) && at.Sub(s[cut].at) > VelocityWindow {
		cut++
	}
	v.samples[id] = s[cut:]
}

// Estimate returns positions per second: the median slope of accounts whose
// run spans at least 20 minutes; it needs two such accounts.
func (v *Velocity) Estimate(now time.Time) (float64, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	var slopes []float64
	for _, s := range v.samples {
		if len(s) < 2 || now.Sub(s[len(s)-1].at) > 10*time.Minute {
			continue
		}
		first, last := s[0], s[len(s)-1]
		span := last.at.Sub(first.at)
		if span < minVelocitySpan {
			continue
		}
		slopes = append(slopes, float64(first.pos-last.pos)/span.Seconds())
	}
	if len(slopes) < 2 {
		return 0, false
	}
	slices.Sort(slopes)
	mid := len(slopes) / 2
	med := slopes[mid]
	if len(slopes)%2 == 0 {
		med = (slopes[mid-1] + slopes[mid]) / 2
	}
	return med, med > 0
}

// Storm detects a mass disconnect (§7 case 6): half of the active accounts
// dropped within three minutes.
type Storm struct {
	mu    sync.Mutex
	drops map[int]time.Time
	until time.Time
}

const (
	stormWindow = 3 * time.Minute
	stormCalm   = 20 * time.Minute
)

func NewStorm() *Storm { return &Storm{drops: map[int]time.Time{}} }

// Drop records an unexpected disconnect and reports whether a storm started.
func (s *Storm) Drop(id int, at time.Time, active int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drops[id] = at
	n := 0
	for k, t := range s.drops {
		if at.Sub(t) <= stormWindow {
			n++
		} else {
			delete(s.drops, k)
		}
	}
	if active >= 2 && n*2 >= active {
		s.until = at.Add(stormCalm)
		return true
	}
	return false
}

// Extend keeps the storm on while 2b2t's queue has no data.
func (s *Storm) Extend(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now.Before(s.until) {
		s.until = now.Add(stormCalm)
	}
}

func (s *Storm) Until() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.until
}
