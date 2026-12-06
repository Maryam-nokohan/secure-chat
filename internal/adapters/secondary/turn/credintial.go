// Package turn issues short-lived coturn credentials 
package turn

import (
	"crypto/hmac"
	"crypto/sha1" 
	"encoding/base64"
	"fmt"
	"time"

	"github.com/maryam-nokohan/secure-chat/internal/core/domain/call"
	"github.com/maryam-nokohan/secure-chat/internal/core/ports"
	"github.com/maryam-nokohan/secure-chat/pkg"
)

type Config struct {
	URLs   []string 
	Secret string
	TTL    time.Duration
}

type Provider struct{ cfg Config }

func New(cfg Config) ports.ICEProvider {
	if cfg.TTL <= 0 {
		cfg.TTL = time.Hour
	}
	if len(cfg.URLs) == 0 || cfg.Secret == "" {
		pkg.LogInfo("TURN_URLS/TURN_SECRET not set: 1:1 calls fall back to a public STUN server (dev only, no relay)")
	}
	return &Provider{cfg: cfg}
}

func (p *Provider) ICEServers(userID string) []call.ICEServer {
	if len(p.cfg.URLs) == 0 || p.cfg.Secret == "" {
		return []call.ICEServer{{URLs: []string{"stun:stun.l.google.com:19302"}}}
	}
	username := fmt.Sprintf("%d:%s", time.Now().Add(p.cfg.TTL).Unix(), userID)
	mac := hmac.New(sha1.New, []byte(p.cfg.Secret))
	mac.Write([]byte(username))
	return []call.ICEServer{{
		URLs:       p.cfg.URLs,
		Username:   username,
		Credential: base64.StdEncoding.EncodeToString(mac.Sum(nil)),
	}}
}