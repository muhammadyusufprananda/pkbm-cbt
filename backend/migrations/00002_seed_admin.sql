-- +goose Up
-- +goose StatementBegin
INSERT INTO users (identifier, password_hash, full_name, role, is_active)
VALUES (
    'admin',
    '$2a$10$qIuzgyEIt/9CCNMcbxfOsuiYXjbmKVyhKsesMRDTlBeq5ubLkXGea',
    'Administrator PKBM',
    'admin',
    TRUE
)
ON CONFLICT (identifier) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM users WHERE identifier = 'admin';
-- +goose StatementEnd
