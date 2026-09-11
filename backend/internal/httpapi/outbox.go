package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"mail/internal/domain"
)

type outboxRequest struct {
	ThreadID string `json:"thread_id" binding:"required"`
	SendAt   int64  `json:"send_at" binding:"required"`
	Raw      string `json:"raw"`
}

func (s *Server) listOutbox(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"outbox": s.Store.ListOutbox(accountID(c))})
}

func (s *Server) createOutbox(c *gin.Context) {
	var req outboxRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	item := s.Store.PutOutbox(domain.OutboxItem{
		AccountID: accountID(c),
		ThreadID:  req.ThreadID,
		SendAt:    req.SendAt,
		Raw:       req.Raw,
	})
	s.Hub.Publish(domain.NewEvent(domain.EventOutboxChanged, item.AccountID, item.ThreadID, item))
	c.JSON(http.StatusCreated, item)
}

func (s *Server) deleteOutbox(c *gin.Context) {
	if !s.Store.DeleteOutbox(accountID(c), c.Param("id")) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.Status(http.StatusNoContent)
}
