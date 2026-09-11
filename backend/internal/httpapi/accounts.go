package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"mail/internal/domain"
)

type accountView struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Picture  string `json:"picture,omitempty"`
	Position int    `json:"position"`
}

type reorderRequest struct {
	Emails []string `json:"emails" binding:"required"`
}

func (s *Server) listAccounts(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"accounts": publicAccounts(s.Auth.Accounts(c.GetString("user_id")))})
}

func (s *Server) deleteAccount(c *gin.Context) {
	if !s.Auth.Disconnect(c.GetString("user_id"), c.Param("email")) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) reorderAccounts(c *gin.Context) {
	var req reorderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := s.Auth.Reorder(c.GetString("user_id"), req.Emails); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"accounts": publicAccounts(s.Auth.Accounts(c.GetString("user_id")))})
}

func publicAccounts(in []domain.GoogleAccount) []accountView {
	out := make([]accountView, 0, len(in))
	for _, a := range in {
		out = append(out, accountView{
			Email:    a.Email,
			Name:     a.Name,
			Picture:  a.Picture,
			Position: a.Position,
		})
	}
	return out
}
