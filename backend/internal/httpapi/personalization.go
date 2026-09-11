package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"mail/internal/domain"
)

type personalizationRequest struct {
	Voice      string `json:"voice"`
	Facts      string `json:"facts"`
	Language   string `json:"language"`
	Scheduling string `json:"scheduling"`
}

func (s *Server) getPersonalization(c *gin.Context) {
	p, ok := s.Store.GetPersonalization(accountID(c))
	if !ok {
		p = domain.Personalization{AccountID: accountID(c)}
	}
	c.JSON(http.StatusOK, p)
}

func (s *Server) putPersonalization(c *gin.Context) {
	var req personalizationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	p := s.Store.PutPersonalization(domain.Personalization{
		AccountID:  accountID(c),
		Voice:      req.Voice,
		Facts:      req.Facts,
		Language:   req.Language,
		Scheduling: req.Scheduling,
	})
	c.JSON(http.StatusOK, p)
}
