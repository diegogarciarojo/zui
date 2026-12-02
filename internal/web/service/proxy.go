package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"z-ui/internal/bw"
	"z-ui/internal/database"
	"z-ui/internal/database/model"
	"z-ui/internal/vcapi"
	"z-ui/internal/zenlace"
)

// VC is the shared 2b2t.vc cache, refreshed by the panel's jobs.
var VC = vcapi.NewCache(vcapi.New())

// ProxyView is one row of the Proxies page: the stored proxy plus its live state.
type ProxyView struct {
	model.Proxy
	GroupName       string          `json:"groupName"`
	LinkUp          bool            `json:"linkUp"`
	RemoteIp        string          `json:"remoteIp"`
	ConnectedAt     int64           `json:"connectedAt"`
	StateAt         int64           `json:"stateAt"`
	State           json.RawMessage `json:"state"`
	Prio            bool            `json:"prio"`
	PrioSource      string          `json:"prioSource"`
	Phase           bw.Phase        `json:"phase"`
	PhaseReason     string          `json:"phaseReason"`
	LastDisconnect  int64           `json:"lastDisconnect"`
	DisconnectClass string          `json:"disconnectClass"`
	DisconnectText  string          `json:"disconnectReason"`
	HasAvatar       bool            `json:"hasAvatar"`
}

type ProxyService struct{}

// EffectivePrio applies the manual switch, then Z-LK's detection, then the
// 2b2t.vc tablist; source says which one decided.
func EffectivePrio(p *model.Proxy, live zenlace.Live) (bool, string) {
	switch p.PrioOverride {
	case model.PrioForced:
		return true, "manual"
	case model.PrioRegular:
		return false, "manual"
	}
	if live.HasState && live.State.PrioKnown {
		return live.State.Prio, "zenith"
	}
	if prio, known := VC.TablistPrio(p.Uuid); known {
		return prio, "2b2t.vc"
	}
	if live.HasState {
		return live.State.Prio, "zenith"
	}
	return false, "unknown"
}

// Facts gathers what betterWaking needs to classify one proxy.
func proxyFacts(p *model.Proxy, live zenlace.Live, groupEnabled bool) bw.Facts {
	prio, _ := EffectivePrio(p, live)
	f := bw.Facts{
		BwEnabled:       p.BwEnabled && groupEnabled,
		Prio:            prio,
		LinkUp:          live.LinkUp,
		LastDisconnect:  time.Unix(live.LastDisconnect, 0),
		DisconnectClass: live.DisconnectClass,
		ConnectFailures: live.ConnectFailures,
	}
	if live.HasState {
		st := live.State
		f.State = &st
		f.StateAt = time.Unix(live.StateAt, 0)
	}
	return f
}

func (s *ProxyService) linked() ([]model.Proxy, error) {
	var rows []model.Proxy
	err := database.GetDB().Omit("avatar").Where("unlinked = ?", false).Order("sort_index asc, id asc").Find(&rows).Error
	return rows, err
}

func (s *ProxyService) groups() (map[int]model.ProxyGroup, error) {
	var gs []model.ProxyGroup
	if err := database.GetDB().Find(&gs).Error; err != nil {
		return nil, err
	}
	out := make(map[int]model.ProxyGroup, len(gs))
	for _, g := range gs {
		out[g.Id] = g
	}
	return out, nil
}

func (s *ProxyService) List() ([]ProxyView, error) {
	rows, err := s.linked()
	if err != nil {
		return nil, err
	}
	groups, err := s.groups()
	if err != nil {
		return nil, err
	}
	bwOn, _ := (&SettingService{}).GetBwEnabled()
	hub := zenlace.Default()
	now := time.Now()
	out := make([]ProxyView, 0, len(rows))
	for i := range rows {
		p := &rows[i]
		live, _ := hub.Snapshot(p.Id)
		groupEnabled := bwOn
		v := ProxyView{Proxy: *p, LinkUp: live.LinkUp, RemoteIp: live.RemoteIP, ConnectedAt: live.ConnectedAt,
			StateAt: live.StateAt, LastDisconnect: live.LastDisconnect, DisconnectClass: live.DisconnectClass,
			DisconnectText: live.DisconnectReason, HasAvatar: p.AvatarHash != ""}
		if g, ok := groups[p.GroupId]; ok {
			v.GroupName = g.Name
			groupEnabled = bwOn && g.BwEnabled
		}
		if live.HasState {
			v.State = live.RawState
		} else if p.State != "" {
			v.State = json.RawMessage(p.State)
		}
		v.Prio, v.PrioSource = EffectivePrio(p, live)
		v.Phase, v.PhaseReason = bw.Classify(now, proxyFacts(p, live, groupEnabled))
		out = append(out, v)
	}
	return out, nil
}

// ProxyPatch carries the editable fields; nil means "leave unchanged".
type ProxyPatch struct {
	Remark       *string `json:"remark"`
	GroupId      *int    `json:"groupId"`
	PrioOverride *string `json:"prioOverride"`
	BwEnabled    *bool   `json:"bwEnabled"`
	Favorites    *string `json:"favorites"`
	SortIndex    *int    `json:"sortIndex"`
}

var ErrBadPrioMode = errors.New("prio mode must be auto, prio or regular")

