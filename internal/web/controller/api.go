package controller

import (
	"net/http"
	"strings"

	"z-ui/internal/database/model"
	"z-ui/internal/web/middleware"
	"z-ui/internal/web/service/panel"
	"z-ui/internal/web/session"

	"github.com/gin-gonic/gin"
)

// APIController mounts the panel REST API under /panel/api.
type APIController struct {
	BaseController
	userService     panel.UserService
	apiTokenService panel.ApiTokenService
}

func NewAPIController(g *gin.RouterGroup) *APIController {
	a := &APIController{}
	a.initRouter(g)
	return a
}

func (a *APIController) checkAPIAuth(c *gin.Context) {
	if after, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); ok {
		if row, matched := a.apiTokenService.MatchToken(after); matched {
			if u, err := a.userService.GetFirstUser(); err == nil {
				session.SetAPIAuthUser(c, u)
			}
			c.Set("api_authed", true)
			c.Set("api_token_scope", row.Scope)
			c.Next()
			return
		}
	}
	if !session.IsLogin(c) {
		// A presented bearer is not an anonymous scan: 401 tells a bad token
		// apart from a wrong base path (NoRoute still 404s).
		if strings.HasPrefix(c.GetHeader("Authorization"), "Bearer ") || c.GetHeader("X-Requested-With") == "XMLHttpRequest" {
			c.AbortWithStatus(http.StatusUnauthorized)
		} else {
			c.AbortWithStatus(http.StatusNotFound)
		}
		return
	}
	c.Next()
}

// monitorScopeAllow is what a read-only "monitor" token may GET (relative to /panel/api).
var monitorScopeAllow = map[string]struct{}{
	"/server/status":                  {},
	"/server/cpuHistory/:bucket":      {},
	"/server/history/:metric/:bucket": {},
	"/server/overviewHistory/:bucket": {},
	"/server/getPanelUpdateInfo":      {},
	"/proxies/list":                   {},
	"/groups/list":                    {},
	"/bw/status":                      {},
	"/queue":                          {},
}

func (a *APIController) enforceTokenScope(c *gin.Context) {
	scopeVal, ok := c.Get("api_token_scope")
	if !ok {
		c.Next()
		return
	}
	scope, _ := scopeVal.(string)
	if scope == model.ApiScopeAdmin {
		c.Next()
		return
	}
	if scope == model.ApiScopeMonitor {
		if _, allowed := monitorScopeAllow[relAPIPath(c.FullPath())]; allowed &&
			(c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead) {
			c.Next()
			return
		}
	}
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
		"success": false,
		"msg":     "this API token is not permitted to access this endpoint",
	})
}

func relAPIPath(fullPath string) string {
	_, after, ok := strings.Cut(fullPath, "/panel/api")
	if !ok {
		return ""
	}
	return after
}

func (a *APIController) initRouter(g *gin.RouterGroup) {
	api := g.Group("/panel/api")
	api.Use(a.checkAPIAuth)
	api.Use(a.enforceTokenScope)
	api.Use(middleware.CSRFMiddleware(getRemoteIp))

	NewServerController(api.Group("/server"))
	NewSettingController(api)
	NewFleetController(api)
}
