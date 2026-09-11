package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"mail/internal/domain"
)

type pubsubPush struct {
	Message struct {
		Data        string `json:"data"`
		MessageID   string `json:"messageId"`
		PublishTime string `json:"publishTime"`
	} `json:"message"`
	Subscription string `json:"subscription"`
}

type gmailNotify struct {
	EmailAddress string `json:"emailAddress"`
	HistoryID    uint64 `json:"historyId"`
}

func (s *Server) gmailPubSub(c *gin.Context) {
	if !s.Cfg.PubSubOpen && (s.Cfg.PubSubToken == "" || c.Query("token") != s.Cfg.PubSubToken) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "read body"})
		return
	}

	account, historyID := parseNotify(body)
	if account == "" {
		c.Status(http.StatusNoContent)
		return
	}

	s.Hub.Publish(domain.NewEvent(domain.EventMailHistory, account, "", gin.H{
		"history_id": historyID,
	}))
	c.Status(http.StatusNoContent)
}

func parseNotify(body []byte) (account string, historyID uint64) {
	var push pubsubPush
	if err := json.Unmarshal(body, &push); err == nil && push.Message.Data != "" {
		raw, err := base64.StdEncoding.DecodeString(push.Message.Data)
		if err != nil {
			raw, err = base64.URLEncoding.DecodeString(push.Message.Data)
		}
		if err == nil {
			var n gmailNotify
			if json.Unmarshal(raw, &n) == nil {
				return n.EmailAddress, n.HistoryID
			}
		}
	}

	var n gmailNotify
	if json.Unmarshal(body, &n) == nil {
		return n.EmailAddress, n.HistoryID
	}
	return "", 0
}
