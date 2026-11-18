package e2e

import (
	"context"
	"net/http/pprof"

	"logistic_bgs/pkg/auth"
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

// SetupRouter initializes and configures the Gin engine for E2E testing
func SetupRouter(
	cfg *config.Config,
	dbInstance *database.DBInstance,
	jwtService *jwt.JWTService,
	rdb *redis.Client,
) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(middleware.CORSMiddleware())

	authHandler := auth.NewAuthHandler(dbInstance, jwtService)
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
	invoiceService := services.NewInvoiceService(dbInstance, proformaService)
	invoiceHandler := handlers.NewInvoiceHandler(invoiceService)

	basePath := ""
	if cfg != nil {
		basePath = cfg.GetBasePath()
	}
	baseGroup := router.Group(basePath)

	// Public ping endpoint (mounted on root and baseGroup, e.g. /api/ping)
	baseGroup.GET("/ping", handlers.Ping)

	apiV1 := baseGroup.Group("/v1")
	registerV1Routes(apiV1, cfg, dbInstance, jwtService, rdb, authHandler, clientHandler, rbacHandler, userHandler, activityHandler, quotationHandler, proformaHandler, invoiceHandler)

	// Development profiling with go tool pprof
	if cfg != nil && cfg.AppEnv != "production" {
		registerPprofRoutes(baseGroup.Group("/debug/pprof"))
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
	authHandler *auth.AuthHandler,
	clientHandler *handlers.ClientHandler,
	rbacHandler *handlers.RBACHandler,
	userHandler *handlers.UserHandler,
	activityHandler *handlers.ActivityHandler,
	quotationHandler *handlers.QuotationHandler,
	proformaHandler *handlers.ProformaHandler,
	invoiceHandler *handlers.InvoiceHandler,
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
	authClient := services.NewInProcessAuthClient(authGRPCServer)

	authGroup := apiV1.Group("/auth")
	{
		authGroup.POST("/validate", func(c *gin.Context) {
			req := c.Request.Clone(c.Request.Context())
			req.URL.Path = "/v1/auth/validate"
			gwMux.ServeHTTP(c.Writer, req)
		})
		authGroup.POST("/login", middleware.LoginRateLimiter(rdb, cfg), authHandler.Login)
		authGroup.POST("/refresh", authHandler.RefreshToken)

		protectedAuth := authGroup.Group("")
		protectedAuth.Use(middleware.AuthMiddleware())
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
	clientGroup.Use(middleware.AuthMiddleware(authClient))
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
	quotationGroup.Use(middleware.AuthMiddleware(authClient))
	{
		quotationGroup.GET("", middleware.RequirePermission(dbInstance, models.PermQuotationRead), quotationHandler.List)
		quotationGroup.GET("/xls-template", middleware.RequirePermission(dbInstance, models.PermQuotationRead), quotationHandler.ExportTemplate)
		quotationGroup.GET("/:id", middleware.RequirePermission(dbInstance, models.PermQuotationRead), quotationHandler.Get)
		quotationGroup.GET("/:id/xlxs", middleware.RequirePermission(dbInstance, models.PermQuotationRead), quotationHandler.ExportExcel)
		quotationGroup.GET("/:id/xlsx", middleware.RequirePermission(dbInstance, models.PermQuotationRead), quotationHandler.ExportExcel)
		quotationGroup.GET("/client/:clientId", middleware.RequirePermission(dbInstance, models.PermQuotationRead), quotationHandler.ListByClient)
		quotationGroup.POST("", middleware.RequirePermission(dbInstance, models.PermQuotationWrite), quotationHandler.Create)
		quotationGroup.PATCH("/:id", middleware.RequirePermission(dbInstance, models.PermQuotationWrite), quotationHandler.Update)
		quotationGroup.PUT("/:id", middleware.RequirePermission(dbInstance, models.PermQuotationWrite), quotationHandler.Update)
		quotationGroup.DELETE("/:id", middleware.RequirePermission(dbInstance, models.PermQuotationDelete), quotationHandler.Delete)
		quotationGroup.PUT("/xls", middleware.RequirePermission(dbInstance, models.PermQuotationImport), quotationHandler.ImportExcel)
		quotationGroup.POST("/xls", middleware.RequirePermission(dbInstance, models.PermQuotationImport), quotationHandler.ImportExcel)
		quotationGroup.POST("/import-pdf", middleware.RequirePermission(dbInstance, models.PermQuotationImport), quotationHandler.ImportPDF)
		quotationGroup.GET("/import-progress/:jobId", quotationHandler.StreamProgress)
		quotationGroup.GET("/import-jobs", middleware.RequirePermission(dbInstance, models.PermQuotationImport), quotationHandler.ListImportJobs)
		quotationGroup.DELETE("/import-jobs/:jobId", middleware.RequirePermission(dbInstance, models.PermQuotationImport), quotationHandler.DeleteImportJob)
	}

	// Protected activity CRUD and Excel import endpoints with granular RBAC permissions
	activityGroup := apiV1.Group("/activities")
	activityGroup.Use(middleware.AuthMiddleware(authClient))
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
	proformaGroup.Use(middleware.AuthMiddleware(authClient))
	{
		proformaGroup.GET("/filter-billto", middleware.RequirePermission(dbInstance, models.PermProformaRead), proformaHandler.FilterBillTo)
		proformaGroup.GET("/filter-clients", middleware.RequirePermission(dbInstance, models.PermProformaRead), proformaHandler.FilterClients)
		proformaGroup.GET("/generate", middleware.RequirePermission(dbInstance, models.PermProformaRead), proformaHandler.Generate)
		proformaGroup.POST("/generate", middleware.RequirePermission(dbInstance, models.PermProformaGenerate), proformaHandler.Generate)
		proformaGroup.GET("/report", middleware.RequirePermission(dbInstance, models.PermProformaRead), proformaHandler.Report)
	}

	// Protected invoice management endpoints with granular RBAC permissions
	invoiceGroup := apiV1.Group("/invoices")
	invoiceGroup.Use(middleware.AuthMiddleware(authClient))
	{
		invoiceGroup.GET("", middleware.RequirePermission(dbInstance, models.PermInvoiceRead), invoiceHandler.List)
		invoiceGroup.GET("/:id", middleware.RequirePermission(dbInstance, models.PermInvoiceRead), invoiceHandler.Get)
		invoiceGroup.POST("", middleware.RequirePermission(dbInstance, models.PermInvoiceWrite), invoiceHandler.Create)
		invoiceGroup.DELETE("/:id", middleware.RequirePermission(dbInstance, models.PermInvoiceDelete), invoiceHandler.Delete)
	}

	// Protected User CRUD endpoints with granular RBAC permissions
	userGroup := apiV1.Group("/users")
	userGroup.Use(middleware.AuthMiddleware(authClient))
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
	rolePermGroup.Use(middleware.AuthMiddleware(authClient))
	{
		rolePermGroup.GET("", middleware.RequirePermission(dbInstance, models.PermUserLoginRead), rbacHandler.ListRolePermissions)
		rolePermGroup.POST("", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), rbacHandler.AssignRolePermission)
		rolePermGroup.POST("/sync", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), rbacHandler.SyncRolePermissions)
		rolePermGroup.DELETE("/:role_id/:permission_id", middleware.RequirePermission(dbInstance, models.PermUserLoginDelete), rbacHandler.DeleteRolePermission)
	}

	// Protected RBAC: User Roles CRUD
	userRoleGroup := apiV1.Group("/user-roles")
	userRoleGroup.Use(middleware.AuthMiddleware(authClient))
	{
		userRoleGroup.GET("", middleware.RequirePermission(dbInstance, models.PermUserLoginRead), rbacHandler.ListUserRoles)
		userRoleGroup.POST("", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), rbacHandler.AssignUserRole)
		userRoleGroup.POST("/sync", middleware.RequirePermission(dbInstance, models.PermUserLoginWrite), rbacHandler.SyncUserRoles)
		userRoleGroup.DELETE("/:user_id/:role_id", middleware.RequirePermission(dbInstance, models.PermUserLoginDelete), rbacHandler.DeleteUserRole)
	}

	// Protected RBAC: Roles and Permissions endpoints
	rbacLookup := apiV1.Group("")
	rbacLookup.Use(middleware.AuthMiddleware(authClient))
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
