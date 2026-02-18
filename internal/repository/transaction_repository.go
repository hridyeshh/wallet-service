package repository

import (
	"context"
	"errors"
	"sort"

	"wallet-service/internal/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrInsufficientFunds = errors.New("insufficient funds")

type TransactionRepository struct {
	pool *pgxpool.Pool
}

func NewTransactionRepository(pool *pgxpool.Pool) *TransactionRepository {
	return &TransactionRepository{pool: pool}
}

func (r *TransactionRepository) Topup(ctx context.Context, req model.TopupRequest) (*model.TransactionResponse, error) {
	return r.processTransaction(ctx, "topup", req.WalletID, req.AssetTypeID, req.Amount, req.IdempotencyKey)
}

func (r *TransactionRepository) Bonus(ctx context.Context, req model.BonusRequest) (*model.TransactionResponse, error) {
	return r.processTransaction(ctx, "bonus", req.WalletID, req.AssetTypeID, req.Amount, req.IdempotencyKey)
}

func (r *TransactionRepository) Spend(ctx context.Context, req model.SpendRequest) (*model.TransactionResponse, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Step 1 - Check idempotency
	var existingID string
	err = tx.QueryRow(ctx,
		`SELECT id FROM transactions WHERE idempotency_key = $1`,
		req.IdempotencyKey,
	).Scan(&existingID)
	if err == nil {
		return r.fetchExistingTransaction(ctx, tx, existingID, req.WalletID)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	// Step 2 - Find revenue wallet
	var revenueWalletID string
	err = tx.QueryRow(ctx,
		`SELECT id FROM wallets WHERE user_id = 'revenue' AND asset_type_id = $1 AND wallet_type = 'system'`,
		req.AssetTypeID,
	).Scan(&revenueWalletID)
	if err != nil {
		return nil, err
	}

	// Step 3 - Acquire locks in sorted UUID order to prevent deadlocks
	walletIDs := []string{req.WalletID, revenueWalletID}
	sort.Strings(walletIDs)
	for _, wid := range walletIDs {
		_, err = tx.Exec(ctx, `SELECT id FROM wallets WHERE id = $1 FOR UPDATE`, wid)
		if err != nil {
			return nil, err
		}
	}

	// Step 4 - Check balance
	var balance int64
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(SUM(CASE WHEN direction='credit' THEN amount ELSE -amount END), 0)
		 FROM ledger_entries WHERE wallet_id = $1`,
		req.WalletID,
	).Scan(&balance)
	if err != nil {
		return nil, err
	}
	if balance < req.Amount {
		return nil, ErrInsufficientFunds
	}

	// Step 5 - Insert transaction and ledger entries
	var transactionID string
	err = tx.QueryRow(ctx,
		`INSERT INTO transactions (type, idempotency_key) VALUES ('spend', $1) RETURNING id`,
		req.IdempotencyKey,
	).Scan(&transactionID)
	if err != nil {
		return nil, err
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO ledger_entries (transaction_id, wallet_id, amount, direction) VALUES ($1, $2, $3, 'debit')`,
		transactionID, req.WalletID, req.Amount,
	)
	if err != nil {
		return nil, err
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO ledger_entries (transaction_id, wallet_id, amount, direction) VALUES ($1, $2, $3, 'credit')`,
		transactionID, revenueWalletID, req.Amount,
	)
	if err != nil {
		return nil, err
	}

	// Step 6 - Compute new balance
	var newBalance int64
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(SUM(CASE WHEN direction='credit' THEN amount ELSE -amount END), 0)
		 FROM ledger_entries WHERE wallet_id = $1`,
		req.WalletID,
	).Scan(&newBalance)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &model.TransactionResponse{
		TransactionID: transactionID,
		Type:          "spend",
		WalletID:      req.WalletID,
		Amount:        req.Amount,
		NewBalance:    newBalance,
	}, nil
}

func (r *TransactionRepository) processTransaction(ctx context.Context, txType, walletID, assetTypeID string, amount int64, idempotencyKey string) (*model.TransactionResponse, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Check idempotency
	var existingID string
	err = tx.QueryRow(ctx,
		`SELECT id FROM transactions WHERE idempotency_key = $1`,
		idempotencyKey,
	).Scan(&existingID)
	if err == nil {
		// Transaction already exists — fetch and return it
		return r.fetchExistingTransaction(ctx, tx, existingID, walletID)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	// Find treasury wallet
	var treasuryWalletID string
	err = tx.QueryRow(ctx,
		`SELECT id FROM wallets WHERE user_id = 'treasury' AND asset_type_id = $1 AND wallet_type = 'system'`,
		assetTypeID,
	).Scan(&treasuryWalletID)
	if err != nil {
		return nil, err
	}

	// Insert transaction
	var transactionID string
	err = tx.QueryRow(ctx,
		`INSERT INTO transactions (type, idempotency_key) VALUES ($1, $2) RETURNING id`,
		txType, idempotencyKey,
	).Scan(&transactionID)
	if err != nil {
		return nil, err
	}

	// Debit treasury
	_, err = tx.Exec(ctx,
		`INSERT INTO ledger_entries (transaction_id, wallet_id, amount, direction) VALUES ($1, $2, $3, 'debit')`,
		transactionID, treasuryWalletID, amount,
	)
	if err != nil {
		return nil, err
	}

	// Credit target wallet
	_, err = tx.Exec(ctx,
		`INSERT INTO ledger_entries (transaction_id, wallet_id, amount, direction) VALUES ($1, $2, $3, 'credit')`,
		transactionID, walletID, amount,
	)
	if err != nil {
		return nil, err
	}

	// Compute new balance
	var newBalance int64
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(SUM(CASE WHEN direction='credit' THEN amount ELSE -amount END), 0)
		 FROM ledger_entries WHERE wallet_id = $1`,
		walletID,
	).Scan(&newBalance)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return &model.TransactionResponse{
		TransactionID: transactionID,
		Type:          txType,
		WalletID:      walletID,
		Amount:        amount,
		NewBalance:    newBalance,
	}, nil
}

func (r *TransactionRepository) fetchExistingTransaction(ctx context.Context, tx pgx.Tx, transactionID, walletID string) (*model.TransactionResponse, error) {
	var resp model.TransactionResponse
	resp.TransactionID = transactionID
	resp.WalletID = walletID

	err := tx.QueryRow(ctx,
		`SELECT type FROM transactions WHERE id = $1`,
		transactionID,
	).Scan(&resp.Type)
	if err != nil {
		return nil, err
	}

	// Get amount from the ledger entry that belongs to the user's wallet
	err = tx.QueryRow(ctx,
		`SELECT amount FROM ledger_entries WHERE transaction_id = $1 AND wallet_id = $2`,
		transactionID, walletID,
	).Scan(&resp.Amount)
	if err != nil {
		return nil, err
	}

	// Compute current balance for the user's wallet
	err = tx.QueryRow(ctx,
		`SELECT COALESCE(SUM(CASE WHEN direction='credit' THEN amount ELSE -amount END), 0)
		 FROM ledger_entries WHERE wallet_id = $1`,
		walletID,
	).Scan(&resp.NewBalance)
	if err != nil {
		return nil, err
	}

	return &resp, nil
}
