package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// Server Inventory & Hardware Specs (Feature: server_inventory, connections, or infrastructure)
func registerInventory(api *gin.RouterGroup, h Handlers) {
	api.GET("/inventory/servers", middleware.RequireAnyPermission([]string{"server_inventory", "connections", "infrastructure"}, "read"), h.ServerInventory.List)
	api.GET("/inventory/servers/stats", middleware.RequireAnyPermission([]string{"server_inventory", "connections", "infrastructure"}, "read"), h.ServerInventory.GetStats)
	api.GET("/inventory/servers/template", middleware.RequireAnyPermission([]string{"server_inventory", "connections", "infrastructure"}, "read"), h.ServerInventory.DownloadTemplate)
	api.GET("/inventory/servers/export", middleware.RequireAnyPermission([]string{"server_inventory", "connections", "infrastructure"}, "read"), h.ServerInventory.ExportCSV)
	api.POST("/inventory/servers/import", middleware.RequireAnyPermission([]string{"server_inventory", "connections", "infrastructure"}, "manage"), h.ServerInventory.ImportCSV)
	api.POST("/inventory/servers/sync-all", middleware.RequireAnyPermission([]string{"server_inventory", "connections", "infrastructure"}, "manage"), h.ServerInventory.SyncAllRemoteHosts)
	api.POST("/inventory/servers/sync-remote/:remoteHostId", middleware.RequireAnyPermission([]string{"server_inventory", "connections", "infrastructure"}, "manage"), h.ServerInventory.SyncFromRemoteHost)
	api.GET("/inventory/servers/:id", middleware.RequireAnyPermission([]string{"server_inventory", "connections", "infrastructure"}, "read"), h.ServerInventory.GetByID)
	api.POST("/inventory/servers", middleware.RequireAnyPermission([]string{"server_inventory", "connections", "infrastructure"}, "manage"), h.ServerInventory.Create)
	api.PUT("/inventory/servers/:id", middleware.RequireAnyPermission([]string{"server_inventory", "connections", "infrastructure"}, "manage"), h.ServerInventory.Update)
	api.DELETE("/inventory/servers/:id", middleware.RequireAnyPermission([]string{"server_inventory", "connections", "infrastructure"}, "manage"), h.ServerInventory.Delete)
}
