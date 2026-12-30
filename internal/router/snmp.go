package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// SNMP (Feature: snmp)
func registerSNMP(api *gin.RouterGroup, h Handlers) {
	api.POST("/snmp/discover", middleware.RequirePermission("snmp", "read"), h.SNMP.Discover)
	api.GET("/snmp/profiles", middleware.RequirePermission("snmp", "read"), h.SNMP.GetProfiles)
	api.POST("/snmp/subnet-scan", middleware.RequirePermission("snmp", "read"), h.SNMP.ScanSubnet)
	api.POST("/snmp/query", middleware.RequirePermission("snmp", "read"), h.SNMP.Query)
	api.GET("/snmp/mibs", middleware.RequirePermission("snmp", "read"), h.SNMP.ListMibs)
	api.POST("/snmp/mibs", middleware.RequirePermission("snmp", "manage"), h.SNMP.ImportMib)
	api.DELETE("/snmp/mibs/:name", middleware.RequirePermission("snmp", "manage"), h.SNMP.DeleteMib)
	api.GET("/snmp/translate", middleware.RequirePermission("snmp", "read"), h.SNMP.TranslateOID)
}
