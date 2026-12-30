package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// External Monitoring Connections (Feature: connections); Zabbix API Connections (Feature: connections)
func registerConnections(api *gin.RouterGroup, h Handlers) {
	// External Monitoring Connections (Feature: connections)
	api.GET("/settings/grafana", middleware.RequirePermission("connections", "read"), h.Settings.ListGrafana)
	api.POST("/settings/grafana", middleware.RequirePermission("connections", "manage"), h.Settings.SaveGrafana)
	api.POST("/settings/grafana/test", middleware.RequirePermission("connections", "read"), h.Settings.TestGrafana)
	api.GET("/settings/grafana/datasources", middleware.RequirePermission("connections", "read"), h.Settings.GetGrafanaDatasources)
	api.GET("/reports/grafana/datasources", middleware.RequirePermission("reports", "read"), h.Settings.GetGrafanaDatasources)
	api.POST("/settings/grafana/:id/active", middleware.RequirePermission("connections", "manage"), h.Settings.SetActiveGrafana)
	api.DELETE("/settings/grafana/:id", middleware.RequirePermission("connections", "manage"), h.Settings.DeleteGrafana)
	api.GET("/settings/grafana/:id/shares", middleware.RequirePermission("connections", "read"), h.Settings.ListGrafanaShares)
	api.POST("/settings/grafana/:id/shares", middleware.RequirePermission("connections", "manage"), h.Settings.AddGrafanaShare)
	api.DELETE("/settings/grafana/:id/shares/:userId", middleware.RequirePermission("connections", "manage"), h.Settings.DeleteGrafanaShare)
	api.POST("/settings/grafana/:id/visibility", middleware.RequirePermission("connections", "manage"), h.Settings.UpdateGrafanaVisibility)
	// Zabbix API Connections (Feature: connections)
	api.GET("/settings/zabbix", middleware.RequirePermission("connections", "read"), h.Zabbix.List)
	api.POST("/settings/zabbix", middleware.RequirePermission("connections", "manage"), h.Zabbix.Save)
	api.POST("/settings/zabbix/test", middleware.RequirePermission("connections", "read"), h.Zabbix.Test)
	api.POST("/settings/zabbix/:id/active", middleware.RequirePermission("connections", "manage"), h.Zabbix.SetActive)
	api.DELETE("/settings/zabbix/:id", middleware.RequirePermission("connections", "manage"), h.Zabbix.Delete)
	api.GET("/settings/prometheus", middleware.RequirePermission("connections", "read"), h.Settings.ListPrometheus)
	api.POST("/settings/prometheus", middleware.RequirePermission("connections", "manage"), h.Settings.SavePrometheus)
	api.POST("/settings/prometheus/:id/active", middleware.RequirePermission("connections", "manage"), h.Settings.SetActivePrometheus)
	api.DELETE("/settings/prometheus/:id", middleware.RequirePermission("connections", "manage"), h.Settings.DeletePrometheus)
	api.POST("/settings/prometheus/test", middleware.RequirePermission("connections", "read"), h.Prometheus.TestConnection)
	api.GET("/settings/prometheus/:id/shares", middleware.RequirePermission("connections", "read"), h.Settings.ListPrometheusShares)
	api.POST("/settings/prometheus/:id/shares", middleware.RequirePermission("connections", "manage"), h.Settings.AddPrometheusShare)
	api.DELETE("/settings/prometheus/:id/shares/:userId", middleware.RequirePermission("connections", "manage"), h.Settings.DeletePrometheusShare)
	api.POST("/settings/prometheus/:id/visibility", middleware.RequirePermission("connections", "manage"), h.Settings.UpdatePrometheusVisibility)
	api.GET("/settings/database", middleware.RequireRole("ADMIN"), h.Settings.GetDatabaseConfig)
	api.POST("/settings/database", middleware.RequireRole("ADMIN"), h.Settings.UpdateDatabaseConfig)
	api.POST("/settings/database/test", middleware.RequireRole("ADMIN"), h.Settings.TestDatabaseConnection)
	api.GET("/settings/threads", middleware.RequirePermission("settings", "read"), h.Settings.GetServiceThreads)
	api.POST("/settings/threads", middleware.RequirePermission("settings", "manage"), h.Settings.UpdateServiceThreads)
}
