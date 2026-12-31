package handlers

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go-hephaestus/internal/config"
	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/logger"
	"go-hephaestus/internal/repository"
	"go-hephaestus/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  64 * 1024,
	WriteBufferSize: 64 * 1024,
	CheckOrigin: func(r *http.Request) bool {
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin == "" {
			return true // Non-browser clients or direct same-origin
		}
		u, err := url.Parse(origin)
		if err != nil {
			return false
		}
		// Allow if Origin host matches request Host (same origin)
		if strings.EqualFold(u.Host, r.Host) {
			return true
		}
		// Proxies may forward Host without the port the browser used. Comparing
		// hostnames keeps the browser on https://host:8443 working; a page on a
		// foreign host is still rejected.
		if strings.EqualFold(u.Hostname(), hostWithoutPort(r.Host)) {
			return true
		}
		// Check explicitly configured allowed origins
		cfg := config.GetConfig()
		if cfg != nil {
			for _, allowed := range cfg.AllowedOrigins {
				trimmed := strings.TrimSpace(allowed)
				if trimmed == "" {
					continue
				}
				if strings.EqualFold(origin, trimmed) {
					return true
				}
			}
			if cfg.Env != "production" {
				if origin == "http://localhost:5173" || origin == "http://127.0.0.1:5173" ||
					origin == "http://localhost:3000" || origin == "http://127.0.0.1:3000" {
					return true
				}
			}
		}
		// A rejected upgrade only reaches the browser as code 1006, so record
		// what was compared; "every terminal drops instantly" starts here.
		logger.Warn("WS", fmt.Sprintf("WebSocket upgrade rejected: origin %q does not match host %q", origin, r.Host), nil)
		return false
	},
}

// hostWithoutPort strips a trailing :port so a proxied Host header can be
// compared with a browser Origin.
func hostWithoutPort(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return strings.Trim(host, "[]")
}

type RemoteHostHandler struct {
	remoteRepo      *repository.RemoteHostRepository
	sshService      *services.SSHService
	wsService       *services.WsTerminalService
	authService     *services.AuthService
	vpsService      *services.VpsService
	firewallService *services.FirewallService
}

func NewRemoteHostHandler(
	remoteRepo *repository.RemoteHostRepository,
	sshService *services.SSHService,
	wsService *services.WsTerminalService,
	authService *services.AuthService,
	vpsService *services.VpsService,
	firewallService *services.FirewallService,
) *RemoteHostHandler {
	return &RemoteHostHandler{
		remoteRepo:      remoteRepo,
		sshService:      sshService,
		wsService:       wsService,
		authService:     authService,
		vpsService:      vpsService,
		firewallService: firewallService,
	}
}

func getUserContext(c *gin.Context) (int, string) {
	var userID int
	var userRole string
	if val, exists := c.Get("userId"); exists {
		switch v := val.(type) {
		case int:
			userID = v
		case int64:
			userID = int(v)
		case float64:
			userID = int(v)
		}
	}
	if userID == 0 {
		userID = c.GetInt("userId")
	}
	if userID == 0 {
		userID = c.GetInt("user_id")
	}

	if val, exists := c.Get("userRole"); exists {
		if r, ok := val.(string); ok {
			userRole = r
		}
	}
	if userRole == "" {
		userRole = c.GetString("userRole")
	}
	if userRole == "" {
		userRole = c.GetString("user_role")
	}
	return userID, userRole
}

func (h *RemoteHostHandler) ensureAccess(c *gin.Context, hostID string, requiredPermission string) bool {
	userID, userRole := getUserContext(c)
	hasAccess, isOwner, perm, err := h.remoteRepo.CheckAccess(c.Request.Context(), hostID, userID, userRole)
	if err != nil || !hasAccess {
		c.JSON(http.StatusForbidden, gin.H{
			"success": false,
			"error":   "Access denied: you do not have permission to access this remote server",
		})
		return false
	}

	if requiredPermission == "manage" && !isOwner && !domain.IsAdminRole(userRole) && perm != "manage" {
		c.JSON(http.StatusForbidden, gin.H{
			"success": false,
			"error":   "Access denied: full management permission is required for this action",
		})
		return false
	}
	return true
}

