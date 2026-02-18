package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"wallet-service/internal/model"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

func TestConcurrentSpend(t *testing.T) {
	_ = godotenv.Load("../../.env")

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		host := envOrDefault("DB_HOST", "localhost")
		port := envOrDefault("DB_PORT", "5432")
		user := envOrDefault("DB_USER", "postgres")
		pass := envOrDefault("DB_PASSWORD", "postgres")
		name := envOrDefault("DB_NAME", "wallet_db")
		dsn = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, pass, host, port, name)
	}

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("Failed to connect to database: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("Failed to ping database: %v", err)
	}

	const (
		walletID    = "c0000000-0000-0000-0000-000000000001"
		assetTypeID = "a0000000-0000-0000-0000-000000000001"
		topupAmount = int64(150)
		spendAmount = int64(20)
		goroutines  = 20
	)

	txRepo := NewTransactionRepository(pool)
	walletRepo := NewWalletRepository(pool)
	ts := time.Now().UnixNano()

	// Reset wallet to exactly 150 by checking current balance and adjusting
	balResp, err := walletRepo.GetBalance(ctx, walletID)
	if err != nil {
		t.Fatalf("Failed to get current balance: %v", err)
	}
	currentBalance := balResp.Balance

	if currentBalance > topupAmount {
		// Drain excess
		_, err = txRepo.Spend(ctx, model.SpendRequest{
			WalletID:       walletID,
			AssetTypeID:    assetTypeID,
			Amount:         currentBalance - topupAmount,
			IdempotencyKey: fmt.Sprintf("test-drain-%d", ts),
		})
		if err != nil {
			t.Fatalf("Failed to drain wallet: %v", err)
		}
	} else if currentBalance < topupAmount {
		// Top up the difference
		_, err = txRepo.Topup(ctx, model.TopupRequest{
			WalletID:       walletID,
			AssetTypeID:    assetTypeID,
			Amount:         topupAmount - currentBalance,
			IdempotencyKey: fmt.Sprintf("test-topup-%d", ts),
		})
		if err != nil {
			t.Fatalf("Failed to top up wallet: %v", err)
		}
	}

	// Verify starting balance is exactly 150
	balResp, err = walletRepo.GetBalance(ctx, walletID)
	if err != nil {
		t.Fatalf("Failed to get starting balance: %v", err)
	}
	if balResp.Balance != topupAmount {
		t.Fatalf("Expected starting balance %d, got %d", topupAmount, balResp.Balance)
	}
	t.Logf("Starting balance: %d", balResp.Balance)

	// Launch 20 goroutines each trying to spend 20 (total demand = 400, only 150 available)
	results := make(chan error, goroutines)
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := 0; i < goroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			_, spendErr := txRepo.Spend(ctx, model.SpendRequest{
				WalletID:       walletID,
				AssetTypeID:    assetTypeID,
				Amount:         spendAmount,
				IdempotencyKey: fmt.Sprintf("test-spend-%d-%d", ts, idx),
			})
			results <- spendErr
		}(i)
	}

	wg.Wait()
	close(results)

	succeeded := 0
	failed := 0
	for err := range results {
		if err == nil {
			succeeded++
		} else if errors.Is(err, ErrInsufficientFunds) {
			failed++
		} else {
			t.Errorf("Unexpected error: %v", err)
		}
	}

	// Fetch final balance
	balResp, err = walletRepo.GetBalance(ctx, walletID)
	if err != nil {
		t.Fatalf("Failed to get final balance: %v", err)
	}
	finalBalance := balResp.Balance

	t.Logf("Succeeded: %d, Failed: %d, Final balance: %d", succeeded, failed, finalBalance)

	// Invariant: every successful spend removed exactly spendAmount
	if int64(succeeded)*spendAmount+finalBalance != topupAmount {
		t.Errorf("Ledger math broken: %d*%d + %d = %d, want %d",
			succeeded, spendAmount, finalBalance,
			int64(succeeded)*spendAmount+finalBalance, topupAmount)
	}

	if finalBalance < 0 {
		t.Errorf("Balance went negative: %d", finalBalance)
	}
}

func envOrDefault(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return fallback
}
