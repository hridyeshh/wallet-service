# Wallet Service

An internal wallet and ledger service built for gaming and loyalty platforms. It manages virtual currency accounts (Gold Coins, Diamonds, etc.) using a **double-entry bookkeeping** system where every transaction produces balanced debit/credit pairs. Balances are never stored directly — they are computed from the ledger in real time, guaranteeing consistency even under heavy concurrent load.

## Quick Start (Docker)

```bash
docker-compose up --build
```

This starts PostgreSQL 16 and the wallet service. Migrations and seed data run automatically on boot. The API is available at `http://localhost:8080`.

Try it out:

```bash
# Health check
curl http://localhost:8080/health

# Check user_1's Gold Coins balance (seeded with 1000)
curl http://localhost:8080/wallet/c0000000-0000-0000-0000-000000000001/balance

# Top up 500 Gold Coins
curl -X POST http://localhost:8080/wallet/topup \
  -H "Content-Type: application/json" \
  -d '{"wallet_id":"c0000000-0000-0000-0000-000000000001","asset_type_id":"a0000000-0000-0000-0000-000000000001","amount":500,"idempotency_key":"topup-001"}'

# Award 200 Gold Coins as bonus
curl -X POST http://localhost:8080/wallet/bonus \
  -H "Content-Type: application/json" \
  -d '{"wallet_id":"c0000000-0000-0000-0000-000000000001","asset_type_id":"a0000000-0000-0000-0000-000000000001","amount":200,"idempotency_key":"bonus-001"}'

# Spend 100 Gold Coins
curl -X POST http://localhost:8080/wallet/spend \
  -H "Content-Type: application/json" \
  -d '{"wallet_id":"c0000000-0000-0000-0000-000000000001","asset_type_id":"a0000000-0000-0000-0000-000000000001","amount":100,"idempotency_key":"spend-001"}'
```

## Local Development

### Prerequisites

- Go 1.22+
- PostgreSQL 16

### Setup

```bash
cp .env.example .env    # adjust DB credentials if needed
go mod tidy
go run cmd/main.go
```

The server connects to PostgreSQL, runs migrations, seeds data, and starts listening on `:8080`.

### Running Tests

```bash
go test -v ./internal/repository/ -run TestConcurrentSpend
```

This runs a concurrency test that proves the pessimistic locking prevents overspending.

## API Reference

### GET /health

Returns service and database health status.

```bash
curl http://localhost:8080/health
```

```json
{ "status": "ok", "database": "connected" }
```

If the database is unreachable:

```json
{ "status": "error", "database": "disconnected" }
```

### GET /wallet/:walletId/balance

Returns the computed balance for a wallet.

```bash
curl http://localhost:8080/wallet/c0000000-0000-0000-0000-000000000001/balance
```

```json
{
  "wallet_id": "c0000000-0000-0000-0000-000000000001",
  "user_id": "user_1",
  "asset_type": "Gold Coins",
  "symbol": "GC",
  "balance": 1000
}
```

| Status | Condition |
|--------|-----------|
| 200 | Success |
| 404 | `{"error": "wallet not found"}` |

### POST /wallet/topup

Adds funds from the **treasury** wallet to a user wallet. Used for purchases or admin grants.

```bash
curl -X POST http://localhost:8080/wallet/topup \
  -H "Content-Type: application/json" \
  -d '{
    "wallet_id": "c0000000-0000-0000-0000-000000000001",
    "asset_type_id": "a0000000-0000-0000-0000-000000000001",
    "amount": 500,
    "idempotency_key": "topup-001"
  }'
```

```json
{
  "transaction_id": "generated-uuid",
  "type": "topup",
  "wallet_id": "c0000000-0000-0000-0000-000000000001",
  "amount": 500,
  "new_balance": 1500
}
```

Ledger effect: treasury debit 500, user credit 500.

### POST /wallet/bonus

Awards bonus funds from the **treasury** wallet. Identical flow to topup, tracked separately as type `bonus`.

```bash
curl -X POST http://localhost:8080/wallet/bonus \
  -H "Content-Type: application/json" \
  -d '{
    "wallet_id": "c0000000-0000-0000-0000-000000000001",
    "asset_type_id": "a0000000-0000-0000-0000-000000000001",
    "amount": 200,
    "idempotency_key": "bonus-001"
  }'
```

```json
{
  "transaction_id": "generated-uuid",
  "type": "bonus",
  "wallet_id": "c0000000-0000-0000-0000-000000000001",
  "amount": 200,
  "new_balance": 1200
}
```

Ledger effect: treasury debit 200, user credit 200.

### POST /wallet/spend

Deducts funds from a user wallet into the **revenue** wallet. Fails if the balance is insufficient.

```bash
curl -X POST http://localhost:8080/wallet/spend \
  -H "Content-Type: application/json" \
  -d '{
    "wallet_id": "c0000000-0000-0000-0000-000000000001",
    "asset_type_id": "a0000000-0000-0000-0000-000000000001",
    "amount": 100,
    "idempotency_key": "spend-001"
  }'
```

```json
{
  "transaction_id": "generated-uuid",
  "type": "spend",
  "wallet_id": "c0000000-0000-0000-0000-000000000001",
  "amount": 100,
  "new_balance": 900
}
```

Ledger effect: user debit 100, revenue credit 100.

