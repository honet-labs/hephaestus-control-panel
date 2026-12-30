package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// Remote Hosts & SFTP (Feature: remote_servers); VPS Telemetry, Processes, Services, and Network (Feature: remote_servers) - Compatibility aliases
func registerRemoteHost(api *gin.RouterGroup, h Handlers) {
	// Remote Hosts & SFTP (Feature: remote_servers)
	api.GET("/remote-host", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.List)
	api.GET("/remote-host/:id", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.GetByID)
	api.POST("/remote-host", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.Save)
	api.POST("/remote-host/batch-group", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.BatchUpdateGroup)
	api.DELETE("/remote-host/:id", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.Delete)
	api.POST("/remote-host/test", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.TestConnection)
	api.GET("/remote-host/:id/rdp", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.DownloadRdpFile)
	api.GET("/remote-host/:id/sftp/list", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.SftpList)
	api.POST("/remote-host/:id/sftp/upload", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.SftpUpload)
	api.GET("/remote-host/:id/sftp/download", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.SftpDownload)
	api.DELETE("/remote-host/:id/sftp/delete", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.SftpDelete)
	api.POST("/remote-host/:id/sftp/mkdir", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.SftpMkdir)
	api.POST("/remote-host/sftp/transfer-remote", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.SftpTransferRemote)
	api.GET("/remote-host/:id/metrics", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.GetMetrics)
	api.GET("/remote-host/:id/processes", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.GetProcesses)
	api.DELETE("/remote-host/:id/processes/:pid", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.KillProcess)
	api.GET("/remote-host/:id/services", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.GetServices)
	api.POST("/remote-host/:id/services/control", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.ControlService)
	api.GET("/remote-host/:id/network", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.GetNetworkInfo)
	api.GET("/remote-host/:id/firewall", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.GetFirewallStatus)
	api.POST("/remote-host/:id/firewall/rules", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.AddFirewallRule)
	api.DELETE("/remote-host/:id/firewall/rules/:ruleId", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.DeleteFirewallRule)
	api.POST("/remote-host/:id/firewall/toggle", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.ToggleFirewall)
	api.GET("/ssh-connections", middleware.RequirePermission("connections", "read"), h.SSHConnection.List)
	api.POST("/ssh-connections", middleware.RequirePermission("connections", "manage"), h.SSHConnection.Save)
	api.POST("/ssh-connections/test", middleware.RequirePermission("connections", "manage"), h.SSHConnection.Test)
	api.DELETE("/ssh-connections/:id", middleware.RequirePermission("connections", "manage"), h.SSHConnection.Delete)
	api.GET("/remote-host/users", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.ListAvailableUsers)
	api.GET("/remote-host/:id/shares", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.ListShares)
	api.POST("/remote-host/:id/shares", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.AddShare)
	api.DELETE("/remote-host/:id/shares/:userId", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.DeleteShare)
	// VPS Telemetry, Processes, Services, and Network (Feature: remote_servers) - Compatibility aliases
	api.GET("/vps/:id/metrics", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.GetMetrics)
	api.GET("/vps/:id/processes", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.GetProcesses)
	api.POST("/vps/:id/processes/:pid/kill", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.KillProcess)
	api.DELETE("/vps/:id/processes/:pid", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.KillProcess)
	api.GET("/vps/:id/services", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.GetServices)
	api.POST("/vps/:id/services/control", middleware.RequirePermission("remote_servers", "manage"), h.RemoteHost.ControlService)
	api.GET("/vps/:id/network", middleware.RequirePermission("remote_servers", "read"), h.RemoteHost.GetNetworkInfo)
}