func (h *RemoteHostHandler) List(c *gin.Context) {
	userID, userRole := getUserContext(c)
	list, err := h.remoteRepo.List(c.Request.Context(), userID, userRole)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": list})
}

func (h *RemoteHostHandler) GetByID(c *gin.Context) {
	id := c.Param("id")
	userID, userRole := getUserContext(c)
	cfg, err := h.remoteRepo.GetByID(c.Request.Context(), id, userID, userRole)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Host not found or access denied"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": cfg})
}

func (h *RemoteHostHandler) Save(c *gin.Context) {
	var req domain.RemoteHostConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid input"})
		return
	}

	userID, userRole := getUserContext(c)

	cleanHost, extractedPort := services.CleanHostString(req.Host)
	req.Host = cleanHost
	if extractedPort > 0 && req.Port <= 0 {
		req.Port = extractedPort
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Name = strings.TrimSpace(req.Name)
	req.GroupName = strings.TrimSpace(req.GroupName)

	if req.ID == "" {
		req.ID = fmt.Sprintf("rhc-%s", uuid.New().String()[:8])
	}
	if req.Port <= 0 {
		req.Port = 22
	}
	if req.GroupName == "" {
		req.GroupName = "Default"
	}
	if req.AuthType == "" {
		if req.SSHKey != nil && strings.TrimSpace(*req.SSHKey) != "" {
			req.AuthType = "key"
		} else {
			req.AuthType = "password"
		}
	}

	// Validate SSH private key syntax if key auth is selected and key is provided
	if req.AuthType == "key" && req.SSHKey != nil && strings.TrimSpace(*req.SSHKey) != "" && *req.SSHKey != "********" {
		keyBytes := []byte(strings.TrimSpace(*req.SSHKey))
		var parseErr error
		_, parseErr = ssh.ParsePrivateKey(keyBytes)
		if parseErr != nil && req.Password != nil && *req.Password != "" && *req.Password != "********" {
			_, parseErr = ssh.ParsePrivateKeyWithPassphrase(keyBytes, []byte(*req.Password))
		}
		if parseErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": fmt.Sprintf("Invalid SSH private key: %v", parseErr)})
			return
		}
	}

	if err := h.remoteRepo.Save(c.Request.Context(), req, userID, userRole); err != nil {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Host saved successfully.", "data": req})
}

