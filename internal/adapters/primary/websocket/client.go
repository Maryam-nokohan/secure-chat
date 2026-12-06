package websocket

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gofrs/uuid"
	"github.com/gorilla/websocket"
	domainCall "github.com/maryam-nokohan/secure-chat/internal/core/domain/call"
	"github.com/maryam-nokohan/secure-chat/internal/core/domain/message"
	"github.com/maryam-nokohan/secure-chat/internal/core/ports"
	"github.com/maryam-nokohan/secure-chat/pkg"
)

type Client struct {
	ID       string
	Username string
	Conn     *websocket.Conn
	Send     chan []byte
	Room     string
	Hub      *Hub
	Broker   ports.MessageBroker
	ChatSvc  ports.ChatServiceI
	CallSvc  ports.CallServiceI
}

func (c *Client) publish(payload []byte) {
	if err := c.Broker.Publish(context.Background(), message.ChatSubject, payload); err != nil {
		pkg.LogError(err)
		c.Hub.BroadcastToRoom(c.Room, payload)
	}
}

func (c *Client) sendJSON(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	select {
	case c.Send <- b:
	default:
	}
}

func (c *Client) handleCall(in IncomingMessage) {
	if c.CallSvc == nil {
		c.sendJSON(map[string]string{"type": "call_error", "call_id": in.CallID, "reason": "calls are not available"})
		return
	}
	actor := domainCall.CallActor{ID: uuid.FromStringOrNil(c.ID), Username: c.Username}
	sig := domainCall.Signal{
		Type:   in.Type,
		CallID: in.CallID,
		RoomID: in.RoomID,
		Media:  in.Media,
		To:     in.To,
		Data:   in.Data,
	}
	if err := c.CallSvc.RelayP2P(context.Background(), actor, sig); err != nil {
		c.sendJSON(map[string]string{"type": "call_error", "call_id": in.CallID, "reason": err.Error()})
	}
}

func (c *Client) ReadPump(msgSvc ports.MessageServiceI) {
	defer func() {
		c.Hub.Unregister <- c
		if c.CallSvc != nil {
			c.CallSvc.UserDisconnected(context.Background(), c.ID)
		}
		c.Conn.Close()
	}()

	for {
		_, raw, err := c.Conn.ReadMessage()
		if err != nil {
			break
		}

		var incoming IncomingMessage
		if err := json.Unmarshal(raw, &incoming); err != nil {
			continue
		}

		switch incoming.Type {
		case "join":
			roomID, err := uuid.FromString(incoming.RoomID)
			if err != nil {
				continue
			}
			userID, err := uuid.FromString(c.ID)
			if err != nil {
				continue
			}
			room, err := c.ChatSvc.GetRoom(context.Background(), roomID)
			if err != nil {
				continue
			}
			isMember := false
			for _, u := range room.Users {
				if u.ID == userID {
					isMember = true
					break
				}
			}
			if !isMember {
				denied, _ := json.Marshal(map[string]string{
					"type": "join_denied", "room_id": incoming.RoomID,
				})
				select {
				case c.Send <- denied:
				default:
				}
				continue
			}

			c.Hub.JoinRoom(c, incoming.RoomID)
			ack, _ := json.Marshal(map[string]string{
				"type": "joined", "room_id": incoming.RoomID,
			})
			select {
			case c.Send <- ack:
			default:
			}

		case "message":
			if c.Room == "" {
				continue
			}
			if incoming.Ciphertext == "" || incoming.Nonce == "" || len(incoming.Keys) == 0 {
				continue
			}

			roomID := uuid.FromStringOrNil(c.Room)
			senderID := uuid.FromStringOrNil(c.ID)

			saved, err := msgSvc.SaveGroupMessage(
				context.Background(), roomID, senderID, c.Username,
				incoming.Ciphertext, incoming.Nonce, incoming.Keys,
			)
			if err != nil {
				continue
			}

			out := message.PubSubMessage{
				Type: "message", ID: saved.ID.String(), SenderID: c.ID, Username: c.Username, RoomID: c.Room,
				Ciphertext: incoming.Ciphertext, Nonce: incoming.Nonce, Keys: incoming.Keys,
				Time: saved.CreatedAt.Format(time.RFC3339),
			}
			payload, err := json.Marshal(out)
			if err != nil {
				continue
			}
			c.publish(payload)

		case "edit":
			if c.Room == "" {
				continue
			}
			msgID, err := uuid.FromString(incoming.MessageID)
			if err != nil {
				continue
			}
			if incoming.Ciphertext == "" || incoming.Nonce == "" || len(incoming.Keys) == 0 {
				continue
			}
			senderID := uuid.FromStringOrNil(c.ID)
			realRoomID, err := msgSvc.EditMessage(
				context.Background(), msgID, senderID,
				incoming.Ciphertext, incoming.Nonce, incoming.Keys,
			)
			if err != nil {
				denied, _ := json.Marshal(map[string]string{"type": "action_denied", "reason": err.Error()})
				select {
				case c.Send <- denied:
				default:
				}
				continue
			}

			out := message.PubSubMessage{
				Type: "edit", MessageID: incoming.MessageID, SenderID: c.ID, Username: c.Username, RoomID: realRoomID.String(),
				Ciphertext: incoming.Ciphertext, Nonce: incoming.Nonce, Keys: incoming.Keys,
				Time: time.Now().UTC().Format(time.RFC3339),
			}
			payload, err := json.Marshal(out)
			if err != nil {
				continue
			}
			c.publish(payload)

		case "delete":
			if c.Room == "" {
				continue
			}
			msgID, err := uuid.FromString(incoming.MessageID)
			if err != nil {
				continue
			}
			senderID := uuid.FromStringOrNil(c.ID)
			realRoomID, err := msgSvc.DeleteMessage(context.Background(), msgID, senderID)
			if err != nil {
				denied, _ := json.Marshal(map[string]string{"type": "action_denied", "reason": err.Error()})
				select {
				case c.Send <- denied:
				default:
				}
				continue
			}

			out := message.PubSubMessage{
				Type: "delete", MessageID: incoming.MessageID, SenderID: c.ID, RoomID: realRoomID.String(),
				Time: time.Now().UTC().Format(time.RFC3339),
			}
			payload, err := json.Marshal(out)
			if err != nil {
				continue
			}
			c.publish(payload)

		case domainCall.TypeInvite, domainCall.TypeAccept, domainCall.TypeDecline, domainCall.TypeEnd, domainCall.TypeSignal:
			c.handleCall(incoming)
		}
	}
}

func (c *Client) WritePump() {
	defer c.Conn.Close()
	for msg := range c.Send {
		if err := c.Conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			return
		}
	}
	c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
}