| Status | Condition |
|--------|-----------|
| 200 | Success |
| 400 | `{"error": "insufficient funds"}` |
| 400 | `{"error": "amount must be greater than 0"}` |
| 400 | `{"error": "wallet_id is required"}` |
| 400 | `{"error": "idempotency_key is required"}` |

## Architecture Decisions

### Why Go + PostgreSQL

Go provides low-latency HTTP handling and straightforward concurrency. PostgreSQL provides ACID transactions, row-level locking (`SELECT ... FOR UPDATE`), and `gen_random_uuid()` for ID generation — all critical for a financial ledger.

### Double-Entry Ledger

Every transaction creates exactly two ledger entries: one debit and one credit of equal amount. This is the same principle banks use. A wallet's balance is never stored as a single mutable field. Instead, it is computed on read:

```sql
SELECT COALESCE(
  SUM(CASE WHEN direction = 'credit' THEN amount ELSE -amount END), 0
) FROM ledger_entries WHERE wallet_id = $1
```

This means:
- Balances cannot drift from the underlying entries
- Every coin is traceable: you can reconstruct any wallet's history from the ledger
- Auditing is trivial — credits and debits across the system always sum to zero

### Concurrency: Pessimistic Locking

The `spend` endpoint uses `SELECT ... FOR UPDATE` to acquire row-level locks on both wallets involved in the transaction before checking the balance. This prevents two concurrent spends from reading the same "old" balance and both succeeding (classic double-spend).

```
TX1: SELECT ... FOR UPDATE (wallet_a) -- acquires lock
TX2: SELECT ... FOR UPDATE (wallet_a) -- blocks, waits for TX1
TX1: check balance, insert entries, COMMIT -- releases lock
TX2: proceeds, sees updated balance, rejects if insufficient
```

### Deadlock Avoidance

When a spend involves two wallets (user wallet + revenue wallet), both are locked. If two concurrent transactions lock them in opposite order, a deadlock occurs. To prevent this, wallet IDs are **sorted in ascending order** before locking:

```go
walletIDs := []string{req.WalletID, revenueWalletID}
sort.Strings(walletIDs)
for _, wid := range walletIDs {
    tx.Exec(ctx, `SELECT id FROM wallets WHERE id = $1 FOR UPDATE`, wid)
}
```

This guarantees all transactions acquire locks in the same global order, making deadlocks impossible.

### Idempotency

Every transaction requires a unique `idempotency_key`. If a request is retried with the same key, the service returns the original response without re-processing. This is implemented as a `UNIQUE` constraint on `transactions.idempotency_key` and a check at the start of every transaction:

```sql
SELECT id FROM transactions WHERE idempotency_key = $1
```

If found, the existing transaction response is reconstructed and returned. This makes all write endpoints safe to retry.

## Seed Data Reference

Migrations automatically insert the following data for development and testing.

### Asset Types

| ID | Name | Symbol |
|----|------|--------|
| `a0000000-0000-0000-0000-000000000001` | Gold Coins | GC |
| `a0000000-0000-0000-0000-000000000002` | Diamonds | DIA |

### System Wallets

| ID | User ID | Asset Type | Type |
|----|---------|------------|------|
| `b0000000-0000-0000-0000-000000000001` | treasury | Gold Coins | system |
| `b0000000-0000-0000-0000-000000000002` | treasury | Diamonds | system |
| `b0000000-0000-0000-0000-000000000003` | revenue | Gold Coins | system |
| `b0000000-0000-0000-0000-000000000004` | revenue | Diamonds | system |

### User Wallets

| ID | User ID | Asset Type | Type |
|----|---------|------------|------|
| `c0000000-0000-0000-0000-000000000001` | user_1 | Gold Coins | user |
| `c0000000-0000-0000-0000-000000000002` | user_1 | Diamonds | user |
| `c0000000-0000-0000-0000-000000000003` | user_2 | Gold Coins | user |
| `c0000000-0000-0000-0000-000000000004` | user_2 | Diamonds | user |

### Seed Balances

| User | Asset | Balance | Transaction ID |
|------|-------|---------|----------------|
| user_1 | Gold Coins | 1,000 | `d0000000-0000-0000-0000-000000000001` |
| user_2 | Gold Coins | 500 | `d0000000-0000-0000-0000-000000000002` |

## Project Structure

```
wallet-service/
├── cmd/main.go                              # Entry point
├── internal/
│   ├── config/config.go                     # Environment variable loading
│   ├── db/migrate.go                        # golang-migrate runner
│   ├── handler/
│   │   ├── health.go                        # GET /health
│   │   ├── wallet_handler.go                # GET /wallet/:walletId/balance
│   │   └── transaction_handler.go           # POST topup/bonus/spend
│   ├── model/
│   │   ├── wallet.go                        # BalanceResponse
│   │   └── transaction.go                   # Request/Response types
│   └── repository/
│       ├── wallet_repository.go             # Balance queries
│       ├── transaction_repository.go        # Topup/Bonus/Spend with locking
│       └── wallet_test.go                   # Concurrency test
├── migrations/
│   ├── 001_schema.up.sql                    # Table definitions
│   ├── 001_schema.down.sql                  # Drop tables
│   ├── 002_seed.up.sql                      # Seed data
│   └── 002_seed.down.sql                    # Remove seed data
├── Dockerfile                               # Multi-stage build
├── docker-compose.yml                       # Postgres + app
├── .env.example                             # Environment template
└── .gitignore
```
