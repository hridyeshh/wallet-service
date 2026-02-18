package model

type BalanceResponse struct {
	WalletID  string `json:"wallet_id"`
	UserID    string `json:"user_id"`
	AssetType string `json:"asset_type"`
	Symbol    string `json:"symbol"`
	Balance   int64  `json:"balance"`
}
