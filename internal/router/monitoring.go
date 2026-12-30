package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// Monitoring Instances (Feature: monitoring_instances)
func registerMonitoring(api *gin.RouterGroup, h Handlers) {
	api.GET("/monitoring/instances", middleware.RequirePermission("monitoring_instances", "read"), h.MonitoringInstance.ListInstances)
	api.GET("/monitoring/instances/groups", middleware.RequirePermission("monitoring_instances", "read"), h.MonitoringInstance.GetGroups)
	api.GET("/monitoring/containers", middleware.RequirePermission("monitoring_instances", "read"), h.MonitoringInstance.ListContainers)
	api.GET("/monitoring/containers/history", middleware.RequirePermission("monitoring_instances", "read"), h.MonitoringInstance.GetContainerHistory)
	api.GET("/monitoring/instances/:id", middleware.RequirePermission("monitoring_instances", "read"), h.MonitoringInstance.GetInstance)
	api.POST("/monitoring/instances", middleware.RequirePermission("monitoring_instances", "manage"), h.MonitoringInstance.CreateInstance)
	api.PUT("/monitoring/instances/:id", middleware.RequirePermission("monitoring_instances", "manage"), h.MonitoringInstance.UpdateInstance)
	api.DELETE("/monitoring/instances/:id", middleware.RequirePermission("monitoring_instances", "manage"), h.MonitoringInstance.DeleteInstance)
	api.PUT("/monitoring/instances/:id/alert", middleware.RequirePermission("monitoring_instances", "manage"), h.MonitoringInstance.ToggleAlert)
	api.POST("/monitoring/instances/sync-remote-hosts", middleware.RequirePermission("monitoring_instances", "manage"), h.MonitoringInstance.SyncFromRemoteHosts)
	api.GET("/monitoring/instances/:id/history", middleware.RequirePermission("monitoring_instances", "read"), h.MonitoringInstance.GetInstanceHistory)
	api.GET("/monitoring/instances/:id/shares", middleware.RequirePermission("monitoring_instances", "manage"), h.MonitoringInstance.ListShares)
	api.POST("/monitoring/instances/:id/shares", middleware.RequirePermission("monitoring_instances", "manage"), h.MonitoringInstance.AddShare)
	api.DELETE("/monitoring/instances/:id/shares/:userId", middleware.RequirePermission("monitoring_instances", "manage"), h.MonitoringInstance.DeleteShare)
	api.GET("/monitoring/instances/engine/status", middleware.RequirePermission("monitoring_instances", "read"), h.MonitoringInstance.GetEngineStatus)
	api.POST("/monitoring/instances/engine/interval", middleware.RequirePermission("monitoring_instances", "manage"), h.MonitoringInstance.SetEngineInterval)
	api.POST("/monitoring/instances/poll-now", middleware.RequirePermission("monitoring_instances", "read"), h.MonitoringInstance.PollNow)
	api.GET("/monitoring/zabbix/hosts", middleware.RequirePermission("monitoring_instances", "read"), h.Zabbix.ListHosts)
	api.POST("/monitoring/instances/:id/fetch-ssh", middleware.RequirePermission("monitoring_instances", "read"), h.MonitoringInstance.FetchSSHMetrics)
}
