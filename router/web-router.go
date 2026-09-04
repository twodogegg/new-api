package router

import (
	"embed"
	"net/http"
	"path"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-contrib/gzip"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"
)

// WebAssets holds the embedded dashboard frontend assets.
type WebAssets struct {
	BuildFS   embed.FS
	IndexPage []byte
	DocsDir   string
}

func SetWebRouter(router *gin.Engine, assets WebAssets) {
	frontendFS := common.EmbedFolder(assets.BuildFS, "web/dist")
	router.Use(gzip.Gzip(gzip.DefaultCompression))
	router.Use(middleware.GlobalWebRateLimit())
	router.Use(middleware.Cache())
	if assets.DocsDir != "" {
		docsFS := http.FileServer(http.Dir(assets.DocsDir))
		serveDocs := func(c *gin.Context) {
			filePath := c.Param("filepath")
			if filePath == "" || strings.HasSuffix(filePath, "/") {
				filePath += "index.html"
			} else if path.Ext(filePath) == "" {
				filePath += ".html"
			}
			c.Request.URL.Path = filePath
			docsFS.ServeHTTP(c.Writer, c.Request)
		}
		router.GET("/docs/*filepath", serveDocs)
		router.HEAD("/docs/*filepath", serveDocs)
	}
	router.Use(static.Serve("/", frontendFS))
	router.NoRoute(func(c *gin.Context) {
		c.Set(middleware.RouteTagKey, "web")
		if strings.HasPrefix(c.Request.RequestURI, "/v1") || strings.HasPrefix(c.Request.RequestURI, "/api") || strings.HasPrefix(c.Request.RequestURI, "/assets") {
			controller.RelayNotFound(c)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.Data(http.StatusOK, "text/html; charset=utf-8", assets.IndexPage)
	})
}
