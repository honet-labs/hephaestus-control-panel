package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// Grok Debugger (Feature: grok_debugger); Data Prepper (Feature: dataprepper_config); OpenTelemetry Remote Config (Feature: opentelemetry_config); HCP self telemetry export via OpenTelemetry (traces & logs)
func registerIntegration(api *gin.RouterGroup, h Handlers) {
	// Grok Debugger (Feature: grok_debugger)
	api.POST("/grok/test", middleware.RequirePermission("grok_debugger", "read"), h.Grok.Test)
	api.GET("/grok/patterns", middleware.RequirePermission("grok_debugger", "read"), h.Grok.GetPatterns)
	// Data Prepper (Feature: dataprepper_config)
	api.GET("/dataprepper/pipelines", middleware.RequirePermission("dataprepper_config", "read"), h.DataPrepper.ListPipelines)
	api.GET("/dataprepper/pipeline", middleware.RequirePermission("dataprepper_config", "read"), h.DataPrepper.GetPipelineFile)
	api.GET("/dataprepper/pipeline/history", middleware.RequirePermission("dataprepper_config", "read"), h.DataPrepper.ListHistory)
	api.POST("/dataprepper/pipeline", middleware.RequirePermission("dataprepper_config", "manage"), h.DataPrepper.SavePipelineFile)
	api.POST("/dataprepper/pipeline/rename", middleware.RequirePermission("dataprepper_config", "manage"), h.DataPrepper.RenamePipelineFile)
	api.DELETE("/dataprepper/pipeline", middleware.RequirePermission("dataprepper_config", "manage"), h.DataPrepper.DeletePipelineFile)
	api.POST("/dataprepper/validate", middleware.RequirePermission("dataprepper_config", "read"), h.DataPrepper.ValidateYAML)
	// OpenTelemetry Remote Config (Feature: opentelemetry_config)
	api.GET("/otel/hosts", middleware.RequirePermission("opentelemetry_config", "read"), h.OTel.ListHosts)
	api.GET("/otel/hosts/:id", middleware.RequirePermission("opentelemetry_config", "read"), h.OTel.GetHost)
	api.POST("/otel/hosts", middleware.RequirePermission("opentelemetry_config", "manage"), h.OTel.SaveHost)
	api.PUT("/otel/hosts/:id", middleware.RequirePermission("opentelemetry_config", "manage"), h.OTel.SaveHost)
	api.DELETE("/otel/hosts/:id", middleware.RequirePermission("opentelemetry_config", "manage"), h.OTel.DeleteHost)
	api.POST("/otel/hosts/test", middleware.RequirePermission("opentelemetry_config", "read"), h.OTel.TestHost)
	api.GET("/otel/hosts/:id/status", middleware.RequirePermission("opentelemetry_config", "read"), h.OTel.GetHostStatus)
	api.GET("/otel/hosts/:id/config", middleware.RequirePermission("opentelemetry_config", "read"), h.OTel.GetConfigFile)
	api.POST("/otel/hosts/:id/config", middleware.RequirePermission("opentelemetry_config", "manage"), h.OTel.SaveConfigFile)
	api.POST("/otel/hosts/:id/validate", middleware.RequirePermission("opentelemetry_config", "read"), h.OTel.ValidateConfig)
	api.POST("/otel/hosts/:id/restart", middleware.RequirePermission("opentelemetry_config", "manage"), h.OTel.RestartService)
	api.GET("/otel/presets", middleware.RequirePermission("opentelemetry_config", "read"), h.OTel.GetPresets)
	api.GET("/otel/hosts/:id/history", middleware.RequirePermission("opentelemetry_config", "read"), h.OTel.ListHistory)
	api.GET("/otel/hosts/:id/shares", middleware.RequirePermission("opentelemetry_config", "read"), h.OTel.ListShares)
	api.POST("/otel/hosts/:id/shares", middleware.RequirePermission("opentelemetry_config", "manage"), h.OTel.AddShare)
	api.DELETE("/otel/hosts/:id/shares/:userId", middleware.RequirePermission("opentelemetry_config", "manage"), h.OTel.DeleteShare)
	api.POST("/otel/hosts/:id/visibility", middleware.RequirePermission("opentelemetry_config", "manage"), h.OTel.UpdateVisibility)
	// HCP self telemetry export via OpenTelemetry (traces & logs)
	api.GET("/otel/export", middleware.RequirePermission("opentelemetry_config", "read"), h.OTelExport.Get)
	api.PUT("/otel/export", middleware.RequirePermission("opentelemetry_config", "manage"), h.OTelExport.Save)
	api.POST("/otel/export/test", middleware.RequirePermission("opentelemetry_config", "read"), h.OTelExport.Test)
}
