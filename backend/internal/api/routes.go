package api

import (
	"net/http"
	"server/internal/env"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"github.com/watchakorn-18k/scalar-go"
	scalargin "github.com/watchakorn-18k/scalar-go/middleware/gin"
)

type Handler interface {
	RegisterRoutes(public *gin.RouterGroup, protected *gin.RouterGroup)
}

func (api *Api) InitRoutes(identify, authMiddleware gin.HandlerFunc) {
	api.router = gin.Default()
	r := api.router

	// First, because it has its own login and HeadBypassMiddleware would make the
	// server send a body for HEAD.
	api.davHandler.RegisterRoutes(r)

	r.Use(cors.New(cors.Config{
		AllowOrigins: []string{env.GetEnvString("FRONTEND_ORIGIN"), env.GetEnvString("API_ORIGIN"), extensionOrigin},
		// The frontend passes requests on from its own address, whatever that is.
		AllowOriginWithContextFunc: isSameOrigin,
		// Only makes the scheme valid above, other extensions stay forbidden.
		AllowBrowserExtensions: true,
		AllowMethods:           []string{"GET", "POST", "OPTIONS"},
		AllowHeaders:           []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:          []string{"Content-Length"},
		AllowCredentials:       true,
		MaxAge:                 12 * time.Hour,
	}))

	r.Use(HeadBypassMiddleware)
	r.Use(identify)

	protected := r.Group("/", authMiddleware)

	registerRoutes := func(location string, h Handler) {
		public := r.Group(location)
		protected := protected.Group(location)
		h.RegisterRoutes(public, protected)
	}

	registerRoutes("/auth", api.authHandler)
	registerRoutes("/image", api.imageHandler)
	registerRoutes("/tags", api.tagHandler)
	registerRoutes("/user", api.userHandler)
	registerRoutes("/log", api.logHandler)
	registerRoutes("/board", api.boardHandler)
	registerRoutes("/discover", api.discoverHandler)

	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	r.GET("/openapi.json", func(c *gin.Context) {
		c.File("./docs/openapi.json")
	})

	r.GET("/docs", scalargin.Handler(&scalar.Options{
		SpecURL: "./docs/openapi.json",
		CustomOptions: scalar.CustomOptions{
			PageTitle: "kartonko API",
		},
		DarkMode: true,
	}))

	r.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusTemporaryRedirect, "/swagger/index.html")
	})

	r.GET("/health", api.GetHealthCheck)
}
