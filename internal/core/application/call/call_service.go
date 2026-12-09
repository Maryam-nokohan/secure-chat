package call

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/gofrs/uuid"

	domainCall "github.com/maryam-nokohan/secure-chat/internal/core/domain/call"
	domainChat "github.com/maryam-nokohan/secure-chat/internal/core/domain/chat"
	"github.com/maryam-nokohan/secure-chat/internal/core/ports"
	"github.com/maryam-nokohan/secure-chat/pkg"
)

const (
	maxSignalBytes = 32 << 10
	maxCallAge     = 12 * time.Hour
	tokenTTL       = 6 * time.Hour
)

type Service struct {
	chatSvc ports.ChatServiceI
	broker  ports.MessageBroker
	media   ports.MediaTokenIssuer

	mu     sync.Mutex
	groups map[uuid.UUID]*domainCall.GroupCall
}

func NewService(chatSvc ports.ChatServiceI, broker ports.MessageBroker, media ports.MediaTokenIssuer) ports.CallServiceI {
	pkg.LogInfo("Init CallService...")
	return &Service{
		chatSvc: chatSvc,
		broker:  broker,
		media:   media,
		groups:  make(map[uuid.UUID]*domainCall.GroupCall),
	}
}

func hasMember(room *domainChat.Room, id uuid.UUID) bool {
	for _, u := range room.Users {
		if u.ID == id {
			return true
		}
	}
	return false
}

func membersExcept(room *domainChat.Room, skip uuid.UUID) []string {
	out := make([]string, 0, len(room.Users))
	for _, u := range room.Users {
		if u.ID != skip {
			out = append(out, u.ID.String())
		}
	}
	return out
}

func (s *Service) memberRoom(ctx context.Context, roomID, userID uuid.UUID) (*domainChat.Room, error) {
	room, err := s.chatSvc.GetRoom(ctx, roomID)
	if err != nil || !hasMember(room, userID) {
		return nil, domainCall.ErrCallForbidden
	}
	return room, nil
}

func (s *Service) publish(ctx context.Context, to []string, sig domainCall.Signal) error {
	payload, err := json.Marshal(sig)
	if err != nil {
		return err
	}
	env, err := json.Marshal(domainCall.Envelope{To: to, Payload: payload, SentAt: time.Now().Unix()})
	if err != nil {
		return err
	}
	return s.broker.Publish(ctx, domainCall.Subject, env)
}

// 1:1 calls

func (s *Service) RelayP2P(ctx context.Context, actor domainCall.CallActor, sig domainCall.Signal) error {
	switch sig.Type {
	case domainCall.TypeInvite, domainCall.TypeAccept, domainCall.TypeDecline, domainCall.TypeEnd, domainCall.TypeSignal:
	default:
		return errors.New("unknown call message")
	}
	if sig.CallID == "" || len(sig.CallID) > 64 {
		return errors.New("invalid call id")
	}
	if len(sig.Data) > maxSignalBytes {
		return errors.New("call signal too large")
	}
	roomID, err := uuid.FromString(sig.RoomID)
	if err != nil {
		return errors.New("invalid room id")
	}
	toID, err := uuid.FromString(sig.To)
	if err != nil || toID == actor.ID {
		return errors.New("invalid call recipient")
	}
	room, err := s.memberRoom(ctx, roomID, actor.ID)
	if err != nil {
		return err
	}
	if !room.IsDirect {
		return errors.New("1:1 calls are only available in private conversations")
	}
	if !hasMember(room, toID) {
		return domainCall.ErrCallForbidden
	}
	if sig.Type == domainCall.TypeInvite && !domainCall.ValidMedia(sig.Media) {
		return errors.New("media must be 'audio' or 'video'")
	}

	out := domainCall.Signal{
		Type:     sig.Type,
		CallID:   sig.CallID,
		RoomID:   sig.RoomID,
		Mode:     domainCall.ModeP2P,
		From:     actor.ID.String(),
		Username: actor.Username,
	}
	if sig.Type == domainCall.TypeInvite {
		out.Media = sig.Media
	}
	if sig.Type == domainCall.TypeSignal {
		out.Data = sig.Data
	}
	return s.publish(ctx, []string{toID.String()}, out)
}

//  group calls

func (s *Service) liveLocked(roomID uuid.UUID) *domainCall.GroupCall {
	gc := s.groups[roomID]
	if gc != nil && time.Since(gc.StartedAt) > maxCallAge {
		delete(s.groups, roomID)
		return nil
	}
	return gc
}

func (s *Service) joinInfo(gc *domainCall.GroupCall, actor domainCall.CallActor) (*domainCall.GroupJoin, error) {
	token, err := s.media.IssueRoomToken("call-"+gc.ID, actor.ID.String(), actor.Username, tokenTTL)
	if err != nil {
		return nil, err
	}
	return &domainCall.GroupJoin{
		CallID:       gc.ID,
		Media:        gc.Media,
		URL:          s.media.PublicURL(),
		Token:        token,
		EncryptedKey: gc.Keys[actor.ID.String()],
	}, nil
}

