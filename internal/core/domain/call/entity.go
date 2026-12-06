package call

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/gofrs/uuid"
)

const Subject = "chat.call"

var (
	ErrCallForbidden  = errors.New("room not found")
	ErrNoActiveCall   = errors.New("there is no active call in this room")
	ErrCallInProgress = errors.New("a call is already in progress in this room")
	ErrCallsDisabled  = errors.New("group calls are not configured on this server")
)

const (
	ModeP2P   = "p2p"   // 1:1
	ModeGroup = "group" // SFU

	MediaAudio = "audio"
	MediaVideo = "video"

	TypeInvite  = "call_invite"
	TypeAccept  = "call_accept"
	TypeDecline = "call_decline"
	TypeEnd     = "call_end"
	TypeSignal  = "call_signal"
	TypeEnded   = "call_ended"
)

func ValidMedia(m string) bool { return m == MediaAudio || m == MediaVideo }

type Signal struct {
	Type     string          `json:"type"`
	CallID   string          `json:"call_id"`
	RoomID   string          `json:"room_id,omitempty"`
	Mode     string          `json:"mode,omitempty"`
	Media    string          `json:"media,omitempty"`
	To       string          `json:"to,omitempty"`
	From     string          `json:"from,omitempty"`
	Username string          `json:"username,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"`
}

type Envelope struct {
	To      []string        `json:"to"`
	Payload json.RawMessage `json:"payload"`
	SentAt  int64           `json:"sent_at"`
}

type GroupCall struct {
	ID            string
	RoomID        uuid.UUID
	Media         string
	InitiatorID   uuid.UUID
	InitiatorName string
	Keys          map[string]string
	StartedAt     time.Time
	Participants  map[uuid.UUID]struct{}
}

type ICEServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

type CallActor struct {
	ID       uuid.UUID
	Username string
}

type GroupJoin struct {
	CallID       string
	Media        string
	URL          string
	Token        string
	EncryptedKey string
}

type GroupStatus struct {
	Active       bool
	CallID       string
	Media        string
	Initiator    string
	StartedAt    time.Time
	Participants int
}
