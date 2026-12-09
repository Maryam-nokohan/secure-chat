// package ports call
package ports

import (
	"context"
	"time"

	"github.com/gofrs/uuid"
	"github.com/maryam-nokohan/secure-chat/internal/core/domain/call"
)



type CallServiceI interface {
	RelayP2P(ctx context.Context, actor call.CallActor, sig call.Signal) error

	StartGroup(ctx context.Context, actor call.CallActor, roomID uuid.UUID, media string, keys map[string]string) (*call.GroupJoin, error)
	JoinGroup(ctx context.Context, actor call.CallActor, roomID uuid.UUID) (*call.GroupJoin, error)
	LeaveGroup(ctx context.Context, actor call.CallActor, roomID uuid.UUID) error
	ActiveGroup(ctx context.Context, actor call.CallActor, roomID uuid.UUID) (*call.GroupStatus, error)
	UserDisconnected(ctx context.Context, userID string)
}

type ICEProvider interface {
	ICEServers(userID string) []call.ICEServer
}

type MediaTokenIssuer interface {
	IssueRoomToken(room, identity, displayName string, ttl time.Duration) (string, error)
	PublicURL() string
}