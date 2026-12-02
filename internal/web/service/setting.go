package service

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"z-ui/internal/config"
	"z-ui/internal/database"
	"z-ui/internal/database/model"
	"z-ui/internal/logger"
	"z-ui/internal/util/common"
	"z-ui/internal/util/random"
	"z-ui/internal/util/reflect_util"
	"z-ui/internal/util/totp"
	"z-ui/internal/web/entity"
)

const (
	DefaultTrustedProxyCIDRs = "127.0.0.1/32,::1/128"
	DefaultZenithTimeZone    = "America/Mexico_City"
	maxRegexLength           = 2048
)

var defaultValueMap = map[string]string{
	"networkTrafficMode":      "legacy",
	"networkTrafficInterface": "",
	"webListen":               "",
	"webDomain":               "",
	"webPort":                 "2053",
	"webCertFile":             "",
	"webKeyFile":              "",
	"secret":                  random.Seq(32),
	"panelGuid":               uuid.NewString(),
	"webBasePath":             normalizeBasePath(getEnv("ZUI_INIT_WEB_BASE_PATH", "/")),
	"sessionMaxAge":           "360",
	"publicIpRefreshMinutes":  "5",
	"publicIpv6Detect":        "true",
	"publicIpv4Override":      "",
	"publicIpv6Override":      "",
	"trustedProxyCIDRs":       DefaultTrustedProxyCIDRs,
	"pageSize":                "25",
	"datepicker":              "gregorian",
	"timeLocation":            "Local",
	"twoFactorEnable":         "false",
	"twoFactorToken":          "",
	"devChannelEnable":        "false",
	"zenlacePublicUrl":        "",
	"zenlacePinCert":          "false",
	"zenithTimeZone":          DefaultZenithTimeZone,
	// betterWaking (general pool); the group plans live in proxy_groups.bw_config.
	"bwEnabled": "false",
	"bwConfig":  "",
}

// SettingService reads and writes the key/value panel settings.
type SettingService struct{}

func normalizeBasePath(basePath string) string {
	if !strings.HasPrefix(basePath, "/") {
		basePath = "/" + basePath
	}
	if !strings.HasSuffix(basePath, "/") {
		basePath += "/"
	}
	return basePath
}

func (s *SettingService) GetAllSetting() (*entity.AllSetting, error) {
	db := database.GetDB()
	settings := make([]*model.Setting, 0)
	if err := db.Model(model.Setting{}).Find(&settings).Error; err != nil {
		return nil, err
	}
	allSetting := &entity.AllSetting{}
	t := reflect.TypeFor[entity.AllSetting]()
	v := reflect.ValueOf(allSetting).Elem()
	fields := reflect_util.GetFields(t)

	setSetting := func(key, value string) (err error) {
		defer func() {
			if panicErr := recover(); panicErr != nil {
				err = errors.New(fmt.Sprint(panicErr))
			}
		}()
		var field reflect.StructField
		found := false
		for _, f := range fields {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == key {
				field, found = f, true
				break
			}
		}
		if !found {
			return nil
		}
		fieldV := v.FieldByName(field.Name)
		switch t := fieldV.Interface().(type) {
		case int:
			n, err := strconv.ParseInt(effectiveSettingValue(key, value), 10, 64)
			if err != nil {
				return err
			}
			fieldV.SetInt(n)
		case string:
			fieldV.SetString(value)
		case bool:
			fieldV.SetBool(effectiveSettingValue(key, value) == "true")
		default:
			return common.NewErrorf("unknown field %v type %v", key, t)
		}
		return nil
	}

	keyMap := map[string]bool{}
	for _, setting := range settings {
		if err := setSetting(setting.Key, setting.Value); err != nil {
			return nil, err
		}
		keyMap[setting.Key] = true
	}
	for key, value := range defaultValueMap {
		if keyMap[key] {
			continue
		}
		if err := setSetting(key, value); err != nil {
			return nil, err
		}
	}
	return allSetting, nil
}

// GetAllSettingView is the browser-safe view: the 2FA secret is redacted.
func (s *SettingService) GetAllSettingView() (*entity.AllSettingView, error) {
	allSetting, err := s.GetAllSetting()
	if err != nil {
		return nil, err
	}
	view := &entity.AllSettingView{AllSetting: *allSetting}
	view.HasTwoFactorToken = strings.TrimSpace(allSetting.TwoFactorToken) != ""
	view.TwoFactorToken = ""
	return view, nil
}

