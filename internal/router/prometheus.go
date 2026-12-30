package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// Prometheus & PromQL (Feature: prometheus_config)
func registerPrometheus(api *gin.RouterGroup, h Handlers) {
	api.GET("/prometheus/query", middleware.RequirePermission("prometheus_config", "read"), h.Prometheus.Query)
	api.POST("/prometheus/reload", middleware.RequirePermission("prometheus_config", "manage"), h.Prometheus.Reload)
	api.GET("/prometheus/config", middleware.RequirePermission("prometheus_config", "read"), h.Prometheus.GetConfig)
	api.POST("/prometheus/config", middleware.RequirePermission("prometheus_config", "manage"), h.Prometheus.SaveConfig)
	api.POST("/prometheus/validate", middleware.RequirePermission("prometheus_config", "read"), h.Prometheus.ValidateConfig)
}
