package httpapi

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"mail/internal/gmail"
)

type Mailbox interface {
	ListThreads(ctx context.Context, accessToken, split string) ([]gmail.Thread, error)
	GetThread(ctx context.Context, accessToken, id string) (gmail.Thread, error)
	ModifyThread(ctx context.Context, accessToken, id, action string) error
	SendMail(ctx context.Context, accessToken string, req gmail.SendRequest) error
}

type modifyMailRequest struct {
	Action string `json:"action" binding:"required"`
}

func (s *Server) accessToken(c *gin.Context) (string, bool) {
	if s.Mail == nil || s.Auth == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "mail is not configured"})
		return "", false
	}
	tok, err := s.Auth.Token(c.Request.Context(), c.GetString("user_id"), accountID(c))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return "", false
	}
	return tok.AccessToken, true
}

func (s *Server) listThreads(c *gin.Context) {
	token, ok := s.accessToken(c)
	if !ok {
		return
	}
	split := c.DefaultQuery("split", "important")
	threads, err := s.Mail.ListThreads(c.Request.Context(), token, split)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"threads": threads})
}

func (s *Server) getThread(c *gin.Context) {
	token, ok := s.accessToken(c)
	if !ok {
		return
	}
	th, err := s.Mail.GetThread(c.Request.Context(), token, c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, th)
}

func (s *Server) modifyThread(c *gin.Context) {
	token, ok := s.accessToken(c)
	if !ok {
		return
	}
	var req modifyMailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := s.Mail.ModifyThread(c.Request.Context(), token, c.Param("id"), req.Action); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) sendMail(c *gin.Context) {
	token, ok := s.accessToken(c)
	if !ok {
		return
	}
	var req gmail.SendRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := s.Mail.SendMail(c.Request.Context(), token, req); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.Status(http.StatusNoContent)
}