func (h *RemoteHostHandler) BatchUpdateGroup(c *gin.Context) {
	var req struct {
		HostIDs   []string `json:"hostIds" binding:"required"`
		GroupName string   `json:"groupName" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid input: " + err.Error()})
		return
	}

	userID, userRole := getUserContext(c)
	if err := h.remoteRepo.BatchUpdateGroup(c.Request.Context(), req.HostIDs, req.GroupName, userID, userRole); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": fmt.Sprintf("Updated %d server(s) to group '%s'.", len(req.HostIDs), req.GroupName),
	})
}

func (h *RemoteHostHandler) Delete(c *gin.Context) {
	id := c.Param("id")
	userID, userRole := getUserContext(c)
	if err := h.remoteRepo.Delete(c.Request.Context(), id, userID, userRole); err != nil {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Host deleted successfully."})
}

func (h *RemoteHostHandler) TestConnection(c *gin.Context) {
	var req domain.RemoteHostConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid input"})
		return
	}
	cleanHost, extractedPort := services.CleanHostString(req.Host)
	req.Host = cleanHost
	if extractedPort > 0 && (req.Port <= 0 || req.Port == 22) {
		req.Port = extractedPort
	}
	req.Username = strings.TrimSpace(req.Username)
	req.Name = strings.TrimSpace(req.Name)
	req.GroupName = strings.TrimSpace(req.GroupName)

	if req.Port <= 0 {
		req.Port = 22
	}

	// RDP, VNC and Telnet have no SSH handshake, so testing them means checking
	// that the TCP port answers. Port checks stay for hosts saved before the
	// protocol field existed.
	tcpOnly := req.Protocol == "rdp" || req.Protocol == "vnc" || req.Protocol == "telnet" ||
		req.Port == 3389 || req.Port == 5900 || req.Port == 23

	if tcpOnly {
		targetAddr := net.JoinHostPort(req.Host, strconv.Itoa(req.Port))
		conn, err := net.DialTimeout("tcp", targetAddr, 7*time.Second)
		if err != nil {
			hint := ""
			if strings.HasPrefix(req.Host, "172.17.") {
				hint = " (Catatan: 172.17.x.x dapat bentrok dengan default Docker bridge docker0 jika rute host belum di-remap)"
			}
			c.JSON(http.StatusOK, gin.H{
				"success": false,
				"message": fmt.Sprintf("TCP dial to %s failed from Hephaestus server: %v%s", targetAddr, err, hint),
			})
			return
		}
		_ = conn.Close()
		protoName := "Remote Desktop (RDP)"
		switch {
		case req.Protocol == "vnc" || req.Port == 5900:
			protoName = "VNC"
		case req.Protocol == "telnet" || req.Port == 23:
			protoName = "Telnet"
		}
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"message": fmt.Sprintf("Successfully reached %s port %s from Hephaestus server.", protoName, targetAddr),
		})
		return
	}

	// If testing an existing host and credentials were left blank/masked, fetch saved credentials
	if req.ID != "" {
		if !h.ensureAccess(c, req.ID, "manage") {
			return
		}
		needKey := req.AuthType == "key" && (req.SSHKey == nil || *req.SSHKey == "" || *req.SSHKey == "********")
		needPass := (req.AuthType == "password" || req.AuthType == "") && (req.Password == nil || *req.Password == "" || *req.Password == "********")
		if needKey || needPass {
			if existing, err := h.remoteRepo.GetRawByID(c.Request.Context(), req.ID); err == nil && existing != nil {
				if req.Host != existing.Host || req.Username != existing.Username || (req.Port > 0 && req.Port != existing.Port) {
					c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Supply fresh credentials when testing a different SSH destination"})
					return
				}
				if needKey && existing.SSHKey != nil {
					req.SSHKey = existing.SSHKey
				}
				if (req.Password == nil || *req.Password == "" || *req.Password == "********") && existing.Password != nil {
					req.Password = existing.Password
				}
				if req.AuthType == "" {
					req.AuthType = existing.AuthType
				}
			}
		}
	}

	success, msg := h.sshService.TestConnection(&req)
	c.JSON(http.StatusOK, gin.H{"success": success, "message": msg})
}

// WebSocket Terminal Stream Endpoint: /ws/remote-host
func (h *RemoteHostHandler) HandleWebSocketTerminal(c *gin.Context) {
	cols, _ := strconv.Atoi(c.DefaultQuery("cols", "80"))
	rows, _ := strconv.Atoi(c.DefaultQuery("rows", "24"))
	queryHostID := c.Query("hostId")
	querySessionID := c.Query("sessionId")
	afterSequence, _ := strconv.ParseUint(c.Query("afterSequence"), 10, 64)
	forceNew := c.Query("forceNew") == "true" || c.Query("reconnect") == "force"
	queryToken := ""
	if cookie, err := c.Cookie("hephaestus_session"); err == nil && cookie != "" {
		queryToken = cookie
	}

	ws, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.Error("WS", "WebSocket upgrade failed", err)
		return
	}
	defer ws.Close()
	ws.SetReadLimit(1 << 20)

	var userID int
	var userRole string
	var hostID string = queryHostID
	var isAuthenticated bool
	var terminalUser *domain.User

	// 1. Try authentication via query token
	if queryToken != "" {
		user, err := h.authService.ValidateSession(c.Request.Context(), queryToken)
		if err == nil && user != nil {
			userID = user.ID
			userRole = user.Role
			isAuthenticated = true
			terminalUser = user
		} else {
			_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: "Invalid or expired session token."})
			_ = ws.Close()
			return
		}
	}

	// 2. If not authenticated or hostID missing, wait for initial handshake message
	if !isAuthenticated || hostID == "" {
		_ = ws.SetReadDeadline(time.Now().Add(10 * time.Second))
		var authMsg domain.WsTerminalMessage
		if err := ws.ReadJSON(&authMsg); err != nil {
			_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: "Authentication required or timed out."})
			_ = ws.Close()
			return
		}
		_ = ws.SetReadDeadline(time.Time{}) // Clear deadline

		if authMsg.Token != "" {
			user, err := h.authService.ValidateSession(c.Request.Context(), authMsg.Token)
			if err != nil || user == nil {
				_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: "Invalid or expired session token."})
				_ = ws.Close()
				return
			}
			userID = user.ID
			userRole = user.Role
			isAuthenticated = true
			terminalUser = user
		}

		if authMsg.HostConfigID != "" {
			hostID = authMsg.HostConfigID
		} else if authMsg.HostID != "" {
			hostID = authMsg.HostID
		}
		if authMsg.SessionID != "" {
			querySessionID = authMsg.SessionID
		}
		afterSequence = authMsg.Sequence
		if authMsg.ForceNew {
			forceNew = true
		}
		if authMsg.Cols > 0 {
			cols = authMsg.Cols
		}
		if authMsg.Rows > 0 {
			rows = authMsg.Rows
		}
	}

	// Enforce strict authentication requirement
	if !isAuthenticated {
		_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: "Access denied. Valid authentication token required."})
		_ = ws.Close()
		return
	}

	if hostID == "" {
		_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: "Remote host config ID is required."})
		_ = ws.Close()
		return
	}

	// Multi-tenant Access Check for Terminal Session
	hasAccess, isOwner, permission, err := h.remoteRepo.CheckAccess(c.Request.Context(), hostID, userID, userRole)
	if err != nil || !hasAccess || !terminalUser.Can("remote_servers", "manage") || (!isOwner && permission != "manage" && !terminalUser.IsAdmin()) {
		_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: "Access denied. You do not have permission to access this remote server."})
		_ = ws.Close()
		return
	}

	cfg, err := h.remoteRepo.GetRawByID(c.Request.Context(), hostID)
	if err != nil || cfg == nil {
		_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: fmt.Sprintf("Remote host '%s' not found.", hostID)})
		_ = ws.Close()
		return
	}

	h.wsService.HandleWebSocketSession(ws, cfg, cols, rows, userID, querySessionID, forceNew, afterSequence)
}

// DownloadRdpFile generates and serves a native Microsoft Remote Desktop (.rdp) connection file
func (h *RemoteHostHandler) DownloadRdpFile(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "read") {
		return
	}

	cfg, err := h.remoteRepo.GetRawByID(c.Request.Context(), hostID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Remote host not found"})
		return
	}

	port := 3389
	if cfg.Port > 0 && cfg.Port != 22 {
		port = cfg.Port
	}

	username := cfg.Username
	lines := []string{
		fmt.Sprintf("full address:s:%s:%d", cfg.Host, port),
	}
	if username != "" {
		lines = append(lines, fmt.Sprintf("username:s:%s", username))
	}
	lines = append(lines,
		"screen mode id:i:2",
		"use multimon:i:0",
		"desktopwidth:i:1920",
		"desktopheight:i:1080",
		"session bpp:i:32",
		"winposstr:s:0,1,0,0,800,600",
		"compression:i:1",
		"keyboardhook:i:2",
		"audiocapturemode:i:0",
		"videoplaybackmode:i:1",
		"connection type:i:7",
		"networkautodetect:i:1",
		"bandwidthautodetect:i:1",
		"displayconnectionbar:i:1",
		"enableworkspacereconnect:i:0",
		"disable wallpaper:i:0",
		"allow font smoothing:i:1",
		"allow desktop composition:i:1",
		"disable full window drag:i:0",
		"disable menu anims:i:0",
		"disable themes:i:0",
		"disable cursor setting:i:0",
		"bitmapcachepersistenable:i:1",
		"audiomode:i:0",
		"redirectprinters:i:0",
		"redirectcomports:i:0",
		"redirectsmartcards:i:0",
		"redirectclipboard:i:1",
		"redirectposdevices:i:0",
		"autoreconnection enabled:i:1",
		"authentication level:i:2",
		"prompt for credentials:i:0",
		"negotiate security layer:i:1",
		"remoteapplicationmode:i:0",
		"alternate shell:s:",
		"shell working directory:s:",
		"gatewayhostname:s:",
		"gatewayusagemethod:i:4",
		"gatewaycredentialssource:i:4",
		"gatewayprofileusagemethod:i:0",
		"promptcredentialonce:i:0",
		"gatewaybrokeringtype:i:0",
		"use redirection server name:i:0",
		"rdgiskdcproxy:i:0",
		"kdcproxyname:s:",
	)

	content := strings.Join(lines, "\r\n") + "\r\n"
	safeName := strings.ReplaceAll(cfg.Name, " ", "_")
	if safeName == "" {
		safeName = cfg.Host
	}
	filename := fmt.Sprintf("%s.rdp", safeName)

	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Data(http.StatusOK, "application/x-rdp; charset=utf-8", []byte(content))
}

// SFTP Endpoints
func (h *RemoteHostHandler) SftpList(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "read") {
		return
	}

	remotePath := c.Query("path")
	files, resolvedPath, err := h.sshService.SftpListDir(c.Request.Context(), hostID, remotePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error(), "currentPath": resolvedPath})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": files, "currentPath": resolvedPath})
}

func (h *RemoteHostHandler) SftpUpload(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "manage") {
		return
	}

	targetDir := c.DefaultPostForm("path", "/")
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "file is required"})
		return
	}
	defer file.Close()

	safeFilename := filepath.Base(filepath.Clean(header.Filename))
	if safeFilename == "." || safeFilename == "/" || safeFilename == "\\" || safeFilename == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "invalid filename"})
		return
	}

	remotePath := filepath.ToSlash(filepath.Join(targetDir, safeFilename))
	if err := h.sshService.SftpUpload(c.Request.Context(), hostID, remotePath, file); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "File uploaded successfully."})
}

func (h *RemoteHostHandler) SftpDownload(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "read") {
		return
	}

	remotePath := c.Query("path")
	if remotePath == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "path is required"})
		return
	}

	rc, size, err := h.sshService.SftpDownload(c.Request.Context(), hostID, remotePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	defer rc.Close()

	filename := filepath.Base(remotePath)
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))
	c.Header("Content-Type", "application/octet-stream")
	if size > 0 {
		c.Header("Content-Length", strconv.FormatInt(size, 10))
	}

	_, _ = io.Copy(c.Writer, rc)
}

type SftpRemoteTransferReq struct {
	SrcHostID string `json:"srcHostId" binding:"required"`
	SrcPath   string `json:"srcPath" binding:"required"`
	DstHostID string `json:"dstHostId" binding:"required"`
	DstPath   string `json:"dstPath" binding:"required"`
}

func (h *RemoteHostHandler) SftpTransferRemote(c *gin.Context) {
	var req SftpRemoteTransferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
		return
	}

	if !h.ensureAccess(c, req.SrcHostID, "read") {
		return
	}
	if !h.ensureAccess(c, req.DstHostID, "manage") {
		return
	}

	if err := h.sshService.SftpTransferRemoteToRemote(c.Request.Context(), req.SrcHostID, req.SrcPath, req.DstHostID, req.DstPath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Server-to-Server file transfer completed successfully."})
}

func (h *RemoteHostHandler) SftpDelete(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "manage") {
		return
	}

	remotePath := c.Query("path")
	if remotePath == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "path is required"})
		return
	}

	if err := h.sshService.SftpDelete(c.Request.Context(), hostID, remotePath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Item deleted successfully."})
}

func (h *RemoteHostHandler) SftpMkdir(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "manage") {
		return
	}

	var req struct {
		Path string `json:"path" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "path is required"})
		return
	}

	if err := h.sshService.SftpMkdir(c.Request.Context(), hostID, req.Path); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Directory created successfully."})
}

