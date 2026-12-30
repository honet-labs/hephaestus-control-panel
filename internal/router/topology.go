package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// Topology (Feature: network_topology)
func registerTopology(api *gin.RouterGroup, h Handlers) {
	api.GET("/topology", middleware.RequirePermission("network_topology", "read"), h.Topology.GetGraph)
	api.GET("/topology/users", middleware.RequirePermission("network_topology", "read"), h.Topology.ListAvailableUsers)
	api.GET("/topology/sheets", middleware.RequirePermission("network_topology", "read"), h.Topology.ListSheets)
	api.POST("/topology/sheets", middleware.RequirePermission("network_topology", "manage"), h.Topology.CreateSheet)
	api.PUT("/topology/sheets/:id", middleware.RequirePermission("network_topology", "manage"), h.Topology.UpdateSheet)
	api.PUT("/topology/sheets/:id/visibility", middleware.RequirePermission("network_topology", "manage"), h.Topology.UpdateSheetVisibility)
	api.DELETE("/topology/sheets/:id", middleware.RequirePermission("network_topology", "manage"), h.Topology.DeleteSheet)
	api.GET("/topology/sheets/:id/shares", middleware.RequirePermission("network_topology", "read"), h.Topology.ListSheetShares)
	api.POST("/topology/sheets/:id/shares", middleware.RequirePermission("network_topology", "manage"), h.Topology.AddSheetShare)
	api.DELETE("/topology/sheets/:id/shares/:userId", middleware.RequirePermission("network_topology", "manage"), h.Topology.DeleteSheetShare)
	api.POST("/topology/devices", middleware.RequirePermission("network_topology", "manage"), h.Topology.SaveDevice)
	api.PUT("/topology/devices/:id/position", middleware.RequirePermission("network_topology", "manage"), h.Topology.UpdatePosition)
	api.DELETE("/topology/devices/:id", middleware.RequirePermission("network_topology", "manage"), h.Topology.DeleteDevice)
	api.POST("/topology/devices/:id/remove-from-canvas", middleware.RequirePermission("network_topology", "manage"), h.Topology.RemoveDeviceFromCanvas)
	api.POST("/topology/edges", middleware.RequirePermission("network_topology", "manage"), h.Topology.SaveEdge)
	api.DELETE("/topology/edges/:id", middleware.RequirePermission("network_topology", "manage"), h.Topology.DeleteEdge)
	api.GET("/topology/discover/prometheus", middleware.RequirePermission("network_topology", "read"), h.Topology.DiscoverPrometheus)
	api.GET("/topology/discover/subnet", middleware.RequirePermission("network_topology", "read"), h.Topology.ScanSubnet)
	api.POST("/topology/sync/remote-server", middleware.RequirePermission("network_topology", "manage"), h.Topology.SyncRemoteServers)
	api.GET("/topology/sync/remote-server", middleware.RequirePermission("network_topology", "manage"), h.Topology.SyncRemoteServers)
	api.GET("/topology/ping", middleware.RequirePermission("network_topology", "read"), h.Topology.PingDevice)
}
