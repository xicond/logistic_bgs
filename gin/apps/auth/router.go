package main

import (
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/handlers"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/middleware"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// SetupRouter initializes the router exclusively for the Auth microservice
func SetupRouter(
	cfg *config.Config,
	dbInstance *database.DBInstance,
	jwtService *jwt.JWTService,
	rdb *redis.Client,
) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(middleware.CORSMiddleware())
	router.Use(func(c *gin.Context) {
		c.Header("X-Server-Version", AppVersion)
		c.Next()
	})

	authHandler := handlers.NewAuthHandler(dbInstance, jwtService)

	basePath := ""
	if cfg != nil {
		basePath = cfg.GetBasePath()
	}
	baseGroup := router.Group(basePath)

	// Public routes
	baseGroup.GET("/ping", handlers.Ping)
	if basePath != "" {
		router.GET("/ping", handlers.Ping)
	} else {
		router.GET("/api/ping", handlers.Ping)
	}

	registerAuthRoutes := func(g *gin.RouterGroup) {
		authGroup := g.Group("/auth")
		{
			// Public Auth
			authGroup.POST("/login", middleware.LoginRateLimiter(rdb, cfg), authHandler.Login)
			authGroup.POST("/refresh", authHandler.RefreshToken)

			// Protected Auth
			protected := authGroup.Group("")
			protected.Use(middleware.AuthMiddleware(jwtService))
			{
				protected.GET("/me", authHandler.Me)
				protected.PATCH("/me", authHandler.UpdateProfile)
				protected.POST("/change-password", authHandler.ChangePassword)
				protected.DELETE("/me", authHandler.DeleteAccount)
				protected.POST("/logout", authHandler.Logout)
			}
		}
	}

	registerAuthRoutes(baseGroup.Group("/v1"))
	if basePath != "/api" {
		registerAuthRoutes(router.Group("/api/v1"))
	}

	return router
}
