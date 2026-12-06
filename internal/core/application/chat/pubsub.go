package chat

import (
	"context"
	"encoding/json"
	"time"

	"github.com/maryam-nokohan/secure-chat/internal/adapters/primary/websocket"
	domainCall "github.com/maryam-nokohan/secure-chat/internal/core/domain/call"
	domainChat "github.com/maryam-nokohan/secure-chat/internal/core/domain/chat"
	"github.com/maryam-nokohan/secure-chat/internal/core/domain/message"
	"github.com/maryam-nokohan/secure-chat/internal/core/ports"
	"github.com/maryam-nokohan/secure-chat/pkg"
)

const maxCallSignalAge = 30 * time.Second

type PubSubService struct {
	broker ports.MessageBroker
	hub    *websocket.Hub
}

func NewPubSubService(broker ports.MessageBroker, hub *websocket.Hub) *PubSubService {
	return &PubSubService{broker: broker, hub: hub}
}

type routeEnvelope struct {
	RoomID string `json:"room_id"`
}

func (p *PubSubService) forward(ctx context.Context, payload []byte) {
	var env routeEnvelope
	if err := json.Unmarshal(payload, &env); err != nil {
		pkg.LogError(err)
		return
	}
	p.hub.BroadcastToRoom(env.RoomID, payload)
}

func (p *PubSubService) forwardCall(ctx context.Context, payload []byte) {
	var env domainCall.Envelope
	if err := json.Unmarshal(payload, &env); err != nil {
		pkg.LogError(err)
		return
	}
	if env.SentAt > 0 && time.Since(time.Unix(env.SentAt, 0)) > maxCallSignalAge {
		return
	}
	for _, userID := range env.To {
		p.hub.SendToUser(userID, env.Payload)
	}
}

func (p *PubSubService) Start(ctx context.Context) error {
	pkg.LogInfo("Subscribing to NATS subject: " + message.ChatSubject)
	if err := p.broker.Subscribe(ctx, message.ChatSubject, p.forward); err != nil {
		return err
	}
	pkg.LogInfo("Subscribing to NATS subject: " + domainChat.PresenceSubject)
	if err := p.broker.Subscribe(ctx, domainChat.PresenceSubject, p.forward); err != nil {
		return err
	}
	pkg.LogInfo("Subscribing to NATS subject: " + domainCall.Subject)
	return p.broker.Subscribe(ctx, domainCall.Subject, p.forwardCall)
}