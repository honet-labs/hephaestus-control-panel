package handlers

import (
	"encoding/base64"
	"net/http"

	"go-hephaestus/internal/services"

	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/repository"

	"github.com/gin-gonic/gin"
	qrcode "github.com/skip2/go-qrcode"
)

type WireGuardHandler struct {
	hosts *repository.SSHConnectionRepository
	service    *services.WireGuardService
}

func NewWireGuardHandler(hosts *repository.SSHConnectionRepository, service *services.WireGuardService) *WireGuardHandler {
	return &WireGuardHandler{hosts: hosts, service: service}
}

func (h *WireGuardHandler) GetConfig(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	cfg, err := h.service.Get(c.Request.Context(), hostID)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": cfg})
}

func (h *WireGuardHandler) SaveServer(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	var req domain.WireGuardConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid WireGuard settings: " + err.Error()})
		return
	}
	userID, _ := getUserContext(c)
	cfg, err := h.service.SaveServer(c.Request.Context(), hostID, req, userID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "WireGuard settings saved.", "data": cfg})
}

func (h *WireGuardHandler) AddPeer(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	var req struct {
		Name         string `json:"name" binding:"required"`
		Address      string `json:"address"`
		AllowedIPs   string `json:"allowedIps"`
		PublicKey    string `json:"publicKey"`
		PrivateKey   string `json:"privateKey"`
		PresharedKey string `json:"presharedKey"`
		PSKMode      string `json:"pskMode"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Peer name is required"})
		return
	}
	userID, _ := getUserContext(c)
	peer, err := h.service.AddPeer(c.Request.Context(), hostID, services.AddPeerRequest{
		Name:         req.Name,
		Address:      req.Address,
		AllowedIPs:   req.AllowedIPs,
		PublicKey:    req.PublicKey,
		PrivateKey:   req.PrivateKey,
		PresharedKey: req.PresharedKey,
		PSKMode:      req.PSKMode,
	}, userID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "VPN peer added.", "data": peer})
}

func (h *WireGuardHandler) UpdatePeer(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	var req struct {
		Name       string `json:"name"`
		Address    string `json:"address"`
		AllowedIPs string `json:"allowedIps"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid peer payload"})
		return
	}
	userID, _ := getUserContext(c)
	peer, err := h.service.UpdatePeer(c.Request.Context(), hostID, c.Param("peerId"), services.UpdatePeerRequest{
		Name: req.Name, Address: req.Address, AllowedIPs: req.AllowedIPs,
	}, userID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Peer updated.", "data": peer})
}

func (h *WireGuardHandler) DeletePeer(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	userID, _ := getUserContext(c)
	if err := h.service.DeletePeer(c.Request.Context(), hostID, c.Param("peerId"), userID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "VPN peer removed."})
}

// ClientConfig returns the peer .conf text plus a QR code data URL. Peers added
// or imported by public key get a template instead, so no QR is rendered. The
// private key is rendered on demand and never pushed into list responses.
func (h *WireGuardHandler) ClientConfig(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	conf, publicKey, template, err := h.service.ClientConfig(c.Request.Context(), hostID, c.Param("peerId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	qr := ""
	if !template {
		png, qrErr := qrcode.Encode(conf, qrcode.Medium, 320)
		if qrErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "Failed to render QR code"})
			return
		}
		qr = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"config":    conf,
			"publicKey": publicKey,
			"template":  template,
			"qr":        qr,
		},
	})
}

func (h *WireGuardHandler) Apply(c *gin.Context) {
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
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "WireGuard interface is up.", "output": out})
}

func (h *WireGuardHandler) ListClientConfigs(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	list, err := h.service.ListClientConfigs(c.Request.Context(), hostID, c.Param("peerId"))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": list})
}

func (h *WireGuardHandler) SaveClientConfig(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "A name for the saved client config is required"})
		return
	}
	saved, err := h.service.SaveClientConfig(c.Request.Context(), hostID, c.Param("peerId"), req.Name)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Client config saved.", "data": saved})
}

// DownloadClientConfig returns the stored .conf text for a saved snapshot.
func (h *WireGuardHandler) DownloadClientConfig(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	content, err := h.service.ClientConfigContent(c.Request.Context(), hostID, c.Param("peerId"), c.Param("configId"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.Header("Content-Disposition", `attachment; filename="wireguard-client.conf"`)
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(content))
}

func (h *WireGuardHandler) DeleteClientConfig(c *gin.Context) {
	hostID := c.Param("id")
	if !requireSSHConnection(c, h.hosts) {
		return
	}
	if err := h.service.DeleteClientConfig(c.Request.Context(), hostID, c.Param("peerId"), c.Param("configId")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Saved client config deleted."})
}