func getEnv(key, fallback string) string {
	val, ok := os.LookupEnv(key)
	if !ok {
		return fallback
	}
	val = strings.TrimSpace(val)
	if val == "" {
		return fallback
	}
	return val
}

func (s *SettingService) ResetSettings() error {
	return database.GetDB().Transaction(func(tx *gorm.DB) error {
		return tx.Where("1 = 1").Delete(model.Setting{}).Error
	})
}

func (s *SettingService) getSetting(key string) (*model.Setting, error) {
	setting := &model.Setting{}
	err := database.GetDB().Model(model.Setting{}).Where("key = ?", key).First(setting).Error
	if err != nil {
		return nil, err
	}
	return setting, nil
}

func (s *SettingService) saveSetting(key string, value string) error {
	setting, err := s.getSetting(key)
	db := database.GetDB()
	if database.IsNotFound(err) {
		return db.Create(&model.Setting{Key: key, Value: value}).Error
	} else if err != nil {
		return err
	}
	setting.Value = value
	return db.Save(setting).Error
}

func (s *SettingService) getString(key string) (string, error) {
	setting, err := s.getSetting(key)
	if database.IsNotFound(err) {
		value, ok := defaultValueMap[key]
		if !ok {
			return "", common.NewErrorf("key <%v> not in defaultValueMap", key)
		}
		return value, nil
	} else if err != nil {
		return "", err
	}
	return setting.Value, nil
}

func (s *SettingService) setString(key string, value string) error {
	return s.saveSetting(key, value)
}

func effectiveSettingValue(key, stored string) string {
	if stored == "" {
		if def, ok := defaultValueMap[key]; ok {
			return def
		}
	}
	return stored
}

func (s *SettingService) getBool(key string) (bool, error) {
	str, err := s.getString(key)
	if err != nil {
		return false, err
	}
	return strconv.ParseBool(effectiveSettingValue(key, str))
}

func (s *SettingService) setBool(key string, value bool) error {
	return s.setString(key, strconv.FormatBool(value))
}

func (s *SettingService) getInt(key string) (int, error) {
	str, err := s.getString(key)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(effectiveSettingValue(key, str))
}

func (s *SettingService) setInt(key string, value int) error {
	return s.setString(key, strconv.Itoa(value))
}

func (s *SettingService) GetListen() (string, error)    { return s.getString("webListen") }
func (s *SettingService) SetListen(ip string) error     { return s.setString("webListen", ip) }
func (s *SettingService) GetWebDomain() (string, error) { return s.getString("webDomain") }

// PanelEgressProxyURL is kept for the panel updater; Z-UI always connects directly.
func (s *SettingService) PanelEgressProxyURL() string { return "" }

// NewProxiedHTTPClient returns the client the panel uses for its own outbound requests.
func (s *SettingService) NewProxiedHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout}
}

