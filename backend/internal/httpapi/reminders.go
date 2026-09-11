package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"mail/internal/domain"
)

type reminderRequest struct {
	ThreadID      string `json:"thread_id" binding:"required"`
	FireAt        int64  `json:"fire_at" binding:"required"`
	Mode          string `json:"mode"`
	CancelOnReply bool   `json:"cancel_on_reply"`
}

func (s *Server) listReminders(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"reminders": s.Store.ListReminders(accountID(c))})
}

func (s *Server) createReminder(c *gin.Context) {
	var req reminderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Mode == "" {
		req.Mode = "snooze"
	}
	r := s.Store.PutReminder(domain.Reminder{
		AccountID:     accountID(c),
		ThreadID:      req.ThreadID,
		FireAt:        req.FireAt,
		Mode:          req.Mode,
		CancelOnReply: req.CancelOnReply,
	})
	c.JSON(http.StatusCreated, r)
}

func (s *Server) deleteReminder(c *gin.Context) {
	if !s.Store.DeleteReminder(accountID(c), c.Param("id")) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.Status(http.StatusNoContent)
}
