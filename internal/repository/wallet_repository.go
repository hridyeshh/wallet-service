package repository

import (
	"context"
	"errors"

	"wallet-service/internal/model"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrWalletNotFound = errors.New("wallet not found")

type WalletRepository struct {
	pool *pgxpool.Pool
}

func NewWalletRepository(pool *pgxpool.Pool) *WalletRepository {
	return &WalletRepository{pool: pool}
}

func (r *WalletRepository) GetBalance(ctx context.Context, walletID string) (*model.BalanceResponse, error) {
	query := `
		SELECT
			w.id,
			w.user_id,
			a.name AS asset_type,
			a.symbol,
			COALESCE(SUM(CASE WHEN l.direction='credit' THEN l.amount ELSE -l.amount END), 0) AS balance
		FROM wallets w
		JOIN asset_types a ON a.id = w.asset_type_id
		LEFT JOIN ledger_entries l ON l.wallet_id = w.id
		WHERE w.id = $1
		GROUP BY w.id, w.user_id, a.name, a.symbol`

	var resp model.BalanceResponse
	err := r.pool.QueryRow(ctx, query, walletID).Scan(
		&resp.WalletID,
		&resp.UserID,
		&resp.AssetType,
		&resp.Symbol,
		&resp.Balance,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrWalletNotFound
		}
		return nil, err
	}

	return &resp, nil
}