func (s *SettingService) GetTwoFactorEnable() (bool, error) { return s.getBool("twoFactorEnable") }
func (s *SettingService) SetTwoFactorEnable(value bool) error {
	return s.setBool("twoFactorEnable", value)
}
func (s *SettingService) GetTwoFactorToken() (string, error) { return s.getString("twoFactorToken") }
func (s *SettingService) SetTwoFactorToken(value string) error {
	return s.setString("twoFactorToken", value)
}
func (s *SettingService) GetPort() (int, error) { return s.getInt("webPort") }
func (s *SettingService) SetCertFile(webCertFile string) error {
	return s.setString("webCertFile", webCertFile)
}
func (s *SettingService) GetCertFile() (string, error) { return s.getString("webCertFile") }
func (s *SettingService) SetKeyFile(webKeyFile string) error {
	return s.setString("webKeyFile", webKeyFile)
}
func (s *SettingService) GetKeyFile() (string, error) { return s.getString("webKeyFile") }
func (s *SettingService) GetPublicIpRefreshMinutes() (int, error) {
	return s.getInt("publicIpRefreshMinutes")
}
func (s *SettingService) GetPublicIpv6Detect() (bool, error) { return s.getBool("publicIpv6Detect") }
func (s *SettingService) GetPublicIpv4Override() (string, error) {
	return s.getString("publicIpv4Override")
}
func (s *SettingService) GetPublicIpv6Override() (string, error) {
	return s.getString("publicIpv6Override")
}
func (s *SettingService) GetSessionMaxAge() (int, error) { return s.getInt("sessionMaxAge") }
func (s *SettingService) GetTrustedProxyCIDRs() (string, error) {
	return s.getString("trustedProxyCIDRs")
}
func (s *SettingService) GetPageSize() (int, error)          { return s.getInt("pageSize") }
func (s *SettingService) GetDatepicker() (string, error)     { return s.getString("datepicker") }
func (s *SettingService) GetDevChannelEnable() (bool, error) { return s.getBool("devChannelEnable") }
func (s *SettingService) SetDevChannelEnable(value bool) error {
	return s.setBool("devChannelEnable", value)
}
func (s *SettingService) GetZenlacePublicUrl() (string, error) {
	return s.getString("zenlacePublicUrl")
}
func (s *SettingService) GetZenlacePinCert() (bool, error) { return s.getBool("zenlacePinCert") }
func (s *SettingService) SetZenithTimeZone(name string) error {
	return s.setString("zenithTimeZone", name)
}
func (s *SettingService) GetBwEnabled() (bool, error)    { return s.getBool("bwEnabled") }
func (s *SettingService) SetBwEnabled(value bool) error  { return s.setBool("bwEnabled", value) }
func (s *SettingService) GetBwConfig() (string, error)   { return s.getString("bwConfig") }
func (s *SettingService) SetBwConfig(value string) error { return s.setString("bwConfig", value) }

