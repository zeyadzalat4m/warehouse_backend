package app

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	accountshandler "github.com/manufacturing-erp/backend/internal/accounts/handler"
	accountsrepo "github.com/manufacturing-erp/backend/internal/accounts/repository"
	accountsroutes "github.com/manufacturing-erp/backend/internal/accounts/routes"
	accountssvc "github.com/manufacturing-erp/backend/internal/accounts/service"
	approvalsHandler "github.com/manufacturing-erp/backend/internal/approvals/handler"
	approvalsRepo "github.com/manufacturing-erp/backend/internal/approvals/repository"
	approvalsRoutes "github.com/manufacturing-erp/backend/internal/approvals/routes"
	approvalsSvc "github.com/manufacturing-erp/backend/internal/approvals/service"
	auditrepo "github.com/manufacturing-erp/backend/internal/audit/repository"
	auditsvc "github.com/manufacturing-erp/backend/internal/audit/service"
	authhandler "github.com/manufacturing-erp/backend/internal/auth/handler"
	authmiddleware "github.com/manufacturing-erp/backend/internal/auth/middleware"
	authrepo "github.com/manufacturing-erp/backend/internal/auth/repository"
	authroutes "github.com/manufacturing-erp/backend/internal/auth/routes"
	authsvc "github.com/manufacturing-erp/backend/internal/auth/service"
	customershandler "github.com/manufacturing-erp/backend/internal/customers/handler"
	customersrepo "github.com/manufacturing-erp/backend/internal/customers/repository"
	customersroutes "github.com/manufacturing-erp/backend/internal/customers/routes"
	customerssvc "github.com/manufacturing-erp/backend/internal/customers/service"
	dashboardhandler "github.com/manufacturing-erp/backend/internal/dashboard/handler"
	dashboardroutes "github.com/manufacturing-erp/backend/internal/dashboard/routes"
	dashboardsvc "github.com/manufacturing-erp/backend/internal/dashboard/service"
	inventoryhandler "github.com/manufacturing-erp/backend/internal/inventory/handler"
	inventoryrepo "github.com/manufacturing-erp/backend/internal/inventory/repository"
	inventoryroutes "github.com/manufacturing-erp/backend/internal/inventory/routes"
	inventorysvc "github.com/manufacturing-erp/backend/internal/inventory/service"
	notificationshandler "github.com/manufacturing-erp/backend/internal/notifications/handler"
	notificationsroutes "github.com/manufacturing-erp/backend/internal/notifications/routes"
	notificationssvc "github.com/manufacturing-erp/backend/internal/notifications/service"
	"github.com/manufacturing-erp/backend/internal/platform/database"
	platformmw "github.com/manufacturing-erp/backend/internal/platform/middleware"
	productshandler "github.com/manufacturing-erp/backend/internal/products/handler"
	productsrepo "github.com/manufacturing-erp/backend/internal/products/repository"
	productsroutes "github.com/manufacturing-erp/backend/internal/products/routes"
	productsvc "github.com/manufacturing-erp/backend/internal/products/service"
	purchaseshandler "github.com/manufacturing-erp/backend/internal/purchases/handler"
	purchasesrepo "github.com/manufacturing-erp/backend/internal/purchases/repository"
	purchasesroutes "github.com/manufacturing-erp/backend/internal/purchases/routes"
	purchasessvc "github.com/manufacturing-erp/backend/internal/purchases/service"
	reportshandler "github.com/manufacturing-erp/backend/internal/reports/handler"
	reportsroutes "github.com/manufacturing-erp/backend/internal/reports/routes"
	reportssvc "github.com/manufacturing-erp/backend/internal/reports/service"
	roleshandler "github.com/manufacturing-erp/backend/internal/roles/handler"
	rolesrepo "github.com/manufacturing-erp/backend/internal/roles/repository"
	rolesroutes "github.com/manufacturing-erp/backend/internal/roles/routes"
	rolessvc "github.com/manufacturing-erp/backend/internal/roles/service"
	saleshandler "github.com/manufacturing-erp/backend/internal/sales/handler"
	salesrepo "github.com/manufacturing-erp/backend/internal/sales/repository"
	salesroutes "github.com/manufacturing-erp/backend/internal/sales/routes"
	salessvc "github.com/manufacturing-erp/backend/internal/sales/service"
	suppliershandler "github.com/manufacturing-erp/backend/internal/suppliers/handler"
	suppliersrepo "github.com/manufacturing-erp/backend/internal/suppliers/repository"
	suppliersroutes "github.com/manufacturing-erp/backend/internal/suppliers/routes"
	supplierssvc "github.com/manufacturing-erp/backend/internal/suppliers/service"
	usershandler "github.com/manufacturing-erp/backend/internal/users/handler"
	usersrepo "github.com/manufacturing-erp/backend/internal/users/repository"
	usersroutes "github.com/manufacturing-erp/backend/internal/users/routes"
	userssvc "github.com/manufacturing-erp/backend/internal/users/service"
	warehouseshandler "github.com/manufacturing-erp/backend/internal/warehouses/handler"
	warehousesrepo "github.com/manufacturing-erp/backend/internal/warehouses/repository"
	warehousesroutes "github.com/manufacturing-erp/backend/internal/warehouses/routes"
	warehousessvc "github.com/manufacturing-erp/backend/internal/warehouses/service"
	"github.com/manufacturing-erp/backend/pkg/configs"
	"github.com/manufacturing-erp/backend/pkg/response"
	"github.com/manufacturing-erp/backend/pkg/security"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.mongodb.org/mongo-driver/mongo"
)

