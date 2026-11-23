package httpapi

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"mail/internal/auth"
	"mail/internal/config"
	"mail/internal/domain"
	"mail/internal/realtime"
	"mail/internal/store"
)

type Watcher interface {
	Watch(ctx context.Context, accessToken, topic string) error
}

type Server struct {
	Cfg   config.Config
	Store store.Store
	Hub   *realtime.Hub
	Auth  *auth.Service
	Watch Watcher

	watchMu sync.Mutex
	watched map[string]time.Time
}

func New(cfg config.Config, st store.Store, hub *realtime.Hub, authSvc *auth.Service) *Server {
	return &Server{Cfg: cfg, Store: st, Hub: hub, Auth: authSvc}
}

func (s *Server) Engine() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), gin.Logger(), s.cors())

	r.GET("/healthz", s.healthz)
	r.GET("/o/:token", s.trackingPixel)
	r.GET("/c/:token", s.linkRedirect)
	r.POST("/c/:token", s.linkRedirect)
	r.POST("/gmail/pubsub", s.gmailPubSub)

	v1 := r.Group("/v1")
	v1.GET("/auth/google", s.startGoogle)
	v1.GET("/auth/google/callback", s.googleCallback)
	v1.POST("/auth/exchange", s.exchange)
	v1.POST("/auth/logout", s.logout)

	authed := v1.Group("/")
	authed.Use(s.requireAuth())
	{
		authed.GET("/ws", s.websocket)
		authed.GET("/me", s.me)

		authed.GET("/accounts", s.listAccounts)
		authed.PUT("/accounts/order", s.reorderAccounts)
		authed.DELETE("/accounts/:email", s.deleteAccount)

		authed.GET("/reminders", s.listReminders)
		authed.POST("/reminders", s.createReminder)
		authed.DELETE("/reminders/:id", s.deleteReminder)

		authed.GET("/snippets", s.listSnippets)
		authed.POST("/snippets", s.upsertSnippet)
		authed.PUT("/snippets/:id", s.upsertSnippet)
		authed.DELETE("/snippets/:id", s.deleteSnippet)

		authed.GET("/auto-drafts", s.listAutoDrafts)
		authed.POST("/auto-drafts/refresh", s.refreshAutoDraft)

		authed.GET("/personalization", s.getPersonalization)
		authed.PUT("/personalization", s.putPersonalization)

		authed.GET("/outbox", s.listOutbox)
		authed.POST("/outbox", s.createOutbox)
		authed.DELETE("/outbox/:id", s.deleteOutbox)

		authed.GET("/opens", s.listOpens)
		authed.POST("/opens/tokens", s.createOpenToken)

		authed.GET("/token", s.accessToken)
	}

	return r
}

func (s *Server) cors() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if s.allowOrigin(origin) {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Account-Id")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			c.Header("Vary", "Origin")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func (s *Server) allowOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	if s.Cfg.AllowAnyOrigin {
		return true
	}
	for _, o := range s.Cfg.AllowedOrigins {
		if o == origin {
			return true
		}
	}
	return origin == s.Cfg.AppOrigin
}

func (s *Server) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		sess, ok := s.sessionFromRequest(c)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		account := c.GetHeader("X-Account-Id")
		if account == "" {
			account = c.Query("account")
		}
		if account == "" {
			def, found := s.Auth.DefaultAccount(sess.UserID)
			if !found {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "no connected accounts"})
				return
			}
			account = def.Email
		} else if !s.Auth.Owns(sess.UserID, account) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "account not connected"})
			return
		}
		c.Set("user_id", sess.UserID)
		c.Set("account_id", strings.ToLower(account))
		c.Next()
	}
}

func (s *Server) sessionFromRequest(c *gin.Context) (domain.Session, bool) {
	if s.Auth == nil {
		return domain.Session{}, false
	}
	return s.Auth.Session(sessionToken(c))
}

func sessionToken(c *gin.Context) string {
	if tok := bearer(c.GetHeader("Authorization")); tok != "" {
		return tok
	}
	if ck, err := c.Cookie("mail_session"); err == nil {
		return ck
	}
	if c.FullPath() == "/v1/ws" {
		return c.Query("token")
	}
	return ""
}

func accountID(c *gin.Context) string {
	return c.GetString("account_id")
}

func bearer(h string) string {
	const p = "Bearer "
	if strings.HasPrefix(h, p) {
		return strings.TrimSpace(h[len(p):])
	}
	return ""
}

func (s *Server) healthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
