package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// Operational Events & Incidents (Feature: events, monitoring_instances, dashboard)
func registerEvents(api *gin.RouterGroup, h Handlers) {
	api.GET("/events/summary", middleware.RequireAnyPermission([]string{"events", "monitoring_instances", "dashboard"}, "read"), h.Event.GetSummary)
	api.GET("/events", middleware.RequireAnyPermission([]string{"events", "monitoring_instances", "dashboard"}, "read"), h.Event.ListEvents)
	api.POST("/events/:id/ack", middleware.RequireAnyPermission([]string{"events", "monitoring_instances"}, "manage"), h.Event.AcknowledgeEvent)
	api.POST("/events/:id/resolve", middleware.RequireAnyPermission([]string{"events", "monitoring_instances"}, "manage"), h.Event.ResolveEvent)
	api.DELETE("/events/resolved", middleware.RequireAnyPermission([]string{"events", "monitoring_instances"}, "manage"), h.Event.ClearResolved)
}
