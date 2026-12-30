package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// Status Pages (Feature: status_pages)
func registerStatusPages(api *gin.RouterGroup, h Handlers) {
	api.GET("/status-pages", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "read"), h.StatusPage.ListPages)
	api.POST("/status-pages", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "manage"), h.StatusPage.CreatePage)
	api.GET("/status-pages/sources", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "read"), h.StatusPage.GetSourceOptions)
	api.GET("/status-pages/:id", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "read"), h.StatusPage.GetPage)
	api.PUT("/status-pages/:id", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "manage"), h.StatusPage.UpdatePage)
	api.DELETE("/status-pages/:id", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "manage"), h.StatusPage.DeletePage)
	api.GET("/status-pages/:id/live", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "read"), h.StatusPage.GetLiveReportAdmin)
	api.POST("/status-pages/:id/groups", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "manage"), h.StatusPage.SaveGroup)
	api.DELETE("/status-pages/groups/:groupId", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "manage"), h.StatusPage.DeleteGroup)
	api.POST("/status-pages/:id/items", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "manage"), h.StatusPage.SaveItem)
	api.DELETE("/status-pages/items/:itemId", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "manage"), h.StatusPage.DeleteItem)
	api.POST("/status-pages/:id/incidents", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "manage"), h.StatusPage.SaveIncident)
	api.DELETE("/status-pages/incidents/:incidentId", middleware.RequireAnyPermission([]string{"status_pages", "slideshow", "monitoring_instances"}, "manage"), h.StatusPage.DeleteIncident)
}
