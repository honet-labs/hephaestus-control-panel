package handlers

import (
	"net/http"
	"strings"

	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/repository"
	"go-hephaestus/internal/services"

	"github.com/gin-gonic/gin"
)

// SSHConnectionHandler manages the SSH hosts used by WireGuard and HAProxy.
// These are registered from the Connections page, not the Remote Server list.
type SSHConnectionHandler struct {
	repo       *repository.SSHConnectionRepository
	sshService *services.SSHService
}

func NewSSHConnectionHandler(repo *repository.SSHConnectionRepository, sshService *services.SSHService) *SSHConnectionHandler {
	return &SSHConnectionHandler{repo: repo, sshService: sshService}
}

func (h *SSHConnectionHandler) List(c *gin.Context) {
	list, err := h.repo.List(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": list})
}

func (h *SSHConnectionHandler) Save(c *gin.Context) {
	var req domain.RemoteHostConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid SSH connection payload"})
		return
	}
	userID, _ := getUserContext(c)
	saved, err := h.repo.Save(c.Request.Context(), req, userID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	saved.Password, saved.SSHKey = nil, nil
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "SSH connection saved.", "data": saved})
}

func (h *SSHConnectionHandler) Delete(c *gin.Context) {
	if err := h.repo.Delete(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "SSH connection deleted."})
}

// Test dials the host with the supplied credentials. When editing and the
// secret fields are left blank, the stored credentials are reused.
func (h *SSHConnectionHandler) Test(c *gin.Context) {
	var req domain.RemoteHostConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid SSH connection payload"})
		return
	}
	cleanHost, extractedPort := services.CleanHostString(req.Host)
	req.Host = strings.TrimSpace(cleanHost)
	req.Username = strings.TrimSpace(req.Username)
	if extractedPort > 0 && (req.Port <= 0 || req.Port == 22) {
		req.Port = extractedPort
	}
	if req.Port <= 0 {
		req.Port = 22
	}
	if req.Host == "" || req.Username == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Host and username are required"})
		return
	}

	if req.ID != "" {
		existing, err := h.repo.GetRawByID(c.Request.Context(), req.ID)
		if err == nil && existing != nil {
			needsPassword := req.Password == nil || *req.Password == "" || *req.Password == "********"
			needsKey := req.SSHKey == nil || *req.SSHKey == "" || *req.SSHKey == "********"
			if existing.Host != req.Host || existing.Username != req.Username {
				c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Supply fresh credentials when testing a different host"})
				return
			}
			if needsPassword {
				req.Password = existing.Password
			}
			if needsKey {
				req.SSHKey = existing.SSHKey
			}
		}
	}

	ok, message := h.sshService.TestConnection(&req)
	c.JSON(http.StatusOK, gin.H{"success": ok, "message": message})
}
