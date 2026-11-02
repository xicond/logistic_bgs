package main

import (
	"context"

	"logistic_bgs/pkg/auth"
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
// mounting standard REST auth endpoints, User & RBAC administration endpoints,
// and the grpc-gateway reverse proxy.
func SetupRouter(
	cfg *config.Config,
	dbInstance *database.DBInstance,
	jwtService *jwt.JWTService,
	rdb *redis.Client,
	authGRPCServer *auth.AuthGRPCServer,
) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(middleware.CORSMiddleware())
	router.Use(func(c *gin.Context) {
		c.Header("X-Server-Version", AppVersion)
		c.Next()
	})

	authHandler := auth.NewAuthHandler(dbInstance, jwtService)
	userService := services.NewUserService(dbInstance)
	userHandler := handlers.NewUserHandler(userService)
	rbacService := services.NewRBACService(dbInstance)
	rbacHandler := handlers.NewRBACHandler(rbacService)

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
	pingHandler := func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "service": "auth"})
	}
	baseGroup.GET("/ping", pingHandler)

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

			// Protected Auth (validated via API Gateway header X-User-Id / X-User-Role)
			protected := authGroup.Group("")
			protected.Use(middleware.AuthMiddleware())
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

	// Protected User CRUD endpoints
	userGroup := apiV1.Group("/users")
	userGroup.Use(middleware.AuthMiddleware())
	{
		userGroup.GET("", userHandler.List)
		userGroup.GET("/:id", userHandler.Get)
		userGroup.POST("", userHandler.Create)
		userGroup.PATCH("/:id", userHandler.Update)
		userGroup.PUT("/:id", userHandler.Update)
		userGroup.DELETE("/:id", userHandler.Delete)
		userGroup.POST("/:id/roles", userHandler.AssignRoles)
	}

	// Protected RBAC: Role Permissions CRUD
	rolePermGroup := apiV1.Group("/role-permissions")
	rolePermGroup.Use(middleware.AuthMiddleware())
	{
		rolePermGroup.GET("", rbacHandler.ListRolePermissions)
		rolePermGroup.POST("", rbacHandler.AssignRolePermission)
		rolePermGroup.POST("/sync", rbacHandler.SyncRolePermissions)
		rolePermGroup.DELETE("/:role_id/:permission_id", rbacHandler.DeleteRolePermission)
	}

	// Protected RBAC: User Roles CRUD
	userRoleGroup := apiV1.Group("/user-roles")
	userRoleGroup.Use(middleware.AuthMiddleware())
	{
		userRoleGroup.GET("", rbacHandler.ListUserRoles)
		userRoleGroup.POST("", rbacHandler.AssignUserRole)
		userRoleGroup.POST("/sync", rbacHandler.SyncUserRoles)
		userRoleGroup.DELETE("/:user_id/:role_id", rbacHandler.DeleteUserRole)
	}

	// Protected RBAC: Roles and Permissions endpoints
	rbacLookup := apiV1.Group("")
	rbacLookup.Use(middleware.AuthMiddleware())
	{
		rbacLookup.GET("/roles", rbacHandler.ListRoles)
		rbacLookup.POST("/roles", rbacHandler.CreateRole)
		rbacLookup.PUT("/roles/:id", rbacHandler.UpdateRole)
		rbacLookup.DELETE("/roles/:id", rbacHandler.DeleteRole)
		rbacLookup.GET("/permissions", rbacHandler.ListPermissions)
	}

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
