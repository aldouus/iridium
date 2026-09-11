package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"mail/internal/domain"
)

type refreshDraftRequest struct {
	ThreadID string `json:"thread_id" binding:"required"`
	Type     string `json:"type"`
}

func (s *Server) listAutoDrafts(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"auto_drafts": s.Store.ListAutoDrafts(accountID(c))})
}

func (s *Server) refreshAutoDraft(c *gin.Context) {
	var req refreshDraftRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Type == "" {
		req.Type = "response"
	}
	now := time.Now().UnixMilli()
	existing, ok := s.Store.GetAutoDraft(accountID(c), req.ThreadID)
	if ok && existing.State == "user_owned" {
		c.JSON(http.StatusConflict, gin.H{"error": "user_owned", "auto_draft": existing})
		return
	}
	d := domain.AutoDraft{
		AccountID: accountID(c),
		ThreadID:  req.ThreadID,
		Type:      req.Type,
		State:     "pending",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if ok {
		d.CreatedAt = existing.CreatedAt
		d.GmailDraftID = existing.GmailDraftID
	}
	d = s.Store.PutAutoDraft(d)
	c.JSON(http.StatusAccepted, d)
}
