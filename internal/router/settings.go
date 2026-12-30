package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// Live Logs, Services & Queue (Feature: settings); Settings & System Stats; User & Role Management (Exclusive to ADMIN role); Monitoring Views / Slide Show (Feature: slideshow)
func registerSettings(api *gin.RouterGroup, h Handlers) {
	// Live Logs, Services & Queue (Feature: settings)
	api.GET("/logs", middleware.RequirePermission("settings", "read"), h.Logs.GetRecentLogs)
	api.GET("/logs/recent", middleware.RequirePermission("settings", "read"), h.Logs.GetRecentLogs)
	api.GET("/services", middleware.RequirePermission("settings", "read"), h.Queue.ListServices)
	api.POST("/services/:id/restart", middleware.RequirePermission("settings", "manage"), h.Queue.RestartService)
	api.GET("/queue/jobs", middleware.RequirePermission("settings", "read"), h.Queue.ListJobs)
	api.GET("/queue/jobs/:id", middleware.RequirePermission("settings", "read"), h.Queue.GetJob)
	api.POST("/queue/jobs/trigger", middleware.RequirePermission("settings", "manage"), h.Queue.TriggerJob)
	api.POST("/queue/jobs/:id/cancel", middleware.RequirePermission("settings", "manage"), h.Queue.CancelJob)
	// Settings & System Stats
	api.GET("/settings/system", middleware.RequirePermission("settings", "read"), h.Settings.GetSystemStats)
	api.GET("/settings/activity-logs", middleware.RequirePermission("settings", "read"), h.Settings.ListActivityLogs)
	// User & Role Management (Exclusive to ADMIN role)
	api.GET("/settings/users", middleware.RequireRole("ADMIN"), h.Settings.ListUsers)
	api.POST("/settings/users", middleware.RequireRole("ADMIN"), h.Settings.CreateUser)
	api.PUT("/settings/users/:id", middleware.RequireRole("ADMIN"), h.Settings.UpdateUser)
	api.PUT("/settings/users/:id/role", middleware.RequireRole("ADMIN"), h.Settings.UpdateUserRole)
	api.DELETE("/settings/users/:id", middleware.RequireRole("ADMIN"), h.Settings.DeleteUser)
	api.POST("/settings/users/:id/mfa/reset", middleware.RequireRole("ADMIN"), h.Settings.ResetMFA)
	api.POST("/settings/users/:id/verify-email/resend", middleware.RequireRole("ADMIN"), h.Settings.ResendEmailVerification)
	api.GET("/settings/smtp", middleware.RequireRole("ADMIN"), h.Settings.GetSMTP)
	api.PUT("/settings/smtp", middleware.RequireRole("ADMIN"), h.Settings.SaveSMTP)
	api.POST("/settings/smtp/test", middleware.RequireRole("ADMIN"), h.Settings.TestSMTP)
	api.GET("/settings/ip-access", middleware.RequireRole("ADMIN"), h.Settings.GetIPAccess)
	api.PUT("/settings/ip-access", middleware.RequireRole("ADMIN"), h.Settings.SaveIPAccess)
	api.GET("/settings/roles", middleware.RequireRole("ADMIN"), h.Settings.ListRoles)
	api.POST("/settings/roles", middleware.RequireRole("ADMIN"), h.Settings.SaveRole)
	api.DELETE("/settings/roles/:id", middleware.RequireRole("ADMIN"), h.Settings.DeleteRole)
	// Monitoring Views / Slide Show (Feature: slideshow)
	api.GET("/monitoring-views", middleware.RequirePermission("slideshow", "read"), h.Settings.ListMonitoringViews)
	api.POST("/monitoring-views", middleware.RequirePermission("slideshow", "manage"), h.Settings.SaveMonitoringView)
	api.DELETE("/monitoring-views/:id", middleware.RequirePermission("slideshow", "manage"), h.Settings.DeleteMonitoringView)
}
