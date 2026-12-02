package controller

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"z-ui/internal/bw"
	"z-ui/internal/database/model"
	"z-ui/internal/web/service"
	"z-ui/internal/zenlace"

	"github.com/gin-gonic/gin"
)

const commandTimeout = 30 * time.Second

// FleetController serves the proxies, groups, zenlace and betterWaking API.
type FleetController struct {
	proxies  service.ProxyService
	groups   service.GroupService
	settings service.SettingService
}

func NewFleetController(api *gin.RouterGroup) *FleetController {
	a := &FleetController{}
	p := api.Group("/proxies")
	p.GET("/list", a.list)
	p.GET("/avatar/:id", a.avatar)
	p.GET("/events/:id", a.events)
	p.GET("/tree/:id", a.tree)
	p.POST("/update", a.update)
	p.POST("/bw", a.setBw)
	p.POST("/unlink/:id", a.unlink)
	p.POST("/command/:id", a.command)
	p.POST("/commandMany", a.commandMany)
	p.POST("/refresh/:id", a.refresh)

	z := api.Group("/zenlace")
	z.GET("/token", a.tokenInfo)
	z.POST("/generate", a.generateToken)
	z.POST("/revoke", a.revokeToken)

	g := api.Group("/groups")
	g.GET("/list", a.listGroups)
	g.POST("/save", a.saveGroup)
	g.POST("/del/:id", a.deleteGroup)

	b := api.Group("/bw")
	b.GET("/status", a.bwStatus)
	b.POST("/config", a.bwConfig)
	b.POST("/tick", a.bwTick)

	api.GET("/queue", a.queue)
	return a
}

func idParam(c *gin.Context) (int, bool) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id < 0 {
		jsonMsg(c, "invalid id", errors.New("invalid id"))
		return 0, false
	}
	return id, true
}

func (a *FleetController) list(c *gin.Context) {
	rows, err := a.proxies.List()
	jsonObj(c, rows, err)
}

func (a *FleetController) avatar(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	png, hash, err := a.proxies.Avatar(id)
	if err != nil || len(png) == 0 {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "private, max-age=300")
	c.Header("ETag", `"`+hash+`"`)
	c.Data(http.StatusOK, "image/png", png)
}

func (a *FleetController) events(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	evs, err := a.proxies.Events(id, limit)
	jsonObj(c, evs, err)
}

func (a *FleetController) tree(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), commandTimeout)
	defer cancel()
	tree, err := a.proxies.Tree(ctx, id)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.noTree"), err)
		return
	}
	jsonObj(c, tree, nil)
}

type updateForm struct {
	Ids   []int              `json:"ids"`
	Patch service.ProxyPatch `json:"patch"`
}

func (a *FleetController) update(c *gin.Context) {
	var f updateForm
	if err := c.ShouldBindJSON(&f); err != nil {
		jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.saved"), err)
		return
	}
	err := a.proxies.Update(f.Ids, f.Patch)
	if err == nil && f.Patch.BwEnabled != nil && *f.Patch.BwEnabled {
		service.BetterWaking.PrepareProxies(f.Ids)
	}
	jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.saved"), err)
}

type bwForm struct {
	Ids     []int `json:"ids"`
	Enabled bool  `json:"enabled"`
}

func (a *FleetController) setBw(c *gin.Context) {
	var f bwForm
	if err := c.ShouldBindJSON(&f); err != nil {
		jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.saved"), err)
		return
	}
	enabled := f.Enabled
	err := a.proxies.Update(f.Ids, service.ProxyPatch{BwEnabled: &enabled})
	if err == nil && enabled {
		service.BetterWaking.PrepareProxies(f.Ids)
	}
	if err == nil && !enabled {
		go clearDirectives(f.Ids)
	}
	jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.saved"), err)
}

// clearDirectives hands proxies back to plain ZenithProxy behaviour.
func clearDirectives(ids []int) {
	for _, id := range ids {
		ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
		_, _ = zenlace.Default().Directive(ctx, id, "clear", nil)
		cancel()
	}
}

func (a *FleetController) unlink(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.unlinked"), a.proxies.Unlink(id))
}

type commandForm struct {
	Ids  []int  `json:"ids"`
	Line string `json:"line"`
}

func (a *FleetController) command(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var f commandForm
	if err := c.ShouldBindJSON(&f); err != nil {
		jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.commandFailed"), err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), commandTimeout)
	defer cancel()
	res, err := a.proxies.Command(ctx, id, f.Line)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.commandFailed"), err)
		return
	}
	jsonObj(c, res, nil)
}

