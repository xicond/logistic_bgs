package main

import (
	"context"
	"net/http/pprof"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/handlers"
	"logistic_bgs/pkg/jwt"
	"logistic_bgs/pkg/middleware"
	"logistic_bgs/pkg/models"
	v1 "logistic_bgs/pkg/proto/v1"
	"logistic_bgs/pkg/services"

	"github.com/gin-gonic/gin"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/encoding/protojson"
)

// SetupRouter initializes and configures the Gin engine and all routing definitions for apps/server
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

	clientService := services.NewClientService(dbInstance)
	clientHandler := handlers.NewClientHandler(clientService)

	rbacService := services.NewRBACService(dbInstance)
	rbacHandler := handlers.NewRBACHandler(rbacService)

	userService := services.NewUserService(dbInstance)
	userHandler := handlers.NewUserHandler(userService)

	activityService := services.NewActivityService(dbInstance)
	activityHandler := handlers.NewActivityHandler(activityService)

	quotationService := services.NewQuotationService(dbInstance)
	quotationHandler := handlers.NewQuotationHandler(quotationService)

	proformaService := services.NewProformaService(dbInstance)
	proformaHandler := handlers.NewProformaHandler(proformaService)

	basePath := ""
	if cfg != nil {
		basePath = cfg.GetBasePath()
	}
	baseGroup := router.Group(basePath)

	// Public ping endpoint (mounted under baseGroup, e.g. /api/ping or /ping)
	baseGroup.GET("/ping", handlers.Ping)
	if basePath != "" {
		router.GET("/ping", handlers.Ping)
	} else {
		router.GET("/api/ping", handlers.Ping)
	}

	apiV1 := baseGroup.Group("/v1")
	registerV1Routes(apiV1, cfg, dbInstance, jwtService, rdb, authHandler, clientHandler, rbacHandler, userHandler, activityHandler, quotationHandler, proformaHandler)

	// Fallback alias: If basePath is not "/api" (e.g. basePath == ""), also mount /api/v1
	// so callers or test cases expecting /api/v1 continue resolving cleanly
	if basePath != "/api" {
		registerV1Routes(router.Group("/api/v1"), cfg, dbInstance, jwtService, rdb, authHandler, clientHandler, rbacHandler, userHandler, activityHandler, quotationHandler, proformaHandler)
	}

	// Development profiling with go tool pprof
	if cfg != nil && cfg.AppEnv != "production" {
		registerPprofRoutes(baseGroup.Group("/debug/pprof"))
		if basePath != "" {
			registerPprofRoutes(router.Group("/debug/pprof"))
		}
	}

	return router
}