func (s *Service) StartGroup(ctx context.Context, actor domainCall.CallActor, roomID uuid.UUID, media string, keys map[string]string) (*domainCall.GroupJoin, error) {
	if s.media == nil {
		return nil, domainCall.ErrCallsDisabled
	}
	if !domainCall.ValidMedia(media) {
		return nil, errors.New("media must be 'audio' or 'video'")
	}
	room, err := s.memberRoom(ctx, roomID, actor.ID)
	if err != nil {
		return nil, err
	}
	if room.IsDirect {
		return nil, errors.New("private conversations use direct calls")
	}

	wrapped := make(map[string]string, len(room.Users))
	for _, u := range room.Users {
		if k := keys[u.ID.String()]; k != "" {
			wrapped[u.ID.String()] = k
		}
	}
	if wrapped[actor.ID.String()] == "" {
		return nil, errors.New("the call key is missing")
	}

	id, err := uuid.NewV4()
	if err != nil {
		return nil, err
	}
	gc := &domainCall.GroupCall{
		ID:            id.String(),
		RoomID:        roomID,
		Media:         media,
		InitiatorID:   actor.ID,
		InitiatorName: actor.Username,
		Keys:          wrapped,
		StartedAt:     time.Now(),
		Participants:  map[uuid.UUID]struct{}{actor.ID: {}},
	}
	join, err := s.joinInfo(gc, actor)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	if s.liveLocked(roomID) != nil {
		s.mu.Unlock()
		return nil, domainCall.ErrCallInProgress
	}
	s.groups[roomID] = gc
	s.mu.Unlock()

	invite := domainCall.Signal{
		Type:     domainCall.TypeInvite,
		CallID:   gc.ID,
		RoomID:   roomID.String(),
		Mode:     domainCall.ModeGroup,
		Media:    media,
		From:     actor.ID.String(),
		Username: actor.Username,
	}
	if err := s.publish(ctx, membersExcept(room, actor.ID), invite); err != nil {
		pkg.LogError(err)
	}
	return join, nil
}

func (s *Service) JoinGroup(ctx context.Context, actor domainCall.CallActor, roomID uuid.UUID) (*domainCall.GroupJoin, error) {
	if s.media == nil {
		return nil, domainCall.ErrCallsDisabled
	}
	if _, err := s.memberRoom(ctx, roomID, actor.ID); err != nil {
		return nil, err
	}

	s.mu.Lock()
	gc := s.liveLocked(roomID)
	if gc == nil {
		s.mu.Unlock()
		return nil, domainCall.ErrNoActiveCall
	}
	if gc.Keys[actor.ID.String()] == "" {
		s.mu.Unlock()
		return nil, errors.New("you were not able to receive this call's encryption key")
	}
	gc.Participants[actor.ID] = struct{}{}
	s.mu.Unlock()

	return s.joinInfo(gc, actor)
}

func (s *Service) LeaveGroup(ctx context.Context, actor domainCall.CallActor, roomID uuid.UUID) error {
	s.removeParticipant(ctx, roomID, actor.ID)
	return nil
}

func (s *Service) removeParticipant(ctx context.Context, roomID, userID uuid.UUID) {
	s.mu.Lock()
	gc := s.groups[roomID]
	if gc == nil {
		s.mu.Unlock()
		return
	}
	delete(gc.Participants, userID)
	ended := len(gc.Participants) == 0
	if ended {
		delete(s.groups, roomID)
	}
	s.mu.Unlock()

	if ended {
		s.announceEnded(ctx, gc)
	}
}

func (s *Service) announceEnded(ctx context.Context, gc *domainCall.GroupCall) {
	room, err := s.chatSvc.GetRoom(ctx, gc.RoomID)
	if err != nil {
		pkg.LogError(err)
		return
	}
	sig := domainCall.Signal{
		Type:   domainCall.TypeEnded,
		CallID: gc.ID,
		RoomID: gc.RoomID.String(),
		Mode:   domainCall.ModeGroup,
	}
	if err := s.publish(ctx, membersExcept(room, uuid.Nil), sig); err != nil {
		pkg.LogError(err)
	}
}

func (s *Service) ActiveGroup(ctx context.Context, actor domainCall.CallActor, roomID uuid.UUID) (*domainCall.GroupStatus, error) {
	if _, err := s.memberRoom(ctx, roomID, actor.ID); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	gc := s.liveLocked(roomID)
	if gc == nil {
		return &domainCall.GroupStatus{Active: false}, nil
	}
	return &domainCall.GroupStatus{
		Active:       true,
		CallID:       gc.ID,
		Media:        gc.Media,
		Initiator:    gc.InitiatorName,
		StartedAt:    gc.StartedAt,
		Participants: len(gc.Participants),
	}, nil
}

func (s *Service) UserDisconnected(ctx context.Context, userID string) {
	id, err := uuid.FromString(userID)
	if err != nil {
		return
	}
	s.mu.Lock()
	var rooms []uuid.UUID
	for roomID, gc := range s.groups {
		if _, in := gc.Participants[id]; in {
			rooms = append(rooms, roomID)
		}
	}
	s.mu.Unlock()

	for _, roomID := range rooms {
		s.removeParticipant(ctx, roomID, id)
	}
}
