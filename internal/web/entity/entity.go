// Package entity holds the request/response shapes shared by controllers and services.
package entity

import (
	"crypto/tls"
	"math"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode"

	"z-ui/internal/util/common"
)

// Msg is the envelope every panel JSON endpoint answers with.
type Msg struct {
	Success bool   `json:"success"`
	Msg     string `json:"msg"`
	Obj     any    `json:"obj"`
}

type PanelRestart struct {
	Port     int  `json:"port" example:"2053"`
	TLS      bool `json:"tls" example:"false"`
	NextPort int  `json:"nextPort" example:"2053"`
	NextTLS  bool `json:"nextTls" example:"false"`
}

// AllSetting is every user-editable panel setting.
type AllSetting struct {
	WebListen     string `json:"webListen" form:"webListen"`
	WebDomain     string `json:"webDomain" form:"webDomain"`
	WebPort       int    `json:"webPort" form:"webPort" validate:"gte=1,lte=65535"`
	WebCertFile   string `json:"webCertFile" form:"webCertFile"`
	WebKeyFile    string `json:"webKeyFile" form:"webKeyFile"`
	WebBasePath   string `json:"webBasePath" form:"webBasePath"`
	SessionMaxAge int    `json:"sessionMaxAge" form:"sessionMaxAge" validate:"gte=1,lte=525600"`

	PublicIpRefreshMinutes  int    `json:"publicIpRefreshMinutes" form:"publicIpRefreshMinutes" validate:"gte=0,lte=10080"`
	PublicIpv6Detect        bool   `json:"publicIpv6Detect" form:"publicIpv6Detect"`
	PublicIpv4Override      string `json:"publicIpv4Override" form:"publicIpv4Override"`
	PublicIpv6Override      string `json:"publicIpv6Override" form:"publicIpv6Override"`
	TrustedProxyCIDRs       string `json:"trustedProxyCIDRs" form:"trustedProxyCIDRs"`
	NetworkTrafficMode      string `json:"networkTrafficMode" form:"networkTrafficMode" validate:"omitempty,oneof=legacy auto manual"`
	NetworkTrafficInterface string `json:"networkTrafficInterface" form:"networkTrafficInterface"`

	PageSize   int    `json:"pageSize" form:"pageSize" validate:"gte=0,lte=1000"`
	Datepicker string `json:"datepicker" form:"datepicker"`

	TimeLocation    string `json:"timeLocation" form:"timeLocation"`
	TwoFactorEnable bool   `json:"twoFactorEnable" form:"twoFactorEnable"`
	TwoFactorToken  string `json:"twoFactorToken" form:"twoFactorToken"`

	// ZenlacePublicUrl is the panel URL proxies dial; empty means "the URL the browser used".
	ZenlacePublicUrl string `json:"zenlacePublicUrl" form:"zenlacePublicUrl"`
	// ZenlacePinCert embeds the panel certificate fingerprint in new tokens (self-signed panels).
	ZenlacePinCert bool `json:"zenlacePinCert" form:"zenlacePinCert"`
	// ZenithTimeZone is the zone betterWaking plans in (the one activeHours uses on the proxies).
	ZenithTimeZone string `json:"zenithTimeZone" form:"zenithTimeZone"`
}

type AllSettingView struct {
	AllSetting

	HasTwoFactorToken bool `json:"hasTwoFactorToken"`
}

func pathHasForbiddenChar(s string) bool {
	for _, r := range s {
		if r == '\\' || r == ' ' || r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// checkIPOrCIDRList rejects the first comma-separated entry that is neither a
// bare address nor a CIDR, naming it with the caller's message.
func checkIPOrCIDRList(list, message string) error {
	for entry := range strings.SplitSeq(list, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if ip := net.ParseIP(entry); ip != nil {
			continue
		}
		if _, _, err := net.ParseCIDR(entry); err != nil {
			return common.NewError(message, entry)
		}
	}
	return nil
}

// normalizeDomain stores the domain in the form the Host header is compared in;
// a scheme, port, path or inner space could never match, so it is refused.
func normalizeDomain(name, value string) (string, error) {
	domain := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(value)), ".")
	if domain == "" || net.ParseIP(domain) != nil {
		return domain, nil
	}
	if strings.ContainsAny(domain, ":/@[]?#\\") || strings.IndexFunc(domain, unicode.IsSpace) >= 0 {
		return "", common.NewErrorf("%s must be a bare host name without scheme, port or path: %s", name, value)
	}
	return domain, nil
}

func (s *AllSetting) CheckValid() error {
	domain, err := normalizeDomain("web domain", s.WebDomain)
	if err != nil {
		return err
	}
	s.WebDomain = domain

	if s.WebListen != "" && net.ParseIP(s.WebListen) == nil {
		return common.NewError("web listen is not valid ip:", s.WebListen)
	}
	if s.WebPort <= 0 || s.WebPort > math.MaxUint16 {
		return common.NewError("web port is not a valid port:", s.WebPort)
	}
	if s.WebCertFile != "" || s.WebKeyFile != "" {
		if _, err := tls.LoadX509KeyPair(s.WebCertFile, s.WebKeyFile); err != nil {
			return common.NewErrorf("cert file <%v> or key file <%v> invalid: %v", s.WebCertFile, s.WebKeyFile, err)
		}
	}
	if pathHasForbiddenChar(s.WebBasePath) {
		return common.NewError("URI path contains an invalid character:", "web base path")
	}
	if !strings.HasPrefix(s.WebBasePath, "/") {
		s.WebBasePath = "/" + s.WebBasePath
	}
	if !strings.HasSuffix(s.WebBasePath, "/") {
		s.WebBasePath += "/"
	}

	if err := checkPublicIPOverride(s.PublicIpv4Override, true); err != nil {
		return err
	}
	if err := checkPublicIPOverride(s.PublicIpv6Override, false); err != nil {
		return err
	}
	if err := checkIPOrCIDRList(s.TrustedProxyCIDRs, "trusted proxy CIDR is not valid:"); err != nil {
		return err
	}
	if _, err := time.LoadLocation(s.TimeLocation); err != nil {
		return common.NewError("time location not exist:", s.TimeLocation)
	}
	if s.ZenithTimeZone != "" {
		if _, err := time.LoadLocation(s.ZenithTimeZone); err != nil {
			return common.NewError("time location not exist:", s.ZenithTimeZone)
		}
	}
	if u := strings.TrimSpace(s.ZenlacePublicUrl); u != "" {
		parsed, err := url.Parse(u)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
			return common.NewError("zenlace public URL must be an absolute http(s) URL:", u)
		}
		if !strings.HasSuffix(u, "/") {
			u += "/"
		}
		s.ZenlacePublicUrl = u
	}
	return nil
}

// checkPublicIPOverride accepts an empty value or a bare address of the
// family; the override is shown on the overview and used in backup filenames.
func checkPublicIPOverride(value string, wantV4 bool) error {
	if value == "" {
		return nil
	}
	ip, err := netip.ParseAddr(value)
	if err != nil || ip.Zone() != "" || ip.Is4() != wantV4 || ip.Is4In6() {
		family := "IPv6"
		if wantV4 {
			family = "IPv4"
		}
		return common.NewErrorf("public %s override is not a valid %s address: %s", family, family, value)
	}
	return nil
}
