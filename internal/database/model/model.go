// Package model holds the GORM models of the Z-UI panel.
package model

// User is a panel administrator account.
type User struct {
	Id         int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	LoginEpoch int64  `json:"-" gorm:"default:0"`
}

// Setting stores one key/value panel setting.
type Setting struct {
	Id    int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement"`
	Key   string `json:"key" form:"key" gorm:"index:idx_settings_key"`
	Value string `json:"value" form:"value"`
}

// ApiTokenUnixMillisecondsThreshold separates legacy millisecond timestamps
// from the seconds-based API token timestamp contract.
const ApiTokenUnixMillisecondsThreshold int64 = 100_000_000_000

const (
	ApiScopeAdmin   = "admin"
	ApiScopeMonitor = "monitor"
)

func IsKnownApiScope(s string) bool {
	return s == ApiScopeAdmin || s == ApiScopeMonitor
}

// ApiToken is a bearer token for the panel REST API; only its SHA-256 is stored.
type ApiToken struct {
	Id        int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Name      string `json:"name" gorm:"uniqueIndex;not null"`
	Token     string `json:"token" gorm:"not null;index:idx_api_tokens_token"`
	Enabled   bool   `json:"enabled" gorm:"default:true"`
	CreatedAt int64  `json:"createdAt" gorm:"autoCreateTime"`
	Scope     string `json:"scope" gorm:"not null;default:admin"`
	ExpiresAt int64  `json:"expiresAt" gorm:"not null;default:0"`
}

// Prio override values for Proxy.PrioOverride.
const (
	PrioAuto    = "auto"
	PrioForced  = "prio"
	PrioRegular = "regular"
)

// Proxy is one ZenithProxy instance linked to the panel through a zenlace.
type Proxy struct {
	Id         int    `json:"id" gorm:"primaryKey;autoIncrement"`
	InstanceId string `json:"instanceId" gorm:"index"`
	Username   string `json:"username" gorm:"index"`
	Uuid       string `json:"uuid" gorm:"index"`
	Remark     string `json:"remark"`
	GroupId    int    `json:"groupId" gorm:"index;default:0"`
	SortIndex  int    `json:"sortIndex" gorm:"default:0"`

	// CredentialHash is sha256(credential); a row with Unlinked set is a tombstone
	// kept so the plugin learns it was unlinked instead of retrying forever.
	CredentialHash string `json:"-" gorm:"index"`
	Unlinked       bool   `json:"-" gorm:"index;default:false"`
	UnlinkedAt     int64  `json:"-" gorm:"default:0"`

	LinkedAt int64 `json:"linkedAt"`
	LastSeen int64 `json:"lastSeen"`

	PrioOverride string `json:"prioOverride" gorm:"default:auto"`
	BwEnabled    bool   `json:"bwEnabled" gorm:"default:false"`

	PluginVersion string `json:"pluginVersion"`
	ZenithVersion string `json:"zenithVersion"`
	McVersion     string `json:"mcVersion"`
	TreeHash      string `json:"treeHash"`

	// State is the last state message the plugin sent, verbatim JSON.
	State      string `json:"-" gorm:"type:text"`
	AvatarHash string `json:"avatarHash"`
	Avatar     []byte `json:"-"`
	Favorites  string `json:"favorites" gorm:"type:text"`
}

// ProxyGroup is a set of proxies (a farm base) with its own betterWaking plan.
type ProxyGroup struct {
	Id        int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Name      string `json:"name" gorm:"uniqueIndex;not null"`
	Remark    string `json:"remark"`
	BwEnabled bool   `json:"bwEnabled" gorm:"default:false"`
	// BwConfig is the JSON-encoded betterwaking.Config of this group.
	BwConfig  string `json:"bwConfig" gorm:"type:text"`
	CreatedAt int64  `json:"createdAt" gorm:"autoCreateTime"`
}

// ZenlaceToken is the single enrollment token shown to the user; only the
// SHA-256 of its secret is stored and generating a new one revokes the old.
type ZenlaceToken struct {
	Id         int    `json:"id" gorm:"primaryKey;autoIncrement"`
	TokenId    string `json:"tokenId" gorm:"uniqueIndex;not null"`
	SecretHash string `json:"-" gorm:"not null"`
	CreatedAt  int64  `json:"createdAt"`
	ExpiresAt  int64  `json:"expiresAt"`
	Revoked    bool   `json:"revoked" gorm:"default:false"`
	Uses       int    `json:"uses" gorm:"default:0"`
}

// Event sources for ProxyEvent.Source.
const (
	EventSourcePlugin = "plugin"
	EventSourcePanel  = "panel"
	EventSourceBw     = "betterWaking"
)

// ProxyEvent is one entry of a proxy's history (connects, disconnects, queue, decisions).
type ProxyEvent struct {
	Id      int    `json:"id" gorm:"primaryKey;autoIncrement"`
	ProxyId int    `json:"proxyId" gorm:"index:idx_proxy_events_proxy_at,priority:1"`
	At      int64  `json:"at" gorm:"index:idx_proxy_events_proxy_at,priority:2"`
	Source  string `json:"source"`
	Kind    string `json:"kind"`
	Class   string `json:"class"`
	Detail  string `json:"detail" gorm:"type:text"`
}

// CommandTree caches the command tree a ZenithProxy version exported.
type CommandTree struct {
	Id            int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Hash          string `json:"hash" gorm:"uniqueIndex;not null"`
	ZenithVersion string `json:"zenithVersion"`
	Tree          string `json:"-" gorm:"type:text"`
	UpdatedAt     int64  `json:"updatedAt"`
}
