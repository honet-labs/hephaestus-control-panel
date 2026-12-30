package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// Backups (Feature: backup)
func registerBackup(api *gin.RouterGroup, h Handlers) {
	api.GET("/backup/databases", middleware.RequirePermission("backup", "read"), h.Backup.ListDBConfigs)
	api.POST("/backup/databases", middleware.RequirePermission("backup", "manage"), h.Backup.SaveDBConfig)
	api.POST("/backup/databases/test", middleware.RequirePermission("backup", "manage"), h.Backup.TestDBConfig)
	api.DELETE("/backup/databases/:id", middleware.RequirePermission("backup", "manage"), h.Backup.DeleteDBConfig)
	api.GET("/backup/destinations", middleware.RequirePermission("backup", "read"), h.Backup.ListDestinations)
	api.POST("/backup/destinations", middleware.RequirePermission("backup", "manage"), h.Backup.SaveDestination)
	api.POST("/backup/destinations/test", middleware.RequirePermission("backup", "manage"), h.Backup.TestDestination)
	api.DELETE("/backup/destinations/:id", middleware.RequirePermission("backup", "manage"), h.Backup.DeleteDestination)
	api.GET("/backup/schedules", middleware.RequirePermission("backup", "read"), h.Backup.ListSchedules)
	api.POST("/backup/schedules", middleware.RequirePermission("backup", "manage"), h.Backup.SaveSchedule)
	api.DELETE("/backup/schedules/:id", middleware.RequirePermission("backup", "manage"), h.Backup.DeleteSchedule)
	api.POST("/backup/run", middleware.RequirePermission("backup", "manage"), h.Backup.RunBackup)
	api.GET("/backup/history", middleware.RequirePermission("backup", "read"), h.Backup.ListHistory)
	api.GET("/backup/history/:id/logs", middleware.RequirePermission("backup", "read"), h.Backup.GetHistoryLogs)
	api.GET("/backup/history/:id/download", middleware.RequirePermission("backup", "read"), h.Backup.DownloadBackup)
	api.DELETE("/backup/history/:id", middleware.RequirePermission("backup", "manage"), h.Backup.DeleteHistory)
	api.GET("/backup/containers", middleware.RequirePermission("backup", "read"), h.Backup.ListContainerBackups)
	api.POST("/backup/containers/run", middleware.RequirePermission("backup", "manage"), h.Backup.RunContainerBackup)
	api.POST("/backup/containers/run-stream", middleware.RequirePermission("backup", "manage"), h.Backup.RunContainerBackupStream)
	api.GET("/backup/containers/:filename/inspect", middleware.RequirePermission("backup", "read"), h.Backup.InspectContainerBackup)
	api.POST("/backup/containers/restore", middleware.RequirePermission("backup", "manage"), h.Backup.RestoreContainer)
	api.POST("/backup/containers/restore-stream", middleware.RequirePermission("backup", "manage"), h.Backup.RestoreContainerStream)
	api.GET("/backup/containers/:filename/download", middleware.RequirePermission("backup", "read"), h.Backup.DownloadContainerBackup)
	api.DELETE("/backup/containers/:filename", middleware.RequirePermission("backup", "manage"), h.Backup.DeleteContainerBackup)
}
