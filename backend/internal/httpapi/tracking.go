package httpapi

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"mail/internal/domain"
)

// 1×1 transparent GIF.
var pixelGIF = []byte{
	0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00,
	0x01, 0x00, 0x80, 0x00, 0x00, 0x00, 0x00, 0x00,
	0xff, 0xff, 0xff, 0x21, 0xf9, 0x04, 0x01, 0x00,
	0x00, 0x00, 0x00, 0x2c, 0x00, 0x00, 0x00, 0x00,
	0x01, 0x00, 0x01, 0x00, 0x00, 0x02, 0x02, 0x44,
	0x01, 0x00, 0x3b,
}

const openTokenTTL = 90 * 24 * time.Hour

type openTokenRequest struct {
	MessageID string `json:"message_id" binding:"required"`
	ThreadID  string `json:"thread_id"`
	Recipient string `json:"recipient"`
	TargetURL string `json:"target_url"`
}

func (s *Server) listOpens(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"opens": s.Store.ListOpens(accountID(c), 100)})
}

func (s *Server) createOpenToken(c *gin.Context) {
	var req openTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	now := time.Now()
	tok := domain.OpenToken{
		Token:     domain.NewID(),
		AccountID: accountID(c),
		MessageID: req.MessageID,
		ThreadID:  req.ThreadID,
		Recipient: req.Recipient,
		TargetURL: req.TargetURL,
		CreatedAt: now.Unix(),
		ExpiresAt: now.Add(openTokenTTL).Unix(),
	}
	s.Store.PutOpenToken(tok)
	c.JSON(http.StatusCreated, gin.H{
		"token":      tok.Token,
		"pixel_path": "/o/" + tok.Token,
		"link_path":  "/c/" + tok.Token,
		"expires_at": tok.ExpiresAt,
	})
}

func (s *Server) trackingPixel(c *gin.Context) {
	tok, ok := s.Store.GetOpenToken(c.Param("token"))
	if ok {
		s.recordOpen(c, tok)
	}
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate")
	c.Data(http.StatusOK, "image/gif", pixelGIF)
}

func (s *Server) linkRedirect(c *gin.Context) {
	tok, ok := s.Store.GetOpenToken(c.Param("token"))
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}
	s.recordOpen(c, tok)
	if !safeTarget(tok.TargetURL) {
		c.Status(http.StatusNoContent)
		return
	}
	c.Redirect(http.StatusFound, tok.TargetURL)
}

func (s *Server) recordOpen(c *gin.Context, tok domain.OpenToken) {
	o := s.Store.PutOpen(domain.Open{
		AccountID:  tok.AccountID,
		MessageID:  tok.MessageID,
		ThreadID:   tok.ThreadID,
		Recipient:  tok.Recipient,
		UserAgent:  c.GetHeader("User-Agent"),
		Device:     deviceFromUA(c.GetHeader("User-Agent")),
		RecordedAt: time.Now().UnixMilli(),
	})
	s.Hub.Publish(domain.NewEvent(domain.EventOpenRecorded, tok.AccountID, tok.ThreadID, o))
}

func safeTarget(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func deviceFromUA(ua string) string {
	u := strings.ToLower(ua)
	switch {
	case strings.Contains(u, "iphone"), strings.Contains(u, "android"), strings.Contains(u, "mobile"):
		return "phone"
	default:
		return "desktop"
	}
}
