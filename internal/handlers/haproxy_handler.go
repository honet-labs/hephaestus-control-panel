package handlers

import (
	"net/http"

	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/repository"
	"go-hephaestus/internal/services"

	"github.com/gin-gonic/gin"
)

// requireSSHConnection verifies the target is an SSH host registered under
// Connections. Feature permissions are enforced by the router.
func requireSSHConnection(c *gin.Context, repo *repository.SSHConnectionRepository) bool {
	if !repo.Exists(c.Request.Context(), c.Param("id")) {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "SSH connection not found. Register the host under Connections first."})
		return false
	}
	return true
}

type HAProxyHandler struct {
	hosts *repository.SSHConnectionRepository
	service    *services.HAProxyService
}

func NewHAProxyHandler(hosts *repository.SSHConnectionRepository, service *services.HAProxyService) *HAProxyHandler {
	return &HAProxyHandler{hosts: hosts, service: service}
}

func (h *HAProxyHandler) GetConfig(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	cfg, err := h.service.GetConfig(c.Request.Context(), hostID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": cfg})
}

func (h *HAProxyHandler) SaveConfig(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	var req domain.HAProxyConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid HAProxy configuration: " + err.Error()})
		return
	}
	userID, _ := getUserContext(c)
	cfg, err := h.service.SaveConfig(c.Request.Context(), hostID, &req, userID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Configuration saved.", "data": cfg})
}

func (h *HAProxyHandler) Apply(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	userID, _ := getUserContext(c)
	out, err := h.service.Apply(c.Request.Context(), hostID, userID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": err.Error(), "output": out})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "HAProxy configuration applied.", "output": out})
}

func (h *HAProxyHandler) Status(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	status, err := h.service.Status(c.Request.Context(), hostID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": err.Error(), "data": status})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": status})
}
