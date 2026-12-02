package bw

import "time"

// LiveState is the part of Z-LK's state message betterWaking reads (architecture §2.7).
type LiveState struct {
	Username              string `json:"username"`
	UUID                  string `json:"uuid"`
	Connected             bool   `json:"connected"`
	InQueue               bool   `json:"inQueue"`
	Online                bool   `json:"online"`
	QueuePosition         int    `json:"queuePosition"`
	QueueRegular          int    `json:"queueRegular"`
	QueueInvestedSeconds  int64  `json:"queueInvestedSeconds"`
	OnlineSeconds         int64  `json:"onlineSeconds"`
	SessionLimitSeconds   int64  `json:"sessionLimitSeconds"`
	Prio                  bool   `json:"prio"`
	PrioKnown             bool   `json:"prioKnown"`
	AutoReconnecting      bool   `json:"autoReconnecting"`
	AutoReconnectEnabled  bool   `json:"autoReconnectEnabled"`
	ActiveHoursEnabled    bool   `json:"activeHoursEnabled"`
	PlayerConnected       bool   `json:"playerConnected"`
	On2b2t                bool   `json:"on2b2t"`
	HoldAfterKickUntil    int64  `json:"holdAfterKickUntil"`
	PendingConnectAt      int64  `json:"pendingConnectAt"`
	EndSessionAtRemaining int64  `json:"endSessionAtRemaining"`
}

// Disconnect classes reported by Z-LK (DisconnectClassifier.Kind).
const (
	ClassBW          = "BW"
	ClassSessionEnd  = "SESSION_END"
	ClassManual      = "MANUAL"
	ClassSystem      = "SYSTEM"
	ClassActiveHours = "ACTIVE_HOURS"
	ClassRestart     = "RESTART"
	ClassShutdown    = "SHUTDOWN"
	ClassLoginFailed = "LOGIN_FAILED"
	ClassUnexpected  = "UNEXPECTED"
)

// Facts is everything the panel knows about one proxy when it plans.
type Facts struct {
	BwEnabled       bool
	Prio            bool // effective: manual switch, else detection
	LinkUp          bool
	State           *LiveState
	StateAt         time.Time
	LastDisconnect  time.Time
	DisconnectClass string
	ConnectFailures int
}

const (
	// StaleAfter: an older state is not trusted (principle 6).
	StaleAfter = 3 * time.Minute
	// settleAfterDisconnect: ZenithProxy's own 5 s reconnect gets time to work.
	settleAfterDisconnect = 2 * time.Minute
	// MaxConnectFailures: rule A gives up after this many connects that did not stick.
	MaxConnectFailures = 3
)

// Classify turns Facts into a Phase; Excluded and Unknown carry the reason.
func Classify(now time.Time, f Facts) (Phase, string) {
	switch {
	case f.Prio:
		return Excluded, "prio"
	case !f.BwEnabled:
		return Excluded, "disabled"
	case !f.LinkUp || f.State == nil || now.Sub(f.StateAt) > StaleAfter:
		return Unknown, "no recent state from the proxy"
	case f.State.ActiveHoursEnabled:
		return Excluded, "activeHours is on"
	case f.ConnectFailures >= MaxConnectFailures:
		return Excluded, "login keeps failing"
	}
	s := f.State
	switch {
	case s.Online:
		return Playing, ""
	case s.InQueue:
		return Queued, ""
	case s.Connected, s.AutoReconnecting:
		return Reconnecting, ""
	case s.PendingConnectAt > now.Unix():
		return Held, ""
	case f.DisconnectClass == ClassManual:
		return Excluded, "disconnected by hand"
	case now.Sub(f.LastDisconnect) < settleAfterDisconnect:
		return Reconnecting, ""
	}
	return Idle, ""
}

// AccountFrom builds the planner input of a proxy that is Playing..Idle or Unknown.
func AccountFrom(id int, phase Phase, s *LiveState, idleSince time.Time) Account {
	a := Account{Id: id, Phase: phase, IdleSince: idleSince}
	if s == nil {
		return a
	}
	if s.SessionLimitSeconds > 0 && s.Online {
		a.Remaining = time.Duration(max(s.SessionLimitSeconds-s.OnlineSeconds, 0)) * time.Second
	}
	a.Position = s.QueuePosition
	a.Invested = time.Duration(s.QueueInvestedSeconds) * time.Second
	if s.PendingConnectAt > 0 {
		a.HoldUntil = time.Unix(s.PendingConnectAt, 0)
	}
	if s.HoldAfterKickUntil > 0 {
		a.PendingHoldAfterKick = time.Unix(s.HoldAfterKickUntil, 0)
	}
	a.PendingEndAt = time.Duration(s.EndSessionAtRemaining) * time.Second
	a.PlayerConnected = s.PlayerConnected
	return a
}