// Telemetry & Systems Endpoints
func (h *RemoteHostHandler) GetMetrics(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "read") {
		return
	}

	metrics, err := h.vpsService.GetMetrics(c.Request.Context(), hostID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": metrics})
}

func (h *RemoteHostHandler) GetProcesses(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "read") {
		return
	}

	procs, err := h.vpsService.GetProcesses(c.Request.Context(), hostID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": procs})
}

func (h *RemoteHostHandler) KillProcess(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "manage") {
		return
	}

	pidStr := c.Param("pid")
	pid, err := strconv.Atoi(pidStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid PID"})
		return
	}

	if err := h.vpsService.KillProcess(c.Request.Context(), hostID, pid); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Process terminated successfully."})
}

func (h *RemoteHostHandler) GetServices(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "read") {
		return
	}

	svcs, err := h.vpsService.GetServices(c.Request.Context(), hostID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": svcs})
}

func (h *RemoteHostHandler) ControlService(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "manage") {
		return
	}

	var req struct {
		ServiceName string `json:"serviceName" binding:"required"`
		Action      string `json:"action" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "serviceName and action required"})
		return
	}

	out, err := h.vpsService.ControlService(c.Request.Context(), hostID, req.ServiceName, req.Action)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error(), "output": out})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "output": out})
}

func (h *RemoteHostHandler) GetNetworkInfo(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "read") {
		return
	}

	netInfo, err := h.vpsService.GetNetworkInfo(c.Request.Context(), hostID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": netInfo})
}

func (h *RemoteHostHandler) GetFirewallStatus(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "read") {
		return
	}

	res, err := h.firewallService.GetFirewallStatus(c.Request.Context(), hostID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": res})
}

func (h *RemoteHostHandler) AddFirewallRule(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "manage") {
		return
	}

	var rule domain.RemoteHostFirewallRule
	if err := c.ShouldBindJSON(&rule); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid firewall rule payload"})
		return
	}

	created, err := h.firewallService.AddFirewallRule(c.Request.Context(), hostID, rule)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Firewall rule created and applied successfully.", "data": created})
}

func (h *RemoteHostHandler) DeleteFirewallRule(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "manage") {
		return
	}

	ruleID := c.Param("ruleId")
	if ruleID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "ruleId is required"})
		return
	}

	if err := h.firewallService.DeleteFirewallRule(c.Request.Context(), hostID, ruleID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Firewall rule deleted successfully."})
}

func (h *RemoteHostHandler) ToggleFirewall(c *gin.Context) {
	hostID := c.Param("id")
	if !h.ensureAccess(c, hostID, "manage") {
		return
	}

	var req struct {
		Enable bool `json:"enable"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid toggle payload"})
		return
	}

	out, err := h.firewallService.ToggleFirewall(c.Request.Context(), hostID, req.Enable)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error(), "output": out})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Firewall status toggled successfully.", "output": out})
}

