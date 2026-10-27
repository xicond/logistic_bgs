package main

import (
	"net/http/pprof"

	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/handlers"
	"logistic_bgs/pkg/middleware"
	"logistic_bgs/pkg/models"
	v1 "logistic_bgs/pkg/proto/v1"
	"logistic_bgs/pkg/services"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// SetupRouter initializes and configures the Gin engine and all routing definitions for apps/server.
// Auth routing has been decoupled to apps/auth, and protected endpoints authenticate via the singleton gRPC authClient.
func SetupRouter(
	cfg *config.Config,
	dbInstance *database.DBInstance,
	authClient v1.AuthServiceClient,
	rdb *redis.Client,
) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(middleware.CORSMiddleware())
	router.Use(func(c *gin.Context) {
		c.Header("X-Server-Version", AppVersion)
		c.Next()
	})

	if authClient == nil {
		authClient = services.GetAuthGRPCClient(cfg)
	}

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

	commodityService := services.NewCommodityService(dbInstance)
	commodityHandler := handlers.NewCommodityHandler(commodityService)

	basePath := ""
	if cfg != nil {
		basePath = cfg.GetBasePath()
	}
	baseGroup := router.Group(basePath)

	// Public ping endpoint (mounted on root and baseGroup, e.g. /api/ping)
	baseGroup.GET("/ping", handlers.Ping)

	apiV1 := baseGroup.Group("/v1")
	registerV1Routes(apiV1, dbInstance, authClient, clientHandler, rbacHandler, userHandler, activityHandler, quotationHandler, proformaHandler, invoiceHandler, commodityHandler)

	// Development profiling with go tool pprof
	if cfg != nil && cfg.AppEnv != "production" {
		registerPprofRoutes(baseGroup.Group("/debug/pprof"))
	}

	return router
}

