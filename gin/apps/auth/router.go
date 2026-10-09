package main

import (
	"context"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/handlers"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/middleware"
	v1 "logistic_bgs/pkg/proto/v1"
	"logistic_bgs/pkg/services"

	"github.com/gin-gonic/gin"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/encoding/protojson"
)

// SetupRouter initializes the router exclusively for the Auth microservice,
// mounting both standard REST auth endpoints and the grpc-gateway reverse proxy.
func SetupRouter(
	cfg *config.Config,
	dbInstance *database.DBInstance,
	jwtService *jwt.JWTService,
	rdb *redis.Client,
	authGRPCServer *services.AuthGRPCServer,
) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(middleware.CORSMiddleware())
	router.Use(func(c *gin.Context) {
		c.Header("X-Server-Version", AppVersion)
		c.Next()
	})

	authHandler := handlers.NewAuthHandler(dbInstance, jwtService)

	// Configure grpc-gateway ServeMux with snake_case JSON output
	gwMux := runtime.NewServeMux(
		runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.JSONPb{
			MarshalOptions: protojson.MarshalOptions{
				UseProtoNames:   true,
				EmitUnpopulated: true,
			},
			UnmarshalOptions: protojson.UnmarshalOptions{
				DiscardUnknown: true,
			},
		}),
	)

	if authGRPCServer != nil {
		_ = v1.RegisterAuthServiceHandlerServer(context.Background(), gwMux, authGRPCServer)
	}

	basePath := ""
	if cfg != nil {
		basePath = cfg.GetBasePath()
	}
	baseGroup := router.Group(basePath)

	// Public routes
	baseGroup.GET("/ping", handlers.Ping)
	if basePath != "" {
		router.GET("/ping", handlers.Ping)
	}

	registerAuthRoutes := func(g *gin.RouterGroup) {
		authGroup := g.Group("/auth")
		{
			// grpc-gateway Validate route (translates HTTP to v1.AuthService.Validate)
			authGroup.POST("/validate", func(c *gin.Context) {
				req := c.Request.Clone(c.Request.Context())
				req.URL.Path = "/v1/auth/validate"
				gwMux.ServeHTTP(c.Writer, req)
			})

			// Public Auth
			authGroup.POST("/login", middleware.LoginRateLimiter(rdb, cfg), authHandler.Login)
			authGroup.POST("/refresh", authHandler.RefreshToken)

			// Protected Auth (auth.exe uses local RSA PEM verification directly without gRPC overhead)
			protected := authGroup.Group("")
			protected.Use(middleware.AuthLocalMiddleware(jwtService))
			{
				protected.GET("/me", authHandler.Me)
				protected.PATCH("/me", authHandler.UpdateProfile)
				protected.POST("/change-password", authHandler.ChangePassword)
				protected.DELETE("/me", authHandler.DeleteAccount)
				protected.POST("/logout", authHandler.Logout)
			}
		}
	}

	apiV1 := baseGroup.Group("/v1")
	registerAuthRoutes(apiV1)

	// Expose standard gRPC-Gateway protobuf HTTP endpoint (/v1/auth/validate) at root
	// if basePath is configured with a subpath (e.g. /api), ensuring protobuf spec clients resolve directly
	if basePath != "" {
		router.POST("/v1/auth/validate", func(c *gin.Context) {
			req := c.Request.Clone(c.Request.Context())
			req.URL.Path = "/v1/auth/validate"
			gwMux.ServeHTTP(c.Writer, req)
		})
	}

	return router
}