func (s *ProxyService) Update(ids []int, patch ProxyPatch) error {
	updates := map[string]any{}
	if patch.Remark != nil {
		updates["remark"] = strings.TrimSpace(*patch.Remark)
	}
	if patch.GroupId != nil {
		if *patch.GroupId != 0 {
			var n int64
			database.GetDB().Model(&model.ProxyGroup{}).Where("id = ?", *patch.GroupId).Count(&n)
			if n == 0 {
				return errors.New("group not found")
			}
		}
		updates["group_id"] = *patch.GroupId
	}
	if patch.PrioOverride != nil {
		switch *patch.PrioOverride {
		case model.PrioAuto, model.PrioForced, model.PrioRegular:
			updates["prio_override"] = *patch.PrioOverride
		default:
			return ErrBadPrioMode
		}
	}
	if patch.BwEnabled != nil {
		updates["bw_enabled"] = *patch.BwEnabled
	}
	if patch.Favorites != nil {
		updates["favorites"] = *patch.Favorites
	}
	if patch.SortIndex != nil {
		updates["sort_index"] = *patch.SortIndex
	}
	if len(updates) == 0 || len(ids) == 0 {
		return nil
	}
	return database.GetDB().Model(&model.Proxy{}).Where("id IN ? AND unlinked = ?", ids, false).Updates(updates).Error
}

// Unlink ends a zenlace: the only way a link stops (architecture §2.4).
func (s *ProxyService) Unlink(id int) error {
	if err := zenlace.MarkUnlinked(id, time.Now()); err != nil {
		return err
	}
	zenlace.Default().Unlink(id)
	RecordEvent(id, model.EventSourcePanel, "unlinked", "", nil)
	return nil
}

func (s *ProxyService) Avatar(id int) ([]byte, string, error) {
	var p model.Proxy
	err := database.GetDB().Select("avatar", "avatar_hash").Where("id = ?", id).First(&p).Error
	return p.Avatar, p.AvatarHash, err
}

func (s *ProxyService) Events(id, limit int) ([]model.ProxyEvent, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	var evs []model.ProxyEvent
	q := database.GetDB().Order("at desc, id desc").Limit(limit)
	if id > 0 {
		q = q.Where("proxy_id = ?", id)
	}
	return evs, q.Find(&evs).Error
}

// Tree returns the command tree of the proxy's ZenithProxy version, asking the
// plugin for it when the panel has not stored that version yet.
func (s *ProxyService) Tree(ctx context.Context, id int) (json.RawMessage, error) {
	var p model.Proxy
	if err := database.GetDB().Omit("avatar").Where("id = ?", id).First(&p).Error; err != nil {
		return nil, err
	}
	var row model.CommandTree
	if p.TreeHash != "" {
		if err := database.GetDB().Where("hash = ?", p.TreeHash).First(&row).Error; err == nil {
			return json.RawMessage(row.Tree), nil
		}
	}
	raw, err := zenlace.Default().RequestTree(ctx, id)
	if err != nil {
		return nil, err
	}
	var msg struct {
		Tree json.RawMessage `json:"tree"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil || len(msg.Tree) == 0 {
		return nil, errors.New("the proxy sent no command tree")
	}
	return msg.Tree, nil
}

// Command runs one ZenithProxy command line on a proxy, as typed in Discord.
func (s *ProxyService) Command(ctx context.Context, id int, line string) (json.RawMessage, error) {
	line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "."))
	if line == "" {
		return nil, errors.New("empty command")
	}
	res, err := zenlace.Default().Command(ctx, id, line)
	if err == nil {
		RecordEvent(id, model.EventSourcePanel, "command", "", map[string]any{"line": line})
	}
	return res, err
}

// RecordEvent appends a history entry for a proxy.
func RecordEvent(proxyId int, source, kind, class string, detail map[string]any) {
	raw := []byte("{}")
	if detail != nil {
		raw, _ = json.Marshal(detail)
	}
	database.GetDB().Create(&model.ProxyEvent{ProxyId: proxyId, At: time.Now().Unix(),
		Source: source, Kind: kind, Class: class, Detail: string(raw)})
}

// PruneEvents keeps the last 60 days of history.
func PruneEvents() error {
	return database.GetDB().Where("at < ?", time.Now().AddDate(0, 0, -60).Unix()).Delete(&model.ProxyEvent{}).Error
}

type GroupService struct{}

func (s *GroupService) List() ([]model.ProxyGroup, error) {
	var gs []model.ProxyGroup
	return gs, database.GetDB().Order("id asc").Find(&gs).Error
}

// Save creates or updates a group; its betterWaking config is normalized first.
func (s *GroupService) Save(g *model.ProxyGroup) error {
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" {
		return errors.New("group name is required")
	}
	cfg := bw.DefaultConfig()
	if g.BwConfig != "" {
		if err := json.Unmarshal([]byte(g.BwConfig), &cfg); err != nil {
			return errors.New("invalid betterWaking config")
		}
	}
	raw, _ := json.Marshal(cfg.Normalize())
	g.BwConfig = string(raw)
	if g.Id == 0 {
		return database.GetDB().Create(g).Error
	}
	return database.GetDB().Model(&model.ProxyGroup{}).Where("id = ?", g.Id).
		Updates(map[string]any{"name": g.Name, "remark": g.Remark, "bw_enabled": g.BwEnabled, "bw_config": g.BwConfig}).Error
}

// Delete removes a group; its proxies go back to the general plan.
func (s *GroupService) Delete(id int) error {
	db := database.GetDB()
	if err := db.Model(&model.Proxy{}).Where("group_id = ?", id).Update("group_id", 0).Error; err != nil {
		return err
	}
	return db.Where("id = ?", id).Delete(&model.ProxyGroup{}).Error
}
