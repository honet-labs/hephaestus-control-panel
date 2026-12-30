package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// IP Address Management (Feature: ipam)
func registerIPAM(api *gin.RouterGroup, h Handlers) {
	api.GET("/ipam/stats", middleware.RequirePermission("ipam", "read"), h.IPAM.GetSummaryStats)
	api.GET("/ipam/subnets", middleware.RequirePermission("ipam", "read"), h.IPAM.ListSubnets)
	api.POST("/ipam/subnets", middleware.RequirePermission("ipam", "manage"), h.IPAM.CreateSubnet)
	api.POST("/ipam/subnets/scan-all", middleware.RequirePermission("ipam", "manage"), h.IPAM.ScanAllSubnets)
	api.GET("/ipam/subnets/:id", middleware.RequirePermission("ipam", "read"), h.IPAM.GetSubnet)
	api.PUT("/ipam/subnets/:id", middleware.RequirePermission("ipam", "manage"), h.IPAM.UpdateSubnet)
	api.DELETE("/ipam/subnets/:id", middleware.RequirePermission("ipam", "manage"), h.IPAM.DeleteSubnet)
	api.POST("/ipam/subnets/:id/scan", middleware.RequirePermission("ipam", "manage"), h.IPAM.TriggerScan)
	api.GET("/ipam/subnets/:id/next-available", middleware.RequirePermission("ipam", "read"), h.IPAM.GetNextAvailableIP)
	api.GET("/ipam/subnets/:id/logs", middleware.RequirePermission("ipam", "read"), h.IPAM.ListScanLogs)
	api.POST("/ipam/addresses", middleware.RequirePermission("ipam", "manage"), h.IPAM.SaveAddress)
	api.PUT("/ipam/addresses/:id", middleware.RequirePermission("ipam", "manage"), h.IPAM.UpdateAddress)
	api.DELETE("/ipam/addresses/:id", middleware.RequirePermission("ipam", "manage"), h.IPAM.DeleteAddress)
	api.POST("/ipam/addresses/ping", middleware.RequirePermission("ipam", "read"), h.IPAM.PingIP)
}
