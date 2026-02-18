package model

type TopupRequest struct {
	WalletID       string `json:"wallet_id"`
	AssetTypeID    string `json:"asset_type_id"`
	Amount         int64  `json:"amount"`
	IdempotencyKey string `json:"idempotency_key"`
}

type BonusRequest struct {
	WalletID       string `json:"wallet_id"`
	AssetTypeID    string `json:"asset_type_id"`
	Amount         int64  `json:"amount"`
	IdempotencyKey string `json:"idempotency_key"`
}

type SpendRequest struct {
	WalletID       string `json:"wallet_id"`
	AssetTypeID    string `json:"asset_type_id"`
	Amount         int64  `json:"amount"`
	IdempotencyKey string `json:"idempotency_key"`
}

type TransactionResponse struct {
	TransactionID string `json:"transaction_id"`
	Type          string `json:"type"`
	WalletID      string `json:"wallet_id"`
	Amount        int64  `json:"amount"`
	NewBalance    int64  `json:"new_balance"`
}
