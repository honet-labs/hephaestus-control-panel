package handlers

import (
	"net/http"

	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/repository"
	"go-hephaestus/internal/services"

	"github.com/gin-gonic/gin"
)

// requireHostAccess enforces per-host ownership/sharing on top of the feature permission,
// so a user with haproxy_config/wireguard manage still only touches their own hosts.
func requireHostAccess(c *gin.Context, repo *repository.RemoteHostRepository, hostID, required string) bool {
	userID, userRole := getUserContext(c)
	hasAccess, isOwner, perm, err := repo.CheckAccess(c.Request.Context(), hostID, userID, userRole)
	if err != nil || !hasAccess {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "Access denied: you cannot use this remote server"})
		return false
	}
	if required == "manage" && !isOwner && !domain.IsAdminRole(userRole) && perm != "manage" {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "Access denied: manage permission on this remote server is required"})
		return false
	}
	return true
}

type HAProxyHandler struct {
	remoteRepo *repository.RemoteHostRepository
	service    *services.HAProxyService
}

func NewHAProxyHandler(remoteRepo *repository.RemoteHostRepository, service *services.HAProxyService) *HAProxyHandler {
	return &HAProxyHandler{remoteRepo: remoteRepo, service: service}
}

func (h *HAProxyHandler) GetConfig(c *gin.Context) {
	hostID := c.Param("id")
	if !requireHostAccess(c, h.remoteRepo, hostID, "read") {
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
	if !requireHostAccess(c, h.remoteRepo, hostID, "manage") {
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
	if !requireHostAccess(c, h.remoteRepo, hostID, "manage") {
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
	if !requireHostAccess(c, h.remoteRepo, hostID, "read") {
		return
	}
	status, err := h.service.Status(c.Request.Context(), hostID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": err.Error(), "data": status})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": status})
}
