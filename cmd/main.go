package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"wallet-service/internal/config"
	"wallet-service/internal/db"
	"wallet-service/internal/handler"
	"wallet-service/internal/repository"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}

	cfg := config.Load()

	dsn := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		cfg.DBUser, cfg.DBPassword, cfg.DBHost, cfg.DBPort, cfg.DBName)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("Unable to create connection pool: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("Unable to ping database: %v", err)
	}

	log.Println("Database connected successfully")

	if err := db.RunMigrations(dsn); err != nil {
		log.Fatalf("Migration failed: %v", err)
	}

	walletRepo := repository.NewWalletRepository(pool)
	transactionRepo := repository.NewTransactionRepository(pool)
	walletHandler := handler.NewWalletHandler(walletRepo)
	transactionHandler := handler.NewTransactionHandler(transactionRepo)
	healthHandler := &handler.HealthHandler{DB: pool}

	router := gin.Default()
	router.GET("/health", healthHandler.Check)
	router.GET("/wallet/:walletId/balance", walletHandler.GetBalance)
	router.POST("/wallet/topup", transactionHandler.Topup)
	router.POST("/wallet/bonus", transactionHandler.Bonus)
	router.POST("/wallet/spend", transactionHandler.Spend)

	log.Printf("Server starting on port :%s", cfg.AppPort)
	if err := router.Run(":" + cfg.AppPort); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