type commandResult struct {
	Id     int             `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// commandMany runs the same line on several proxies in parallel.
func (a *FleetController) commandMany(c *gin.Context) {
	var f commandForm
	if err := c.ShouldBindJSON(&f); err != nil || len(f.Ids) == 0 {
		jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.commandFailed"), errors.New("no proxies selected"))
		return
	}
	out := make([]commandResult, len(f.Ids))
	var wg sync.WaitGroup
	for i, id := range f.Ids {
		wg.Add(1)
		go func(i, id int) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
			defer cancel()
			res, err := a.proxies.Command(ctx, id, f.Line)
			out[i] = commandResult{Id: id, Result: res}
			if err != nil {
				out[i].Error = err.Error()
			}
		}(i, id)
	}
	wg.Wait()
	jsonObj(c, out, nil)
}

func (a *FleetController) refresh(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	zenlace.Default().AskState(id)
	jsonObj(c, true, nil)
}

type tokenInfo struct {
	Token     *model.ZenlaceToken `json:"token"`
	PanelUrl  string              `json:"panelUrl"`
	PinCert   bool                `json:"pinCert"`
	Generated string              `json:"generated,omitempty"`
}

// panelURL is the address proxies dial: the configured one, else the one the
// browser used (scheme, host and web base path).
func (a *FleetController) panelURL(c *gin.Context) string {
	if u, _ := a.settings.GetZenlacePublicUrl(); strings.TrimSpace(u) != "" {
		return u
	}
	scheme := "http"
	if c.Request.TLS != nil || (isTrustedForwardedRequest(c) && strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")) {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host + c.GetString("base_path")
}

// certPin is the SHA-256 of the panel certificate, for self-signed panels.
func certPin(certFile string) (string, error) {
	raw, err := os.ReadFile(certFile)
	if err != nil {
		return "", err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return "", errors.New("certificate file is not PEM")
	}
	if _, err := x509.ParseCertificate(block.Bytes); err != nil {
		return "", err
	}
	sum := sha256.Sum256(block.Bytes)
	return hex.EncodeToString(sum[:]), nil
}

func (a *FleetController) tokenInfo(c *gin.Context) {
	tok, err := zenlace.CurrentToken()
	pin, _ := a.settings.GetZenlacePinCert()
	jsonObj(c, tokenInfo{Token: tok, PanelUrl: a.panelURL(c), PinCert: pin}, err)
}

type generateForm struct {
	Hours float64 `json:"hours"`
}

func (a *FleetController) generateToken(c *gin.Context) {
	var f generateForm
	if err := c.ShouldBindJSON(&f); err != nil || f.Hours <= 0 || f.Hours > 24*365 {
		jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.tokenFailed"), errors.New("validity must be between 1 minute and 1 year"))
		return
	}
	pin := ""
	if pinOn, _ := a.settings.GetZenlacePinCert(); pinOn {
		certFile, _ := a.settings.GetCertFile()
		p, err := certPin(certFile)
		if err != nil {
			jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.tokenFailed"), err)
			return
		}
		pin = p
	}
	url := a.panelURL(c)
	token, row, err := zenlace.GenerateToken(time.Duration(f.Hours*float64(time.Hour)), url, pin)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.tokenFailed"), err)
		return
	}
	jsonObj(c, tokenInfo{Token: row, PanelUrl: url, PinCert: pin != "", Generated: token}, nil)
}

func (a *FleetController) revokeToken(c *gin.Context) {
	jsonMsg(c, I18nWeb(c, "pages.proxies.toasts.tokenRevoked"), zenlace.RevokeTokens())
}

func (a *FleetController) listGroups(c *gin.Context) {
	gs, err := a.groups.List()
	jsonObj(c, gs, err)
}

func (a *FleetController) saveGroup(c *gin.Context) {
	var g model.ProxyGroup
	if err := c.ShouldBindJSON(&g); err != nil {
		jsonMsg(c, I18nWeb(c, "pages.groups.toasts.saved"), err)
		return
	}
	err := a.groups.Save(&g)
	jsonMsgObj(c, I18nWeb(c, "pages.groups.toasts.saved"), g, err)
}

func (a *FleetController) deleteGroup(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	jsonMsg(c, I18nWeb(c, "pages.groups.toasts.deleted"), a.groups.Delete(id))
}

func (a *FleetController) bwStatus(c *gin.Context) {
	jsonObj(c, service.BetterWaking.Status(), nil)
}

type bwConfigForm struct {
	Enabled bool      `json:"enabled"`
	Config  bw.Config `json:"config"`
	// TimeZone is the zone activeHours uses on the proxies (America/Mexico_City by default).
	TimeZone string `json:"timeZone"`
}

func (a *FleetController) bwConfig(c *gin.Context) {
	var f bwConfigForm
	if err := c.ShouldBindJSON(&f); err != nil {
		jsonMsg(c, I18nWeb(c, "pages.betterwaking.toasts.saved"), err)
		return
	}
	if f.TimeZone != "" {
		if _, err := time.LoadLocation(f.TimeZone); err != nil {
			jsonMsg(c, I18nWeb(c, "pages.betterwaking.toasts.saved"), err)
			return
		}
		if err := a.settings.SetZenithTimeZone(f.TimeZone); err != nil {
			jsonMsg(c, I18nWeb(c, "pages.betterwaking.toasts.saved"), err)
			return
		}
	}
	jsonMsg(c, I18nWeb(c, "pages.betterwaking.toasts.saved"), service.BetterWaking.SaveGeneral(f.Enabled, f.Config))
}

func (a *FleetController) bwTick(c *gin.Context) {
	service.BetterWaking.Tick(time.Now())
	jsonObj(c, service.BetterWaking.Status(), nil)
}

func (a *FleetController) queue(c *gin.Context) {
	jsonObj(c, service.VC.Snapshot(), nil)
}
