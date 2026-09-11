package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"mail/internal/domain"
)

type snippetRequest struct {
	Name     string `json:"name" binding:"required"`
	BodyHTML string `json:"body_html" binding:"required"`
	Subject  string `json:"subject"`
	Shared   bool   `json:"shared"`
}

func (s *Server) listSnippets(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"snippets": s.Store.ListSnippets(accountID(c))})
}

func (s *Server) upsertSnippet(c *gin.Context) {
	var req snippetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	sn := domain.Snippet{
		ID:        c.Param("id"),
		AccountID: accountID(c),
		Name:      req.Name,
		BodyHTML:  req.BodyHTML,
		Subject:   req.Subject,
		Shared:    req.Shared,
	}
	got := s.Store.PutSnippet(sn)
	status := http.StatusCreated
	if c.Param("id") != "" {
		status = http.StatusOK
	}
	c.JSON(status, got)
}

func (s *Server) deleteSnippet(c *gin.Context) {
	if !s.Store.DeleteSnippet(accountID(c), c.Param("id")) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	c.Status(http.StatusNoContent)
}
