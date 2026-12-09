package livekit

import (
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/maryam-nokohan/secure-chat/internal/core/ports"
	"github.com/maryam-nokohan/secure-chat/pkg"
)

type Config struct {
	URL       string 
	APIKey    string
	APISecret string
}

type TokenIssuer struct{ cfg Config }

func NewTokenIssuer(cfg Config) (ports.MediaTokenIssuer, error) {
	if cfg.APIKey == "" || cfg.APISecret == "" {
		return nil, errors.New("livekit: LIVEKIT_API_KEY and LIVEKIT_API_SECRET are required")
	}
	if !strings.HasPrefix(cfg.URL, "ws://") && !strings.HasPrefix(cfg.URL, "wss://") {
		return nil, errors.New("livekit: LIVEKIT_URL must start with ws:// or wss://")
	}
	pkg.LogInfo("Initializing LiveKit token issuer (" + cfg.URL + ")")
	return &TokenIssuer{cfg: cfg}, nil
}

func (t *TokenIssuer) PublicURL() string { return t.cfg.URL }

func (t *TokenIssuer) IssueRoomToken(room, identity, displayName string, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"iss":  t.cfg.APIKey,
		"sub":  identity,
		"name": displayName,
		"nbf":  jwt.NewNumericDate(now),
		"exp":  jwt.NewNumericDate(now.Add(ttl)),
		"video": map[string]any{
			"room":         room,
			"roomJoin":     true,
			"canPublish":   true,
			"canSubscribe": true,
			"canPublishData": false,
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(t.cfg.APISecret))
}