// registerV1Routes registers all version 1 business endpoints onto the given router group
func registerV1Routes(
	apiV1 *gin.RouterGroup,
	dbInstance *database.DBInstance,
	authClient v1.AuthServiceClient,
	clientHandler *handlers.ClientHandler,
	rbacHandler *handlers.RBACHandler,
	userHandler *handlers.UserHandler,
	activityHandler *handlers.ActivityHandler,
	quotationHandler *handlers.QuotationHandler,
	proformaHandler *handlers.ProformaHandler,
	invoiceHandler *handlers.InvoiceHandler,
	commodityHandler *handlers.CommodityHandler,
) {
	// Protected commodity lookup endpoints for dropdowns
	commodityGroup := apiV1.Group("/commodities")
	commodityGroup.Use(middleware.AuthMiddleware(authClient))
	{
		commodityGroup.GET("", commodityHandler.List)
		commodityGroup.GET("/lookup", commodityHandler.List)
	}
	// Protected client CRUD endpoints
	clientGroup := apiV1.Group("/clients")
	clientGroup.Use(middleware.AuthMiddleware(authClient))
	{
		clientGroup.GET("", clientHandler.List)
		clientGroup.GET("/:id", clientHandler.Get)
		clientGroup.POST("", clientHandler.Create)
		clientGroup.PATCH("/:id", clientHandler.Update)
		clientGroup.PUT("/:id", clientHandler.Update)
		clientGroup.DELETE("/:id", clientHandler.Delete)
		clientGroup.POST("/seed-from-excel", clientHandler.SeedFromExcel)
	}

	// Protected quotation CRUD endpoints
	quotationGroup := apiV1.Group("/quotations")
	quotationGroup.Use(middleware.AuthMiddleware(authClient))
	{
		quotationGroup.GET("", quotationHandler.List)
		quotationGroup.GET("/xls-template", quotationHandler.ExportTemplate)
		quotationGroup.GET("/:id", quotationHandler.Get)
		quotationGroup.GET("/:id/xlxs", quotationHandler.ExportExcel)
		quotationGroup.GET("/:id/xlsx", quotationHandler.ExportExcel)
		quotationGroup.GET("/client/:clientId", quotationHandler.ListByClient)
		quotationGroup.POST("", quotationHandler.Create)
		quotationGroup.PATCH("/:id", quotationHandler.Update)
		quotationGroup.PUT("/:id", quotationHandler.Update)
		quotationGroup.DELETE("/:id", quotationHandler.Delete)
		quotationGroup.PUT("/xls", quotationHandler.ImportExcel)
		quotationGroup.POST("/xls", quotationHandler.ImportExcel)
		quotationGroup.POST("/import-pdf", quotationHandler.ImportPDF)
		quotationGroup.GET("/import-progress/:jobId", quotationHandler.StreamProgress)
		quotationGroup.GET("/import-jobs", quotationHandler.ListImportJobs)
		quotationGroup.DELETE("/import-jobs/:jobId", quotationHandler.DeleteImportJob)
	}

	// Protected activity CRUD and Excel import endpoints
	activityGroup := apiV1.Group("/activities")
	activityGroup.Use(middleware.AuthMiddleware(authClient))
	{
		activityGroup.GET("", activityHandler.List)
		activityGroup.GET("/:id", activityHandler.Get)
		activityGroup.POST("", activityHandler.Create)
		activityGroup.PATCH("/:id", activityHandler.Update)
		activityGroup.PUT("/:id", activityHandler.Update)
		activityGroup.DELETE("/:id", activityHandler.Delete)
		activityGroup.POST("/import", activityHandler.Import)
	}

	// Protected proforma invoice generation endpoints
	proformaGroup := apiV1.Group("/proforma")
	proformaGroup.Use(middleware.AuthMiddleware(authClient))
	{
		proformaGroup.GET("/generate", middleware.RequirePermission(dbInstance, models.PermProformaRead), proformaHandler.Generate)
		proformaGroup.POST("/generate", middleware.RequirePermission(dbInstance, models.PermProformaGenerate), proformaHandler.Generate)
		proformaGroup.GET("/report", middleware.RequirePermission(dbInstance, models.PermProformaRead), proformaHandler.Report)
	}

	// Protected invoice management endpoints
	invoiceGroup := apiV1.Group("/invoices")
	invoiceGroup.Use(middleware.AuthMiddleware(authClient))
	{
		invoiceGroup.GET("", middleware.RequirePermission(dbInstance, models.PermInvoiceRead), invoiceHandler.List)
		invoiceGroup.GET("/:id", middleware.RequirePermission(dbInstance, models.PermInvoiceRead), invoiceHandler.Get)
		invoiceGroup.POST("", middleware.RequirePermission(dbInstance, models.PermInvoiceWrite), invoiceHandler.Create)
		invoiceGroup.DELETE("/:id", middleware.RequirePermission(dbInstance, models.PermInvoiceDelete), invoiceHandler.Delete)
	}

	// Protected User CRUD endpoints
	userGroup := apiV1.Group("/users")
	userGroup.Use(middleware.AuthMiddleware(authClient))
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
	rolePermGroup.Use(middleware.AuthMiddleware(authClient))
	{
		rolePermGroup.GET("", rbacHandler.ListRolePermissions)
		rolePermGroup.POST("", rbacHandler.AssignRolePermission)
		rolePermGroup.POST("/sync", rbacHandler.SyncRolePermissions)
		rolePermGroup.DELETE("/:role_id/:permission_id", rbacHandler.DeleteRolePermission)
	}

	// Protected RBAC: User Roles CRUD
	userRoleGroup := apiV1.Group("/user-roles")
	userRoleGroup.Use(middleware.AuthMiddleware(authClient))
	{
		userRoleGroup.GET("", rbacHandler.ListUserRoles)
		userRoleGroup.POST("", rbacHandler.AssignUserRole)
		userRoleGroup.POST("/sync", rbacHandler.SyncUserRoles)
		userRoleGroup.DELETE("/:user_id/:role_id", rbacHandler.DeleteUserRole)
	}

	// Protected RBAC: Roles and Permissions endpoints
	rbacLookup := apiV1.Group("")
	rbacLookup.Use(middleware.AuthMiddleware(authClient))
	{
		rbacLookup.GET("/roles", rbacHandler.ListRoles)
		rbacLookup.POST("/roles", rbacHandler.CreateRole)
		rbacLookup.PUT("/roles/:id", rbacHandler.UpdateRole)
		rbacLookup.DELETE("/roles/:id", rbacHandler.DeleteRole)
		rbacLookup.GET("/permissions", rbacHandler.ListPermissions)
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
