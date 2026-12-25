package main

import (
	"net/http"
	"net/http/pprof"

	"logistic_bgs/apps/server/handlers"
	"logistic_bgs/apps/server/models"
	"logistic_bgs/apps/server/services"
	"logistic_bgs/pkg/config"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/middleware"
	v1 "logistic_bgs/pkg/proto/v1"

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

	if cfg != nil && len(cfg.TrustedProxies) > 0 {
		_ = router.SetTrustedProxies(cfg.TrustedProxies)
	} else {
		_ = router.SetTrustedProxies([]string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"})
	}

	basePath := ""
	if cfg != nil {
		basePath = cfg.GetBasePath()
	}

	allowMap := buildServerAllowMap(basePath)
	router.Use(middleware.CORSMiddleware(allowMap))
	router.Use(middleware.SanitizeJSONMiddleware(2 << 20))
	router.Use(func(c *gin.Context) {
		c.Header("X-Server-Version", AppVersion)
		c.Next()
	})

	if authClient == nil {
		authClient = services.GetAuthGRPCClient(cfg)
	}

	clientService := services.NewClientService(dbInstance)
	clientHandler := handlers.NewClientHandler(clientService)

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

	chargeNameService := services.NewChargeNameService(dbInstance)
	chargeNameHandler := handlers.NewChargeNameHandler(chargeNameService)

	baseGroup := router.Group(basePath)

	headHandler := func(c *gin.Context) {
		c.Header("Content-Type", "application/json; charset=utf-8")
		c.Status(http.StatusOK)
	}

	// Public ping endpoint (mounted on root and baseGroup, e.g. /api/ping)
	baseGroup.GET("/ping", handlers.Ping)
	baseGroup.HEAD("/ping", headHandler)

	apiV1 := baseGroup.Group("/v1")
	registerV1Routes(apiV1, dbInstance, authClient, clientHandler, activityHandler, quotationHandler, proformaHandler, invoiceHandler, commodityHandler, chargeNameHandler, headHandler)

	// Development profiling with go tool pprof
	if cfg != nil && cfg.AppEnv != "production" {
		registerPprofRoutes(baseGroup.Group("/debug/pprof"))
	}

	return router
}

// buildServerAllowMap builds path to allowed HTTP methods mapping for preflight OPTIONS responses
func buildServerAllowMap(basePath string) map[string]string {
	routes := map[string]string{
		"/ping":                                 "GET, HEAD, OPTIONS",
		"/v1/commodities":                       "GET, HEAD, OPTIONS",
		"/v1/commodities/lookup":                "GET, HEAD, OPTIONS",
		"/v1/charge-names":                      "GET, POST, HEAD, OPTIONS",
		"/v1/charge-names/lookup":               "GET, HEAD, OPTIONS",
		"/v1/charge_names":                      "GET, POST, HEAD, OPTIONS",
		"/v1/charge_names/lookup":               "GET, HEAD, OPTIONS",
		"/v1/clients":                           "GET, POST, HEAD, OPTIONS",
		"/v1/clients/list":                      "GET, HEAD, OPTIONS",
		"/v1/clients/:id":                       "GET, PUT, PATCH, DELETE, HEAD, OPTIONS",
		"/v1/clients/seed-from-excel":           "POST, OPTIONS",
		"/v1/quotations":                        "GET, POST, HEAD, OPTIONS",
		"/v1/quotations/xls-template":           "GET, HEAD, OPTIONS",
		"/v1/quotations/:id":                                     "GET, PUT, PATCH, DELETE, HEAD, OPTIONS",
		"/v1/quotations/:id/routes":                              "GET, POST, HEAD, OPTIONS",
		"/v1/quotations/:id/routes/:route_id":                    "PATCH, PUT, DELETE, OPTIONS",
		"/v1/quotations/:id/routes/:route_id/pricings":           "GET, POST, HEAD, OPTIONS",
		"/v1/quotations/:id/routes/:route_id/pricings/:item_id":  "PATCH, PUT, DELETE, OPTIONS",
		"/v1/quotations/:id/xlxs":               "GET, HEAD, OPTIONS",
		"/v1/quotations/:id/xlsx":               "GET, HEAD, OPTIONS",
		"/v1/quotations/client/:clientId":       "GET, HEAD, OPTIONS",
		"/v1/quotations/xls":                    "POST, PUT, OPTIONS",
		"/v1/quotations/import-pdf":             "POST, OPTIONS",
		"/v1/quotations/import-progress/:jobId": "GET, HEAD, OPTIONS",
		"/v1/quotations/import-jobs":            "GET, HEAD, OPTIONS",
		"/v1/quotations/import-jobs/:jobId":     "DELETE, OPTIONS",
		"/v1/activities":                        "GET, POST, HEAD, OPTIONS",
		"/v1/activities/:id":                    "GET, PUT, PATCH, DELETE, HEAD, OPTIONS",
		"/v1/activities/import":                 "POST, OPTIONS",
		"/v1/proforma/filter-billto":            "GET, HEAD, OPTIONS",
		"/v1/proforma/filter-clients":           "GET, HEAD, OPTIONS",
		"/v1/proforma/generate":                 "GET, POST, HEAD, OPTIONS",
		"/v1/proforma/report":                   "GET, HEAD, OPTIONS",
		"/v1/invoices":                          "GET, POST, HEAD, OPTIONS",
		"/v1/invoices/:id":                      "GET, DELETE, HEAD, OPTIONS",
		"/debug/pprof/":                         "GET, HEAD, OPTIONS",
		"/debug/pprof/cmdline":                  "GET, HEAD, OPTIONS",
		"/debug/pprof/profile":                  "GET, HEAD, OPTIONS",
		"/debug/pprof/symbol":                   "GET, POST, HEAD, OPTIONS",
		"/debug/pprof/trace":                    "GET, HEAD, OPTIONS",
		"/debug/pprof/allocs":                   "GET, HEAD, OPTIONS",
		"/debug/pprof/block":                    "GET, HEAD, OPTIONS",
		"/debug/pprof/goroutine":                "GET, HEAD, OPTIONS",
		"/debug/pprof/heap":                     "GET, HEAD, OPTIONS",
		"/debug/pprof/mutex":                    "GET, HEAD, OPTIONS",
		"/debug/pprof/threadcreate":             "GET, HEAD, OPTIONS",
	}

	allowMap := make(map[string]string, len(routes)*2)
	for path, methods := range routes {
		allowMap[path] = methods
		if basePath != "" {
			allowMap[basePath+path] = methods
		}
	}
	return allowMap
}

// registerV1Routes registers all version 1 business endpoints onto the given router group
func registerV1Routes(
	apiV1 *gin.RouterGroup,
	dbInstance *database.DBInstance,
	authClient v1.AuthServiceClient,
	clientHandler *handlers.ClientHandler,
	activityHandler *handlers.ActivityHandler,
	quotationHandler *handlers.QuotationHandler,
	proformaHandler *handlers.ProformaHandler,
	invoiceHandler *handlers.InvoiceHandler,
	commodityHandler *handlers.CommodityHandler,
	chargeNameHandler *handlers.ChargeNameHandler,
	headHandler gin.HandlerFunc,
) {
	// Protected commodity lookup endpoints for dropdowns
	commodityGroup := apiV1.Group("/commodities")
	commodityGroup.Use(middleware.AuthMiddleware(authClient))
	{
		commodityGroup.GET("", commodityHandler.List)
		commodityGroup.HEAD("", headHandler)
		commodityGroup.GET("/lookup", commodityHandler.List)
		commodityGroup.HEAD("/lookup", headHandler)
	}

	// Protected charge names lookup endpoints for dropdowns
	chargeNamesGroup := apiV1.Group("/charge-names")
	chargeNamesGroup.Use(middleware.AuthMiddleware(authClient))
	{
		chargeNamesGroup.GET("", chargeNameHandler.List)
		chargeNamesGroup.HEAD("", headHandler)
		chargeNamesGroup.GET("/lookup", chargeNameHandler.List)
		chargeNamesGroup.HEAD("/lookup", headHandler)
		chargeNamesGroup.POST("", chargeNameHandler.Create)
	}

	chargeNamesUnderscore := apiV1.Group("/charge_names")
	chargeNamesUnderscore.Use(middleware.AuthMiddleware(authClient))
	{
		chargeNamesUnderscore.GET("", chargeNameHandler.List)
		chargeNamesUnderscore.HEAD("", headHandler)
		chargeNamesUnderscore.GET("/lookup", chargeNameHandler.List)
		chargeNamesUnderscore.HEAD("/lookup", headHandler)
		chargeNamesUnderscore.POST("", chargeNameHandler.Create)
	}
	// Protected client CRUD endpoints
	clientGroup := apiV1.Group("/clients")
	clientGroup.Use(middleware.AuthMiddleware(authClient))
	{
		clientGroup.GET("/list", clientHandler.ListReference)
		clientGroup.HEAD("/list", headHandler)
		clientGroup.GET("", clientHandler.List)
		clientGroup.HEAD("", headHandler)
		clientGroup.GET("/:id", clientHandler.Get)
		clientGroup.HEAD("/:id", headHandler)
		clientGroup.POST("", clientHandler.Create)
		clientGroup.PATCH("/:id", clientHandler.Update)
		clientGroup.PUT("/:id", clientHandler.Update)
		clientGroup.DELETE("/:id", clientHandler.Delete)
		clientGroup.POST("/seed-from-excel", middleware.LimitBody(20<<20), clientHandler.SeedFromExcel)
	}

	// Protected quotation CRUD endpoints
	quotationGroup := apiV1.Group("/quotations")
	quotationGroup.Use(middleware.AuthMiddleware(authClient))
	{
		quotationGroup.GET("", quotationHandler.List)
		quotationGroup.HEAD("", headHandler)
		quotationGroup.GET("/xls-template", quotationHandler.ExportTemplate)
		quotationGroup.HEAD("/xls-template", headHandler)
		quotationGroup.GET("/:id", quotationHandler.Get)
		quotationGroup.HEAD("/:id", headHandler)
		quotationGroup.GET("/:id/xlxs", quotationHandler.ExportExcel)
		quotationGroup.HEAD("/:id/xlxs", headHandler)
		quotationGroup.GET("/:id/xlsx", quotationHandler.ExportExcel)
		quotationGroup.HEAD("/:id/xlsx", headHandler)
		quotationGroup.GET("/client/:clientId", quotationHandler.ListByClient)
		quotationGroup.HEAD("/client/:clientId", headHandler)
		quotationGroup.POST("", quotationHandler.Create)
		quotationGroup.PATCH("/:id", middleware.LimitBody(1<<20), quotationHandler.Update)
		quotationGroup.PUT("/:id", middleware.LimitBody(1<<20), quotationHandler.Update)
		quotationGroup.DELETE("/:id", quotationHandler.Delete)
		quotationGroup.GET("/:id/routes", quotationHandler.ListRoutes)
		quotationGroup.HEAD("/:id/routes", headHandler)
		quotationGroup.POST("/:id/routes", middleware.LimitBody(1<<20), quotationHandler.CreateRoute)
		quotationGroup.PATCH("/:id/routes/:route_id", middleware.LimitBody(1<<20), quotationHandler.UpdateRoute)
		quotationGroup.PUT("/:id/routes/:route_id", middleware.LimitBody(1<<20), quotationHandler.UpdateRoute)
		quotationGroup.DELETE("/:id/routes/:route_id", quotationHandler.DeleteRoute)
		quotationGroup.GET("/:id/routes/:route_id/pricings", quotationHandler.ListPricings)
		quotationGroup.HEAD("/:id/routes/:route_id/pricings", headHandler)
		quotationGroup.POST("/:id/routes/:route_id/pricings", middleware.LimitBody(1<<20), quotationHandler.CreatePricing)
		quotationGroup.PATCH("/:id/routes/:route_id/pricings/:item_id", middleware.LimitBody(1<<20), quotationHandler.UpdatePricing)
		quotationGroup.PUT("/:id/routes/:route_id/pricings/:item_id", middleware.LimitBody(1<<20), quotationHandler.UpdatePricing)
		quotationGroup.DELETE("/:id/routes/:route_id/pricings/:item_id", quotationHandler.DeletePricing)
		quotationGroup.PUT("/xls", middleware.LimitBody(30<<20), quotationHandler.ImportExcel)
		quotationGroup.POST("/xls", middleware.LimitBody(30<<20), quotationHandler.ImportExcel)
		quotationGroup.POST("/import-pdf", middleware.LimitBody(15<<20), quotationHandler.ImportPDF)
		quotationGroup.GET("/import-progress/:jobId", quotationHandler.StreamProgress)
		quotationGroup.HEAD("/import-progress/:jobId", headHandler)
		quotationGroup.GET("/import-jobs", quotationHandler.ListImportJobs)
		quotationGroup.HEAD("/import-jobs", headHandler)
		quotationGroup.DELETE("/import-jobs/:jobId", quotationHandler.DeleteImportJob)
	}

	// Protected activity CRUD and Excel import endpoints
	activityGroup := apiV1.Group("/activities")
	activityGroup.Use(middleware.AuthMiddleware(authClient))
	{
		activityGroup.GET("", activityHandler.List)
		activityGroup.HEAD("", headHandler)
		activityGroup.GET("/:id", activityHandler.Get)
		activityGroup.HEAD("/:id", headHandler)
		activityGroup.POST("", activityHandler.Create)
		activityGroup.PATCH("/:id", activityHandler.Update)
		activityGroup.PUT("/:id", activityHandler.Update)
		activityGroup.DELETE("/:id", activityHandler.Delete)
		activityGroup.POST("/import", middleware.LimitBody(50<<20), activityHandler.Import)
	}

	// Protected proforma invoice generation endpoints
	proformaGroup := apiV1.Group("/proforma")
	proformaGroup.Use(middleware.AuthMiddleware(authClient))
	{
		proformaGroup.GET("/filter-billto", middleware.RequirePermission(dbInstance, models.PermProformaRead), proformaHandler.FilterBillTo)
		proformaGroup.HEAD("/filter-billto", headHandler)
		proformaGroup.GET("/filter-clients", middleware.RequirePermission(dbInstance, models.PermProformaRead), proformaHandler.FilterClients)
		proformaGroup.HEAD("/filter-clients", headHandler)
		proformaGroup.GET("/generate", middleware.RequirePermission(dbInstance, models.PermProformaRead), proformaHandler.Generate)
		proformaGroup.HEAD("/generate", headHandler)
		proformaGroup.POST("/generate", middleware.RequirePermission(dbInstance, models.PermProformaGenerate), proformaHandler.Generate)
		proformaGroup.GET("/report", middleware.RequirePermission(dbInstance, models.PermProformaRead), proformaHandler.Report)
		proformaGroup.HEAD("/report", headHandler)
	}

	// Protected invoice management endpoints
	invoiceGroup := apiV1.Group("/invoices")
	invoiceGroup.Use(middleware.AuthMiddleware(authClient))
	{
		invoiceGroup.GET("", middleware.RequirePermission(dbInstance, models.PermInvoiceRead), invoiceHandler.List)
		invoiceGroup.HEAD("", headHandler)
		invoiceGroup.GET("/:id", middleware.RequirePermission(dbInstance, models.PermInvoiceRead), invoiceHandler.Get)
		invoiceGroup.HEAD("/:id", headHandler)
		invoiceGroup.POST("", middleware.RequirePermission(dbInstance, models.PermInvoiceWrite), invoiceHandler.Create)
		invoiceGroup.DELETE("/:id", middleware.RequirePermission(dbInstance, models.PermInvoiceDelete), invoiceHandler.Delete)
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
