package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/maryam-nokohan/secure-chat/internal/core/ports"
	domainCall "github.com/maryam-nokohan/secure-chat/internal/core/domain/call"
)

type CallHandler struct {
	svc ports.CallServiceI
	ice ports.ICEProvider
}

func NewCallHandler(svc ports.CallServiceI, ice ports.ICEProvider) *CallHandler {
	return &CallHandler{svc: svc, ice: ice}
}

func callActor(c *gin.Context) (domainCall.CallActor, bool) {
	idVal, _ := c.Get("userID")
	nameVal, _ := c.Get("username")
	idStr, _ := idVal.(string)
	name, _ := nameVal.(string)
	id, err := uuid.FromString(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user"})
		return domainCall.CallActor{}, false
	}
	return domainCall.CallActor{ID: id, Username: name}, true
}

func callRoomID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid room id"})
		return uuid.Nil, false
	}
	return id, true
}

func writeCallError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domainCall.ErrCallForbidden), errors.Is(err, domainCall.ErrNoActiveCall):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, domainCall.ErrCallInProgress):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, domainCall.ErrCallsDisabled):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	}
}

// GET /calls/ice
func (h *CallHandler) ICE(c *gin.Context) {
	actor, ok := callActor(c)
	if !ok {
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"ice_servers": h.ice.ICEServers(actor.ID.String())})
}

// GET /rooms/:id/call
func (h *CallHandler) Status(c *gin.Context) {
	actor, ok := callActor(c)
	if !ok {
		return
	}
	roomID, ok := callRoomID(c)
	if !ok {
		return
	}
	st, err := h.svc.ActiveGroup(c.Request.Context(), actor, roomID)
	if err != nil {
		writeCallError(c, err)
		return
	}
	if !st.Active {
		c.JSON(http.StatusOK, gin.H{"active": false})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"active":       true,
		"call_id":      st.CallID,
		"media":        st.Media,
		"initiator":    st.Initiator,
		"started_at":   st.StartedAt,
		"participants": st.Participants,
	})
}

func joinJSON(j *domainCall.GroupJoin) gin.H {
	return gin.H{
		"call_id":       j.CallID,
		"media":         j.Media,
		"url":           j.URL,
		"token":         j.Token,
		"encrypted_key": j.EncryptedKey,
	}
}

// POST /rooms/:id/call  {media, keys}
func (h *CallHandler) Start(c *gin.Context) {
	actor, ok := callActor(c)
	if !ok {
		return
	}
	roomID, ok := callRoomID(c)
	if !ok {
		return
	}
	var req struct {
		Media string            `json:"media" binding:"required"`
		Keys  map[string]string `json:"keys" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "media and keys are required"})
		return
	}
	join, err := h.svc.StartGroup(c.Request.Context(), actor, roomID, req.Media, req.Keys)
	if err != nil {
		writeCallError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, joinJSON(join))
}

// POST /rooms/:id/call/join
func (h *CallHandler) Join(c *gin.Context) {
	actor, ok := callActor(c)
	if !ok {
		return
	}
	roomID, ok := callRoomID(c)
	if !ok {
		return
	}
	join, err := h.svc.JoinGroup(c.Request.Context(), actor, roomID)
	if err != nil {
		writeCallError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, joinJSON(join))
}

// POST /rooms/:id/call/leave
func (h *CallHandler) Leave(c *gin.Context) {
	actor, ok := callActor(c)
	if !ok {
		return
	}
	roomID, ok := callRoomID(c)
	if !ok {
		return
	}
	if err := h.svc.LeaveGroup(c.Request.Context(), actor, roomID); err != nil {
		writeCallError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "left"})
}