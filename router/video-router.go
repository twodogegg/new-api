package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"

	"github.com/gin-gonic/gin"
)

func SetVideoRouter(router *gin.Engine) {
	videoSharedRouter := router.Group("/v1")
	videoSharedRouter.Use(middleware.RouteTag("relay"))
	videoSharedRouter.Use(middleware.TokenAuth())
	videoSharedRouter.Use(middleware.SystemPerformanceCheck())
	videoSharedRouter.POST(
		"/video/generations",
		middleware.PinTaskPluginEndpoint(),
		middleware.TaskPluginEndpointOnly(middleware.ModelRequestRateLimit()),
		middleware.PrepareTaskPluginEndpoint(),
		middleware.Distribute(),
		func(c *gin.Context) {
			controller.RelayTaskPluginEndpoint(c, controller.RelayTask)
		},
	)

	// Video content proxy is registered by SetTaskPluginProtocolRouter
	// (GET /v1/videos/:task_id/content -> controller.VideoProxy).

	// Prompt optimization returns the rewritten prompt without creating a
	// video task. It resolves the channel itself, so no distributor runs here.
	promptRouter := router.Group("/v1")
	promptRouter.Use(middleware.RouteTag("relay"))
	promptRouter.Use(middleware.TokenAuth(), middleware.SystemPerformanceCheck())
	promptRouter.POST("/prompts/optimize", controller.OptimizePromptHandler)

	videoV1Router := router.Group("/v1")
	videoV1Router.Use(middleware.RouteTag("relay"))
	videoV1Router.Use(middleware.TokenAuth(), middleware.Distribute())
	{
		videoV1Router.GET("/video/generations/:task_id", controller.RelayTaskFetch)
		videoV1Router.POST("/videos/:video_id/remix", controller.RelayTask)
	}

	// darl fork: extra unified-video endpoints on top of the OpenAI video
	// protocol routes. POST /v1/videos, GET /v1/videos/:video_id and the
	// content proxy are served by SetTaskPluginProtocolRouter. The wildcard
	// name must stay :video_id to match the remix route on the same segment.
	{
		videoV1Router.POST("/videos/:video_id/continue", controller.RelayTask)
		videoV1Router.POST("/videos/:video_id/second-sampling", controller.RelayTask)
		videoV1Router.DELETE("/videos/:video_id", controller.CancelVideoTask)
	}
}
