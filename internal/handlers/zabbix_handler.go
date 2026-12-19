package handlers

import (
	"fmt"
	"net/http"
	"strings"

	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/repository"
	"go-hephaestus/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ZabbixHandler manages Zabbix API connections and exposes read-only metadata for dashboard panels
type ZabbixHandler struct {
	zabbixRepo *repository.ZabbixRepository
	zabbixSvc  *services.ZabbixService
}

func NewZabbixHandler(zabbixRepo *repository.ZabbixRepository, zabbixSvc *services.ZabbixService) *ZabbixHandler {
	return &ZabbixHandler{zabbixRepo: zabbixRepo, zabbixSvc: zabbixSvc}
}

func normalizeZabbixHost(host string) string {
	host = strings.TrimRight(strings.TrimSpace(host), "/")
	// Users often paste the full JSON-RPC endpoint; rpc() appends it itself.
	host = strings.TrimSuffix(host, "/api_jsonrpc.php")
	host = strings.TrimRight(host, "/")
	if host != "" && !strings.HasPrefix(host, "http://") && !strings.HasPrefix(host, "https://") {
		host = "http://" + host
	}
	return host
}

func isMaskedSecret(v string) bool {
	switch v {
	case "", "********", "••••••••":
		return true
	}
	return false
}

func (h *ZabbixHandler) List(c *gin.Context) {
	userID, userRole := getUserContext(c)
	list, err := h.zabbixRepo.List(c.Request.Context(), userID, userRole)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	for i := range list {
		if list[i].APIToken != "" {
			list[i].APIToken = "********"
		}
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": list})
}

func (h *ZabbixHandler) Save(c *gin.Context) {
	userID, userRole := getUserContext(c)
	var cfg domain.ZabbixConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid input"})
		return
	}

	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.Host = normalizeZabbixHost(cfg.Host)
	cfg.APIToken = strings.TrimSpace(cfg.APIToken)

	if cfg.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Connection Name is required"})
		return
	}
	if cfg.Host == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Zabbix URL is required"})
		return
	}
	if cfg.ID == "" {
		cfg.ID = fmt.Sprintf("zbx-%s", uuid.New().String()[:8])
	}
	if err := h.zabbixRepo.Save(c.Request.Context(), cfg, userID, userRole); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	cfg.APIToken = ""
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Zabbix configuration saved.", "data": cfg})
}

func (h *ZabbixHandler) SetActive(c *gin.Context) {
	if err := h.zabbixRepo.SetActive(c.Request.Context(), c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Active Zabbix server set."})
}

func (h *ZabbixHandler) Delete(c *gin.Context) {
	userID, userRole := getUserContext(c)
	if err := h.zabbixRepo.Delete(c.Request.Context(), c.Param("id"), userID, userRole); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Zabbix configuration deleted."})
}

// Test verifies the URL and API token without ever sending a stored token to a caller-supplied host
func (h *ZabbixHandler) Test(c *gin.Context) {
	var req domain.ZabbixConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid request payload"})
		return
	}

	host := normalizeZabbixHost(req.Host)
	token := strings.TrimSpace(req.APIToken)

	if req.ID != "" && (host == "" || isMaskedSecret(token)) {
		stored, err := h.zabbixRepo.GetByID(c.Request.Context(), req.ID)
		if err != nil || stored == nil {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "Zabbix configuration unavailable"})
			return
		}
		if host == "" {
			host = stored.Host
		}
		if isMaskedSecret(token) {
			if host != stored.Host {
				c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Supply a fresh API token when testing a different Zabbix destination"})
				return
			}
			token = stored.APIToken
		}
	}

	if host == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Zabbix URL is required"})
		return
	}
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Zabbix API token is required"})
		return
	}

	version, err := h.zabbixSvc.TestConnection(c.Request.Context(), host, token)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": fmt.Sprintf("Connected to Zabbix %s", version), "version": version})
}

// ListHosts returns Zabbix hosts for the panel builder
func (h *ZabbixHandler) ListHosts(c *gin.Context) {
	cfg, err := h.zabbixRepo.GetForQuery(c.Request.Context(), c.Query("id"))
	if err != nil || cfg == nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "error": "No Zabbix connection configured. Add one in Connections.", "data": []interface{}{}})
		return
	}
	hosts, err := h.zabbixSvc.GetHosts(c.Request.Context(), cfg)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "error": err.Error(), "data": []interface{}{}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": hosts})
}

// ListItems returns numeric Zabbix items for a host
func (h *ZabbixHandler) ListItems(c *gin.Context) {
	hostID := strings.TrimSpace(c.Query("hostId"))
	if hostID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "hostId is required"})
		return
	}
	cfg, err := h.zabbixRepo.GetForQuery(c.Request.Context(), c.Query("id"))
	if err != nil || cfg == nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "error": "No Zabbix connection configured. Add one in Connections.", "data": []interface{}{}})
		return
	}
	items, err := h.zabbixSvc.GetItems(c.Request.Context(), cfg, hostID)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "error": err.Error(), "data": []interface{}{}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": items})
}
