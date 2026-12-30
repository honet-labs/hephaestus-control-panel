package router

import (
	"github.com/gin-gonic/gin"

	"go-hephaestus/internal/middleware"
)

// OpenSearch Cluster Management (Feature: opensearch)
func registerOpenSearch(api *gin.RouterGroup, h Handlers) {
	api.GET("/opensearch/health", middleware.RequirePermission("opensearch", "read"), h.OpenSearch.GetHealth)
	api.GET("/opensearch/nodes", middleware.RequirePermission("opensearch", "read"), h.OpenSearch.GetNodesStats)
	api.GET("/opensearch/nodes/info", middleware.RequirePermission("opensearch", "read"), h.OpenSearch.GetNodesInfo)
	api.GET("/opensearch/indices", middleware.RequirePermission("opensearch", "read"), h.OpenSearch.GetIndices)
	api.GET("/opensearch/shards", middleware.RequirePermission("opensearch", "read"), h.OpenSearch.GetShards)
	api.GET("/opensearch/recovery", middleware.RequirePermission("opensearch", "read"), h.OpenSearch.GetRecovery)
	api.POST("/opensearch/query", middleware.RequirePermission("opensearch", "read"), h.OpenSearch.ExecuteQuery)
	api.GET("/opensearch/config", middleware.RequirePermission("opensearch", "read"), h.OpenSearch.GetConfig)
	api.GET("/opensearch/configs", middleware.RequirePermission("opensearch", "read"), h.OpenSearch.ListConfigs)
	api.POST("/opensearch/config", middleware.RequirePermission("opensearch", "manage"), h.OpenSearch.SaveConfig)
	api.POST("/opensearch/configs/:id/activate", middleware.RequirePermission("opensearch", "manage"), h.OpenSearch.ActivateConfig)
	api.POST("/opensearch/activate", middleware.RequirePermission("opensearch", "manage"), h.OpenSearch.ActivateConfig)
	api.DELETE("/opensearch/config", middleware.RequirePermission("opensearch", "manage"), h.OpenSearch.DeleteConfig)
	api.DELETE("/opensearch/config/:id", middleware.RequirePermission("opensearch", "manage"), h.OpenSearch.DeleteConfig)
	api.POST("/opensearch/test", middleware.RequirePermission("opensearch", "read"), h.OpenSearch.TestConnection)
	api.GET("/opensearch/configs/:id/shares", middleware.RequirePermission("opensearch", "read"), h.OpenSearch.ListShares)
	api.POST("/opensearch/configs/:id/shares", middleware.RequirePermission("opensearch", "manage"), h.OpenSearch.AddShare)
	api.DELETE("/opensearch/configs/:id/shares/:userId", middleware.RequirePermission("opensearch", "manage"), h.OpenSearch.DeleteShare)
	api.POST("/opensearch/configs/:id/visibility", middleware.RequirePermission("opensearch", "manage"), h.OpenSearch.UpdateVisibility)
}