func NewServer(ctx context.Context, cfg configs.Config, logger *slog.Logger) (*http.Server, func(), error) {
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	client, db, err := database.Connect(ctx, cfg)
	if err != nil {
		return nil, func() {}, err
	}
	cleanup := func() {
		_ = client.Disconnect(context.Background())
	}

	userRepo := usersrepo.NewMongoRepository(db)
	roleRepo := rolesrepo.NewMongoRepository(db)
	authRepo := authrepo.NewMongoRepository(db)
	auditRepo := auditrepo.NewMongoRepository(db)
	customerRepo := customersrepo.NewMongoRepository(db)
	supplierRepo := suppliersrepo.NewMongoRepository(db)
	productRepo := productsrepo.NewMongoRepository(db)
	inventoryRepo := inventoryrepo.NewMongoRepository(db)
	warehouseRepo := warehousesrepo.NewMongoRepository(db)
	salesRepo := salesrepo.NewMongoRepository(db)
	purchaseRepo := purchasesrepo.NewMongoRepository(db)
	accountsRepo := accountsrepo.NewMongoRepository(db)
	approvalRepo := approvalsRepo.NewMongoRepository(db)
	if err := ensureIndexes(ctx, userRepo, roleRepo, authRepo, auditRepo, customerRepo, supplierRepo, productRepo, inventoryRepo, warehouseRepo, salesRepo, purchaseRepo, accountsRepo, approvalRepo); err != nil {
		cleanup()
		return nil, func() {}, err
	}

	hasher := security.NewPasswordHasher(cfg.BcryptCost)
	roleService := rolessvc.New(roleRepo)
	if err := roleService.Seed(ctx); err != nil {
		cleanup()
		return nil, func() {}, err
	}
	userService := userssvc.New(userRepo, hasher)
	tokenManager := authsvc.NewTokenManager(cfg.JWTAccessSecret, cfg.JWTRefreshSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
	auditService := auditsvc.New(auditRepo)
	authService := authsvc.New(authRepo, userService, roleService, tokenManager, auditService)
	customerService := customerssvc.New(customerRepo, auditService)
	supplierService := supplierssvc.New(supplierRepo, auditService)
	productService := productsvc.New(productRepo, auditService)
	inventoryService := inventorysvc.New(inventoryRepo, auditService, client, accountsRepo, productRepo, warehouseRepo)
	warehouseService := warehousessvc.New(warehouseRepo, auditService)
	salesService := salessvc.New(salesRepo, inventoryRepo, auditService, accountsRepo, productRepo, customerRepo, warehouseRepo, client)
	purchaseService := purchasessvc.New(purchaseRepo, inventoryRepo, auditService, accountsRepo, productRepo, supplierRepo, warehouseRepo, client)
	accountsService := accountssvc.New(accountsRepo, auditService, client, salesRepo, purchaseRepo, customerRepo, supplierRepo)
	approvalService := approvalsSvc.New(approvalRepo, client)
	dashboardService := dashboardsvc.New(salesRepo, purchaseRepo, inventoryRepo, accountsRepo, customerRepo, productRepo)
	reportsService := reportssvc.New(salesRepo, purchaseRepo, inventoryRepo)
	notificationsService := notificationssvc.New(salesRepo, purchaseRepo, inventoryRepo, accountsRepo)

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(requestLogger(logger))
	router.Use(platformmw.SecurityHeaders())
	router.Use(platformmw.BodyLimit(cfg.RequestBodyLimitBytes))
	router.Use(platformmw.RateLimit(cfg.RateLimitPerMinute))
	router.Use(platformmw.CORS(cfg))

	router.GET("/health", func(c *gin.Context) {
		response.OK(c, "ok", gin.H{"service": cfg.AppName})
	})
	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	v1 := router.Group("/api/v1")
	authroutes.Register(v1, authhandler.New(authService), tokenManager, userRepo)
	protected := v1.Group("")
	protected.Use(authmiddleware.Authenticate(tokenManager, userRepo))
	usersroutes.Register(protected, usershandler.New(userService))
	rolesroutes.Register(protected, roleshandler.New(roleService))
	customersroutes.Register(protected, customershandler.New(customerService))
	suppliersroutes.Register(protected, suppliershandler.New(supplierService))
	productsroutes.Register(protected, productshandler.New(productService))
	inventoryroutes.Register(protected, inventoryhandler.New(inventoryService))
	warehousesroutes.Register(protected, warehouseshandler.New(warehouseService))
	salesroutes.Register(protected, saleshandler.New(salesService))
	purchasesroutes.Register(protected, purchaseshandler.New(purchaseService))
	accountsroutes.Register(protected, accountshandler.New(accountsService))
	approvalsRoutes.Register(protected, approvalsHandler.New(approvalService, salesService))
	dashboardroutes.Register(protected, dashboardhandler.New(dashboardService))
	reportsroutes.Register(protected, reportshandler.New(reportsService))
	notificationsroutes.Register(protected, notificationshandler.New(notificationsService))
	registerModuleRoutes(protected)

	return &http.Server{Addr: ":" + cfg.HTTPPort, Handler: router}, cleanup, nil
}

type indexer interface {
	EnsureIndexes(context.Context) error
}

func ensureIndexes(ctx context.Context, repos ...indexer) error {
	for _, repo := range repos {
		if err := repo.EnsureIndexes(ctx); err != nil {
			return err
		}
	}
	return nil
}

func requestLogger(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		logger.Info("http request", "method", c.Request.Method, "path", c.Request.URL.Path, "status", c.Writer.Status(), "ip", c.ClientIP())
	}
}

func withTransaction(ctx context.Context, client *mongo.Client, fn func(mongo.SessionContext) error) error {
	session, err := client.StartSession()
	if err != nil {
		return err
	}
	defer session.EndSession(ctx)
	_, err = session.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) {
		return nil, fn(sc)
	})
	return err
}
