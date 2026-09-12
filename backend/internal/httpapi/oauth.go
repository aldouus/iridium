package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"mail/internal/auth"
)

type exchangeRequest struct {
	Code string `json:"code" binding:"required"`
}

func (s *Server) startGoogle(c *gin.Context) {
	if s.Auth == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "google oauth is not configured"})
		return
	}
	intent := c.DefaultQuery("intent", auth.IntentLogin)
	userID := ""
	if intent == auth.IntentAdd {
		sess, ok := s.sessionFromRequest(c)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "sign in before adding an account"})
			return
		}
		userID = sess.UserID
	}
	url, err := s.Auth.StartAt(intent, userID, c.Query("next"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.Redirect(http.StatusFound, url)
}

func (s *Server) googleCallback(c *gin.Context) {
	if s.Auth == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "google oauth is not configured"})
		return
	}
	if err := c.Query("error"); err != "" {
		c.Redirect(http.StatusFound, s.Auth.ErrorRedirect(err, s.Auth.ConsumeReturnTo(c.Query("state"))))
		return
	}
	sess, _, returnTo, err := s.Auth.FinishAt(c.Request.Context(), c.Query("state"), c.Query("code"))
	if err != nil {
		c.Redirect(http.StatusFound, s.Auth.ErrorRedirect("oauth_failed", returnTo))
		return
	}
	s.writeSessionCookie(c, sess.Token, 30*24*60*60)
	c.Redirect(http.StatusFound, s.Auth.RedirectURL(s.Auth.IssueExchange(sess.Token), returnTo))
}

func (s *Server) exchange(c *gin.Context) {
	var req exchangeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	sess, ok := s.Auth.RedeemExchange(strings.TrimSpace(req.Code))
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired code"})
		return
	}
	s.writeSessionCookie(c, sess.Token, 30*24*60*60)
	c.JSON(http.StatusOK, gin.H{"token": sess.Token})
}

func (s *Server) logout(c *gin.Context) {
	if tok := sessionToken(c); tok != "" {
		s.Auth.Logout(tok)
	}
	s.writeSessionCookie(c, "", -1)
	c.Status(http.StatusNoContent)
}

func (s *Server) me(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"user_id":  c.GetString("user_id"),
		"account":  accountID(c),
		"accounts": publicAccounts(s.Auth.Accounts(c.GetString("user_id"))),
	})
}

func (s *Server) writeSessionCookie(c *gin.Context, token string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     "mail_session",
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.Cfg.CookieSecure(),
		SameSite: http.SameSiteLaxMode,
	})
}
