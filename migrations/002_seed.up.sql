-- Asset types
INSERT INTO asset_types (id, name, symbol) VALUES
    ('a0000000-0000-0000-0000-000000000001', 'Gold Coins', 'GC'),
    ('a0000000-0000-0000-0000-000000000002', 'Diamonds', 'DIA');

-- System wallets
INSERT INTO wallets (id, user_id, asset_type_id, wallet_type) VALUES
    ('b0000000-0000-0000-0000-000000000001', 'treasury', 'a0000000-0000-0000-0000-000000000001', 'system'),
    ('b0000000-0000-0000-0000-000000000002', 'treasury', 'a0000000-0000-0000-0000-000000000002', 'system'),
    ('b0000000-0000-0000-0000-000000000003', 'revenue', 'a0000000-0000-0000-0000-000000000001', 'system'),
    ('b0000000-0000-0000-0000-000000000004', 'revenue', 'a0000000-0000-0000-0000-000000000002', 'system');

-- User wallets
INSERT INTO wallets (id, user_id, asset_type_id, wallet_type) VALUES
    ('c0000000-0000-0000-0000-000000000001', 'user_1', 'a0000000-0000-0000-0000-000000000001', 'user'),
    ('c0000000-0000-0000-0000-000000000002', 'user_1', 'a0000000-0000-0000-0000-000000000002', 'user'),
    ('c0000000-0000-0000-0000-000000000003', 'user_2', 'a0000000-0000-0000-0000-000000000001', 'user'),
    ('c0000000-0000-0000-0000-000000000004', 'user_2', 'a0000000-0000-0000-0000-000000000002', 'user');

-- Seed topup: user_1 gets 1000 Gold Coins
INSERT INTO transactions (id, type, idempotency_key) VALUES
    ('d0000000-0000-0000-0000-000000000001', 'topup', 'seed-topup-user1-gc');

INSERT INTO ledger_entries (transaction_id, wallet_id, amount, direction) VALUES
    ('d0000000-0000-0000-0000-000000000001', 'b0000000-0000-0000-0000-000000000001', 1000, 'debit'),
    ('d0000000-0000-0000-0000-000000000001', 'c0000000-0000-0000-0000-000000000001', 1000, 'credit');

-- Seed topup: user_2 gets 500 Gold Coins
INSERT INTO transactions (id, type, idempotency_key) VALUES
    ('d0000000-0000-0000-0000-000000000002', 'topup', 'seed-topup-user2-gc');

INSERT INTO ledger_entries (transaction_id, wallet_id, amount, direction) VALUES
    ('d0000000-0000-0000-0000-000000000002', 'b0000000-0000-0000-0000-000000000001', 500, 'debit'),
    ('d0000000-0000-0000-0000-000000000002', 'c0000000-0000-0000-0000-000000000003', 500, 'credit');
