// Package zenlace is the panel side of the link with Z-LK: the single
// enrollment token, per-proxy credentials and the persistent WebSocket.
package zenlace

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"z-ui/internal/database"
	"z-ui/internal/database/model"

	"gorm.io/gorm"
)

// TokenPrefix versions the token format shared with Z-LK (ZenlaceToken.java).
const TokenPrefix = "zlk1."

// TokenPayload is the JSON inside a token: panel URL, token id, secret, cert pin.
type TokenPayload struct {
	URL    string `json:"u"`
	ID     string `json:"i"`
	Secret string `json:"s"`
	Pin    string `json:"p"`
}

func EncodeToken(p TokenPayload) string {
	raw, _ := json.Marshal(p)
	return TokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
}

func DecodeToken(s string) (TokenPayload, error) {
	var p TokenPayload
	body, ok := strings.CutPrefix(strings.TrimSpace(s), TokenPrefix)
	if !ok {
		return p, errors.New("not a zenlace token")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(body, "="))
	if err != nil {
		return p, err
	}
	return p, json.Unmarshal(raw, &p)
}

func randomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashSecret(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func sameHash(a, b string) bool {
	return len(a) == len(b) && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

var (
	ErrTokenInvalid = errors.New("zenlace token expired or invalid")
	ErrUnauthorized = errors.New("unknown zenlace credential")
)

// GenerateToken replaces the active token: only one is ever valid.
func GenerateToken(validity time.Duration, panelURL, pin string) (string, *model.ZenlaceToken, error) {
	if validity <= 0 {
		return "", nil, errors.New("validity must be positive")
	}
	secret := randomString(32)
	now := time.Now()
	tok := &model.ZenlaceToken{
		TokenId:    randomString(12),
		SecretHash: hashSecret(secret),
		CreatedAt:  now.Unix(),
		ExpiresAt:  now.Add(validity).Unix(),
	}
	err := database.GetDB().Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.ZenlaceToken{}).Where("revoked = ?", false).Update("revoked", true).Error; err != nil {
			return err
		}
		return tx.Create(tok).Error
	})
	if err != nil {
		return "", nil, err
	}
	return EncodeToken(TokenPayload{URL: panelURL, ID: tok.TokenId, Secret: secret, Pin: pin}), tok, nil
}

// CurrentToken is the newest unrevoked token, expired or not; nil when none.
func CurrentToken() (*model.ZenlaceToken, error) {
	var tok model.ZenlaceToken
	err := database.GetDB().Where("revoked = ?", false).Order("id desc").First(&tok).Error
	if database.IsNotFound(err) {
		return nil, nil
	}
	return &tok, err
}

func RevokeTokens() error {
	return database.GetDB().Model(&model.ZenlaceToken{}).Where("revoked = ?", false).Update("revoked", true).Error
}

// EnrollRequest is what `.zLK zenlace <token>` posts (ZenlaceClient.enroll).
type EnrollRequest struct {
	TokenID       string `json:"tokenId"`
	TokenSecret   string `json:"tokenSecret"`
	InstanceID    string `json:"instanceId"`
	Username      string `json:"username"`
	UUID          string `json:"uuid"`
	PluginVersion string `json:"pluginVersion"`
	ZenithVersion string `json:"zenithVersion"`
	McVersion     string `json:"mcVersion"`
}

// Enroll checks the token and hands back a fresh per-proxy credential. A proxy
// that was linked before (same instance id or Minecraft UUID) keeps its row.
func Enroll(req EnrollRequest, now time.Time) (int, string, error) {
	db := database.GetDB()
	var tok model.ZenlaceToken
	if err := db.Where("token_id = ?", req.TokenID).First(&tok).Error; err != nil {
		return 0, "", ErrTokenInvalid
	}
	if tok.Revoked || now.Unix() > tok.ExpiresAt || !sameHash(tok.SecretHash, hashSecret(req.TokenSecret)) {
		return 0, "", ErrTokenInvalid
	}
	credential := randomString(32)
	var proxy model.Proxy
	err := db.Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&model.Proxy{})
		switch {
		case req.InstanceID != "" && req.UUID != "":
			q = q.Where("instance_id = ? OR uuid = ?", req.InstanceID, req.UUID)
		case req.InstanceID != "":
			q = q.Where("instance_id = ?", req.InstanceID)
		case req.UUID != "":
			q = q.Where("uuid = ?", req.UUID)
		default:
			q = q.Where("1 = 0")
		}
		err := q.Order("unlinked asc, id desc").First(&proxy).Error
		if err != nil && !database.IsNotFound(err) {
			return err
		}
		proxy.InstanceId = req.InstanceID
		if req.Username != "" {
			proxy.Username = req.Username
		}
		if req.UUID != "" {
			proxy.Uuid = req.UUID
		}
		proxy.CredentialHash = hashSecret(credential)
		proxy.Unlinked = false
		proxy.UnlinkedAt = 0
		proxy.LinkedAt = now.Unix()
		proxy.PluginVersion = req.PluginVersion
		proxy.ZenithVersion = req.ZenithVersion
		proxy.McVersion = req.McVersion
		if proxy.PrioOverride == "" {
			proxy.PrioOverride = model.PrioAuto
		}
		if err := tx.Save(&proxy).Error; err != nil {
			return err
		}
		return tx.Model(&model.ZenlaceToken{}).Where("id = ?", tok.Id).Update("uses", gorm.Expr("uses + 1")).Error
	})
	if err != nil {
		return 0, "", err
	}
	return proxy.Id, credential, nil
}

// Authenticate resolves "Bearer <proxyId>.<credential>". revoked is true only
// for a credential that matches an unlinked row, so the plugin wipes itself
// solely when the user unlinked it; anything else is a plain 401 it retries.
func Authenticate(header string) (proxy *model.Proxy, revoked bool, err error) {
	token, ok := strings.CutPrefix(strings.TrimSpace(header), "Bearer ")
	if !ok {
		return nil, false, ErrUnauthorized
	}
	idStr, cred, ok := strings.Cut(strings.TrimSpace(token), ".")
	id, convErr := strconv.Atoi(idStr)
	if !ok || convErr != nil || id <= 0 || cred == "" {
		return nil, false, ErrUnauthorized
	}
	var p model.Proxy
	if err := database.GetDB().Where("id = ?", id).First(&p).Error; err != nil {
		return nil, false, ErrUnauthorized
	}
	if p.CredentialHash == "" || !sameHash(p.CredentialHash, hashSecret(cred)) {
		return nil, false, ErrUnauthorized
	}
	if p.Unlinked {
		return nil, true, ErrUnauthorized
	}
	return &p, false, nil
}

// MarkUnlinked turns the row into a tombstone; the credential hash stays so the
// proxy is told "revoked" the next time it dials in.
func MarkUnlinked(id int, now time.Time) error {
	return database.GetDB().Model(&model.Proxy{}).Where("id = ?", id).
		Updates(map[string]any{"unlinked": true, "unlinked_at": now.Unix(), "bw_enabled": false}).Error
}