// GetZenithTimeZone is the zone betterWaking schedules in; an invalid stored value falls back to UTC.
func (s *SettingService) GetZenithTimeZone() *time.Location {
	name, err := s.getString("zenithTimeZone")
	if err != nil || name == "" {
		name = DefaultZenithTimeZone
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

func (s *SettingService) VerifyTwoFactorCode(code string) error {
	enabled, err := s.GetTwoFactorEnable()
	if err != nil {
		return err
	}
	if !enabled {
		return nil
	}
	token, err := s.GetTwoFactorToken()
	if err != nil {
		return err
	}
	if strings.TrimSpace(token) == "" || !totp.VerifyWithSkew(token, strings.TrimSpace(code), time.Now()) {
		return common.NewError("invalid two factor code")
	}
	return nil
}

// GetListenPort returns the port the panel actually listens on: a valid
// ZUI_PORT overrides the stored webPort.
func (s *SettingService) GetListenPort() (int, error) {
	if port, configured, err := config.GetPortOverride(); configured && err == nil {
		return port, nil
	}
	return s.GetPort()
}

func (s *SettingService) SetPort(port int) error {
	if port <= 0 || port > 65535 {
		return common.NewError("web port is not a valid port:", port)
	}
	return s.setInt("webPort", port)
}

// DirectHTTPSConfigured reports whether the next panel start serves TLS itself:
// the stored certificate and key must both be set and load as a pair.
func (s *SettingService) DirectHTTPSConfigured() bool {
	certFile, certErr := s.GetCertFile()
	keyFile, keyErr := s.GetKeyFile()
	if certErr != nil || keyErr != nil || certFile == "" || keyFile == "" {
		return false
	}
	_, err := tls.LoadX509KeyPair(certFile, keyFile)
	return err == nil
}

func (s *SettingService) GetSecret() ([]byte, error) {
	secret, err := s.getString("secret")
	if secret == "" || secret == defaultValueMap["secret"] {
		if secret == "" {
			secret = defaultValueMap["secret"]
		}
		if saveErr := s.saveSetting("secret", secret); saveErr != nil {
			logger.Warning("save secret failed:", saveErr)
		}
	}
	return []byte(secret), err
}

// GetPanelGuid returns this panel's stable identifier, persisting it on first read.
func (s *SettingService) GetPanelGuid() (string, error) {
	guid, err := s.getString("panelGuid")
	if err != nil {
		return "", err
	}
	if guid == defaultValueMap["panelGuid"] {
		if saveErr := s.saveSetting("panelGuid", guid); saveErr != nil {
			logger.Warning("save panelGuid failed:", saveErr)
		}
	}
	return guid, nil
}

func (s *SettingService) SetBasePath(basePath string) error {
	return s.setString("webBasePath", normalizeBasePath(basePath))
}

func (s *SettingService) GetBasePath() (string, error) {
	basePath, err := s.getString("webBasePath")
	if err != nil {
		return "", err
	}
	return normalizeBasePath(basePath), nil
}

func (s *SettingService) GetTimeLocation() (*time.Location, error) {
	l, err := s.getString("timeLocation")
	if err != nil {
		return nil, err
	}
	location, err := time.LoadLocation(l)
	if err != nil {
		logger.Errorf("location <%v> not exist, using UTC", l)
		return time.UTC, nil
	}
	return location, nil
}

func (s *SettingService) UpdateAllSetting(allSetting *entity.AllSetting) error {
	preserveTrafficSelection := allSetting.NetworkTrafficMode == ""
	if err := validateNetworkTrafficSettings(allSetting); err != nil {
		return err
	}
	if allSetting.TwoFactorEnable && strings.TrimSpace(allSetting.TwoFactorToken) == "" {
		value, err := s.GetTwoFactorToken()
		if err != nil {
			return err
		}
		allSetting.TwoFactorToken = value
	}
	if allSetting.TwoFactorEnable {
		if !totp.ValidSecret(allSetting.TwoFactorToken) {
			return errors.New("two-factor secret must be a non-empty base32 key")
		}
		allSetting.TwoFactorToken = totp.NormalizeSecret(allSetting.TwoFactorToken)
	}
	if err := allSetting.CheckValid(); err != nil {
		return err
	}

	v := reflect.ValueOf(allSetting).Elem()
	fields := reflect_util.GetFields(reflect.TypeFor[entity.AllSetting]())
	return database.GetDB().Transaction(func(tx *gorm.DB) error {
		var existing []*model.Setting
		if err := tx.Find(&existing).Error; err != nil {
			return err
		}
		byKey := make(map[string]*model.Setting, len(existing))
		currentTraffic := networkTrafficConfig{}
		for _, st := range existing {
			byKey[st.Key] = st
			switch st.Key {
			case "networkTrafficMode":
				currentTraffic.mode = st.Value
			case "networkTrafficInterface":
				currentTraffic.iface = st.Value
			}
		}
		if err := validateNetworkTrafficInterfaceChange(allSetting, currentTraffic); err != nil {
			return err
		}
		for _, field := range fields {
			key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if preserveTrafficSelection && (key == "networkTrafficMode" || key == "networkTrafficInterface") {
				continue
			}
			value := fmt.Sprint(v.FieldByName(field.Name).Interface())
			if st, ok := byKey[key]; ok {
				if st.Value == value {
					continue
				}
				st.Value = value
				if err := tx.Save(st).Error; err != nil {
					return err
				}
				continue
			}
			if err := tx.Create(&model.Setting{Key: key, Value: value}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func ValidateRegex(pattern string) error {
	if len(pattern) > maxRegexLength {
		return common.NewErrorf("Regular expression must not exceed %d characters", maxRegexLength)
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return common.NewError("Regular expression is invalid:", err)
	}
	return nil
}

func extractHostname(host string) string {
	h, _, err := net.SplitHostPort(host)
	if err != nil {
		h = host
	}
	ip := net.ParseIP(h)
	if ip == nil || ip.To4() != nil {
		return h
	}
	return "[" + h + "]"
}

// GetDefaultSettings reports the effective values pages need before the full settings load.
func (s *SettingService) GetDefaultSettings(host string) (any, error) {
	pageSize, err := s.GetPageSize()
	if err != nil {
		return nil, err
	}
	datepicker, _ := s.GetDatepicker()
	webDomain, _ := s.GetWebDomain()
	devChannel, _ := s.GetDevChannelEnable()
	return map[string]any{
		"pageSize":         pageSize,
		"datepicker":       datepicker,
		"webDomain":        webDomain,
		"host":             extractHostname(host),
		"devChannelEnable": devChannel,
		"isDevBuild":       config.IsDevBuild(),
		"accessLogEnable":  false,
	}, nil
}

// GetFactoryDefaults returns the shipped default of every user-editable setting.
func (s *SettingService) GetFactoryDefaults() map[string]string {
	result := make(map[string]string)
	for _, field := range reflect_util.GetFields(reflect.TypeFor[entity.AllSetting]()) {
		key, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if key == "" || key == "twoFactorToken" {
			continue
		}
		if value, ok := defaultValueMap[key]; ok {
			result[key] = value
		}
	}
	return result
}
