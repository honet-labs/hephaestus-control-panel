package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// Visual Reporting (Feature: reports)
func registerReports(api *gin.RouterGroup, h Handlers) {
	api.GET("/reports", middleware.RequirePermission("reports", "read"), h.Report.ListReports)
	api.POST("/reports", middleware.RequirePermission("reports", "manage"), h.Report.CreateReport)
	api.GET("/reports/:id", middleware.RequirePermission("reports", "read"), h.Report.GetReport)
	api.PUT("/reports/:id", middleware.RequirePermission("reports", "manage"), h.Report.UpdateReport)
	api.DELETE("/reports/:id", middleware.RequirePermission("reports", "manage"), h.Report.DeleteReport)
	api.POST("/reports/:id/widgets", middleware.RequirePermission("reports", "manage"), h.Report.CreateWidget)
	api.POST("/reports/widgets", middleware.RequirePermission("reports", "manage"), h.Report.CreateWidget)
	api.PUT("/reports/widgets/:widgetId", middleware.RequirePermission("reports", "manage"), h.Report.UpdateWidget)
	api.DELETE("/reports/widgets/:widgetId", middleware.RequirePermission("reports", "manage"), h.Report.DeleteWidget)
	api.POST("/reports/query-data", middleware.RequirePermission("reports", "read"), h.Report.QueryWidgetData)
	api.GET("/reports/zabbix/hosts", middleware.RequirePermission("reports", "read"), h.Zabbix.ListHosts)
	api.GET("/reports/zabbix/items", middleware.RequirePermission("reports", "read"), h.Zabbix.ListItems)
}