// ==================== SHARE ACCESS HANDLERS ====================

func (h *RemoteHostHandler) ListShares(c *gin.Context) {
	hostID := c.Param("id")
	userID, userRole := getUserContext(c)

	hasAccess, isOwner, _, err := h.remoteRepo.CheckAccess(c.Request.Context(), hostID, userID, userRole)
	if err != nil || !hasAccess || (!isOwner && !domain.IsAdminRole(userRole)) {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "Access denied: only host owner or administrator can view shared access"})
		return
	}

	shares, err := h.remoteRepo.ListShares(c.Request.Context(), hostID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": shares})
}

func (h *RemoteHostHandler) AddShare(c *gin.Context) {
	hostID := c.Param("id")
	userID, userRole := getUserContext(c)

	hasAccess, isOwner, _, err := h.remoteRepo.CheckAccess(c.Request.Context(), hostID, userID, userRole)
	if err != nil || !hasAccess || (!isOwner && !domain.IsAdminRole(userRole)) {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "Access denied: only host owner or administrator can share access"})
		return
	}

	var req struct {
		UserID     int    `json:"userId" binding:"required"`
		Permission string `json:"permission"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid input"})
		return
	}

	if req.UserID == userID {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "You cannot share a server with yourself"})
		return
	}

	if err := h.remoteRepo.AddShare(c.Request.Context(), hostID, req.UserID, req.Permission, userID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Access granted successfully."})
}

func (h *RemoteHostHandler) DeleteShare(c *gin.Context) {
	hostID := c.Param("id")
	targetUserIDStr := c.Param("userId")
	targetUserID, err := strconv.Atoi(targetUserIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid user ID"})
		return
	}

	userID, userRole := getUserContext(c)
	hasAccess, isOwner, _, err := h.remoteRepo.CheckAccess(c.Request.Context(), hostID, userID, userRole)
	if err != nil || !hasAccess || (!isOwner && !domain.IsAdminRole(userRole)) {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "Access denied: only host owner or administrator can revoke access"})
		return
	}

	if err := h.remoteRepo.DeleteShare(c.Request.Context(), hostID, targetUserID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Access revoked successfully."})
}

func (h *RemoteHostHandler) ListAvailableUsers(c *gin.Context) {
	users, err := h.remoteRepo.ListAvailableUsers(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": users})
}
