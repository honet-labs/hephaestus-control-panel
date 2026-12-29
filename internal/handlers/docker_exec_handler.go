package handlers

import (
	"fmt"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/logger"
	"go-hephaestus/internal/services"

	"github.com/gin-gonic/gin"
)

// HandleContainerExecWS runs an interactive shell inside a running container.
// Auth follows the same rules as the remote-host terminal: session cookie, or a
// first handshake message carrying a token.
func (h *DockerHandler) HandleContainerExecWS(c *gin.Context) {
	connectionID := c.Query("connectionId")
	containerID := c.Query("containerId")
	cols, _ := strconv.Atoi(c.DefaultQuery("cols", "80"))
	rows, _ := strconv.Atoi(c.DefaultQuery("rows", "24"))

	queryToken := c.Query("token")
	if cookie, err := c.Cookie("hephaestus_session"); err == nil && cookie != "" {
		queryToken = cookie
	}

	ws, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		logger.Error("WS", "Container exec upgrade failed", err)
		return
	}
	defer ws.Close()
	ws.SetReadLimit(1 << 20)

	var user *domain.User
	if queryToken != "" {
		u, err := h.authService.ValidateSession(c.Request.Context(), queryToken)
		if err == nil && u != nil {
			user = u
		} else {
			_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: "Invalid or expired session token."})
			return
		}
	}

	if user == nil {
		_ = ws.SetReadDeadline(time.Now().Add(10 * time.Second))
		var handshake domain.WsTerminalMessage
		if err := ws.ReadJSON(&handshake); err != nil {
			_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: "Authentication required or timed out."})
			return
		}
		_ = ws.SetReadDeadline(time.Time{})
		if handshake.Token == "" {
			_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: "Access denied. Valid authentication token required."})
			return
		}
		u, err := h.authService.ValidateSession(c.Request.Context(), handshake.Token)
		if err != nil || u == nil {
			_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: "Invalid or expired session token."})
			return
		}
		user = u
		if connectionID == "" {
			connectionID = handshake.HostConfigID
		}
		if containerID == "" {
			containerID = handshake.HostID
		}
		if handshake.Cols > 0 {
			cols = handshake.Cols
		}
		if handshake.Rows > 0 {
			rows = handshake.Rows
		}
	}

	if connectionID == "" || containerID == "" {
		_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: "Docker connection and container are required."})
		return
	}

	// A shell can read and rewrite everything in the container, so it needs manage rights.
	c.Set("user", user)
	if !h.canAccessContainer(c, connectionID, containerID, "manage") {
		_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: "Access denied. You do not have permission to open a console in this container."})
		return
	}

	exec, err := h.dockerService.StartContainerExec(c.Request.Context(), connectionID, containerID, cols, rows)
	if err != nil {
		_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "error", Message: fmt.Sprintf("Failed to open container shell: %v", err)})
		return
	}
	defer exec.Close()

	done := make(chan struct{})

	// Container output -> browser
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, err := exec.Read(buf)
			if n > 0 {
				if werr := ws.WriteJSON(domain.WsTerminalMessage{Type: "data", Data: string(buf[:n])}); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	// Browser input -> container
readLoop:
	for {
		var msg domain.WsTerminalMessage
		if err := ws.ReadJSON(&msg); err != nil {
			break
		}
		switch msg.Type {
		case "input":
			if _, err := exec.Write([]byte(msg.Data)); err != nil {
				break readLoop
			}
		case "resize":
			_ = exec.Resize(msg.Cols, msg.Rows)
		case "ping":
			_ = ws.WriteJSON(domain.WsTerminalMessage{Type: "pong"})
		}
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
}

// UploadToContainer extracts an uploaded tar archive into a directory inside the container.
func (h *DockerHandler) UploadToContainer(c *gin.Context) {
	connectionID := c.Query("connectionId")
	containerID := c.Param("id")
	if !h.canAccessContainer(c, connectionID, containerID, "manage") {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "Access denied for this container"})
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<30)
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "No file received"})
		return
	}
	defer file.Close()

	dest := strings.TrimSpace(c.DefaultQuery("path", "/tmp"))
	if dest == "" {
		dest = "/tmp"
	}
	// Both values end up in a tar entry / Docker archive path: keep the file inside
	// the chosen directory and the directory absolute.
	if !path.IsAbs(dest) || strings.Contains(dest, "..") {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Upload path must be an absolute path without '..'"})
		return
	}
	// The tar entry keeps the uploaded filename, so users can find it with ls.
	name := "upload.tar.gz"
	if strings.TrimSpace(header.Filename) != "" {
		name = filepath.Base(filepath.Clean(header.Filename))
	}
	if name == "" || name == "." || name == ".." || name == "/" || name == "\\" {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "Invalid file name"})
		return
	}

	tarStream := services.SingleFileTar(name, file, header.Size, time.Now())
	if err := h.dockerService.UploadToContainer(c.Request.Context(), connectionID, containerID, dest, tarStream); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"path":    strings.TrimRight(dest, "/") + "/" + name,
		"message": fmt.Sprintf("Uploaded to %s/%s", strings.TrimRight(dest, "/"), name),
	})
}
