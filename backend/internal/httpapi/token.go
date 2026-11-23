package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *Server) accessToken(c *gin.Context) {
	if s.Auth == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "google oauth is not configured"})
		return
	}
	tok, err := s.Auth.Token(c.Request.Context(), c.GetString("user_id"), accountID(c))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	s.maybeWatch(c, accountID(c), tok.AccessToken)
	c.JSON(http.StatusOK, gin.H{
		"access_token": tok.AccessToken,
		"expires_at":   tok.Expiry.Unix(),
	})
}

func (s *Server) maybeWatch(c *gin.Context, account, access string) {
	if s.Watch == nil || s.Cfg.PubSubTopic == "" || access == "" || account == "" {
		return
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	if s.watched == nil {
		s.watched = map[string]time.Time{}
	}
	if time.Since(s.watched[account]) < 12*time.Hour {
		return
	}
	ctx := c.Request.Context()
	if err := s.Watch.Watch(ctx, access, s.Cfg.PubSubTopic); err != nil {
		return
	}
	s.watched[account] = time.Now()
}