// registerV1Routes registers all version 1 endpoints onto the given router group
func registerV1Routes(
	apiV1 *gin.RouterGroup,
	cfg *config.Config,
	dbInstance *database.DBInstance,
	jwtService *jwt.JWTService,
	rdb *redis.Client,
	authHandler *handlers.AuthHandler,
	clientHandler *handlers.ClientHandler,
	rbacHandler *handlers.RBACHandler,
	userHandler *handlers.UserHandler,
	activityHandler *handlers.ActivityHandler,
	quotationHandler *handlers.QuotationHandler,
	proformaHandler *handlers.ProformaHandler,
) {
	// gRPC-Gateway ServeMux for auth token validation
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
	authGRPCServer := services.NewAuthGRPCServer(dbInstance, jwtService, rdb)
	_ = v1.RegisterAuthServiceHandlerServer(context.Background(), gwMux, authGRPCServer)

	authGroup := apiV1.Group("/auth")
	{
		// Public endpoints
		authGroup.POST("/validate", func(c *gin.Context) {
			req := c.Request.Clone(c.Request.Context())
			req.URL.Path = "/v1/auth/validate"
			gwMux.ServeHTTP(c.Writer, req)
		})
		authGroup.POST("/login", middleware.LoginRateLimiter(rdb, cfg), authHandler.Login)
		authGroup.POST("/refresh", authHandler.RefreshToken)

		// Protected auth endpoints requiring valid RS256 Bearer JWT
		protectedAuth := authGroup.Group("")
		protectedAuth.Use(middleware.AuthMiddleware(jwtService))
		{
			protectedAuth.GET("/me", authHandler.Me)
			protectedAuth.PATCH("/me", authHandler.UpdateProfile)
			protectedAuth.POST("/change-password", authHandler.ChangePassword)
			protectedAuth.DELETE("/me", authHandler.DeleteAccount)
			protectedAuth.POST("/logout", authHandler.Logout)
		}
	}

	// Protected client CRUD endpoints with granular RBAC permissions
	clientGroup := apiV1.Group("/clients")
	clientGroup.Use(middleware.AuthMiddleware(jwtService))
	{
		clientGroup.GET("", middleware.RequirePermission(dbInstance, models.PermClientRead), clientHandler.List)
		clientGroup.GET("/:id", middleware.RequirePermission(dbInstance, models.PermClientRead), clientHandler.Get)
		clientGroup.POST("", middleware.RequirePermission(dbInstance, models.PermClientWrite), clientHandler.Create)
		clientGroup.PATCH("/:id", middleware.RequirePermission(dbInstance, models.PermClientWrite), clientHandler.Update)
		clientGroup.PUT("/:id", middleware.RequirePermission(dbInstance, models.PermClientWrite), clientHandler.Update)
		clientGroup.DELETE("/:id", middleware.RequirePermission(dbInstance, models.PermClientDelete), clientHandler.Delete)
		clientGroup.POST("/seed-from-excel", middleware.RequirePermission(dbInstance, models.PermClientWrite), clientHandler.SeedFromExcel)
	}

	// Protected quotation CRUD endpoints with granular RBAC permissions
	quotationGroup := apiV1.Group("/quotations")
	quotationGroup.Use(middleware.AuthMiddleware(jwtService))
	{
		quotationGroup.GET("", middleware.RequirePermission(dbInstance, models.PermQuotationRead), quotationHandler.List)
		quotationGroup.GET("/:id", middleware.RequirePermission(dbInstance, models.PermQuotationRead), quotationHandler.Get)
		quotationGroup.GET("/client/:clientId", middleware.RequirePermission(dbInstance, models.PermQuotationRead), quotationHandler.ListByClient)
		quotationGroup.POST("", middleware.RequirePermission(dbInstance, models.PermQuotationWrite), quotationHandler.Create)
		quotationGroup.PATCH("/:id", middleware.RequirePermission(dbInstance, models.PermQuotationWrite), quotationHandler.Update)
		quotationGroup.PUT("/:id", middleware.RequirePermission(dbInstance, models.PermQuotationWrite), quotationHandler.Update)
		quotationGroup.DELETE("/:id", middleware.RequirePermission(dbInstance, models.PermQuotationDelete), quotationHandler.Delete)
		quotationGroup.POST("/import-pdf", middleware.RequirePermission(dbInstance, models.PermQuotationImport), quotationHandler.ImportPDF)
		quotationGroup.GET("/import-progress/:jobId", quotationHandler.StreamProgress)
		quotationGroup.GET("/import-jobs", middleware.RequirePermission(dbInstance, models.PermQuotationImport), quotationHandler.ListImportJobs)
		quotationGroup.DELETE("/import-jobs/:jobId", middleware.RequirePermission(dbInstance, models.PermQuotationImport), quotationHandler.DeleteImportJob)
	}

	// Protected activity CRUD and Excel import endpoints with granular RBAC permissions
	activityGroup := apiV1.Group("/activities")
	activityGroup.Use(middleware.AuthMiddleware(jwtService))
	{
		activityGroup.GET("", middleware.RequirePermission(dbInstance, models.PermActivityRead), activityHandler.List)
		activityGroup.GET("/:id", middleware.RequirePermission(dbInstance, models.PermActivityRead), activityHandler.Get)
		activityGroup.POST("", middleware.RequirePermission(dbInstance, models.PermActivityWrite), activityHandler.Create)
		activityGroup.PATCH("/:id", middleware.RequirePermission(dbInstance, models.PermActivityWrite), activityHandler.Update)
		activityGroup.PUT("/:id", middleware.RequirePermission(dbInstance, models.PermActivityWrite), activityHandler.Update)
		activityGroup.DELETE("/:id", middleware.RequirePermission(dbInstance, models.PermActivityDelete), activityHandler.Delete)
		activityGroup.POST("/import", middleware.RequirePermission(dbInstance, models.PermActivityWrite), activityHandler.Import)
	}

	// Protected proforma invoice generation endpoints with granular RBAC permissions
	proformaGroup := apiV1.Group("/proforma")
	proformaGroup.Use(middleware.AuthMiddleware(jwtService))
	{
		proformaGroup.GET("/generate", middleware.RequirePermission(dbInstance, models.PermProformaRead), proformaHandler.Generate)
		proformaGroup.POST("/generate", middleware.RequirePermission(dbInstance, models.PermProformaGenerate), proformaHandler.Generate)
	}

	// Protected User CRUD endpoints with granular RBAC permissions
	userGroup := apiV1.Group("/users")
	userGroup.Use(middleware.AuthMiddleware(jwtService))
	{
		userGroup.GET("", middleware.RequirePermission(dbInstance, models.PermUserLoginRead), userHandler.List)
		userGroup.GET("/:id", middleware.RequirePermission(dbInstance, models.PermUserLoginRead), userHandler.Get)
		userGroup.POST("", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), userHandler.Create)
		userGroup.PATCH("/:id", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), userHandler.Update)
		userGroup.PUT("/:id", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), userHandler.Update)
		userGroup.DELETE("/:id", middleware.RequirePermission(dbInstance, models.PermUserLoginDelete), userHandler.Delete)
		userGroup.POST("/:id/roles", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), userHandler.AssignRoles)
	}

	// Protected RBAC: Role Permissions CRUD
	rolePermGroup := apiV1.Group("/role-permissions")
	rolePermGroup.Use(middleware.AuthMiddleware(jwtService))
	{
		rolePermGroup.GET("", middleware.RequirePermission(dbInstance, models.PermUserLoginRead), rbacHandler.ListRolePermissions)
		rolePermGroup.POST("", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), rbacHandler.AssignRolePermission)
		rolePermGroup.POST("/sync", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), rbacHandler.SyncRolePermissions)
		rolePermGroup.DELETE("/:role_id/:permission_id", middleware.RequirePermission(dbInstance, models.PermUserLoginDelete), rbacHandler.DeleteRolePermission)
	}

	// Protected RBAC: User Roles CRUD
	userRoleGroup := apiV1.Group("/user-roles")
	userRoleGroup.Use(middleware.AuthMiddleware(jwtService))
	{
		userRoleGroup.GET("", middleware.RequirePermission(dbInstance, models.PermUserLoginRead), rbacHandler.ListUserRoles)
		userRoleGroup.POST("", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), rbacHandler.AssignUserRole)
		userRoleGroup.POST("/sync", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), rbacHandler.SyncUserRoles)
		userRoleGroup.DELETE("/:user_id/:role_id", middleware.RequirePermission(dbInstance, models.PermUserLoginDelete), rbacHandler.DeleteUserRole)
	}

	// Protected RBAC: Roles and Permissions endpoints
	rbacLookup := apiV1.Group("")
	rbacLookup.Use(middleware.AuthMiddleware(jwtService))
	{
		rbacLookup.GET("/roles", middleware.RequirePermission(dbInstance, models.PermUserLoginRead), rbacHandler.ListRoles)
		rbacLookup.POST("/roles", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), rbacHandler.CreateRole)
		rbacLookup.PUT("/roles/:id", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), rbacHandler.UpdateRole)
		rbacLookup.DELETE("/roles/:id", middleware.RequirePermission(dbInstance, models.PermUserLoginDelete), rbacHandler.DeleteRole)
		rbacLookup.GET("/permissions", middleware.RequirePermission(dbInstance, models.PermUserLoginRead), rbacHandler.ListPermissions)
	}
}

func registerPprofRoutes(pprofGroup *gin.RouterGroup) {
	pprofGroup.GET("/", gin.WrapF(pprof.Index))
	pprofGroup.GET("/cmdline", gin.WrapF(pprof.Cmdline))
	pprofGroup.GET("/profile", gin.WrapF(pprof.Profile))
	pprofGroup.POST("/symbol", gin.WrapF(pprof.Symbol))
	pprofGroup.GET("/symbol", gin.WrapF(pprof.Symbol))
	pprofGroup.GET("/trace", gin.WrapF(pprof.Trace))
	pprofGroup.GET("/allocs", gin.WrapH(pprof.Handler("allocs")))
	pprofGroup.GET("/block", gin.WrapH(pprof.Handler("block")))
	pprofGroup.GET("/goroutine", gin.WrapH(pprof.Handler("goroutine")))
	pprofGroup.GET("/heap", gin.WrapH(pprof.Handler("heap")))
	pprofGroup.GET("/mutex", gin.WrapH(pprof.Handler("mutex")))
	pprofGroup.GET("/threadcreate", gin.WrapH(pprof.Handler("threadcreate")))
}
