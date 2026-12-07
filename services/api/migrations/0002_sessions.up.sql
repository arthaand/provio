-- Sesi login. Tabel ini tidak ada di daftar spesifikasi, tetapi dibutuhkan untuk
-- autentikasi berbasis cookie. Hanya hash SHA-256 token yang disimpan.
CREATE TABLE sessions (
    token_hash   char(64)   PRIMARY KEY,   -- hex SHA-256 dari token; token mentah tidak pernah disimpan
    merchant_id  uuid       NOT NULL,
    user_id      uuid       NOT NULL,
    expires_at   timestamptz NOT NULL,
    revoked_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    -- Sesi hanya valid selama membership masih ada. Menghapus membership
    -- otomatis mencabut sesinya.
    CONSTRAINT sessions_membership_fk
        FOREIGN KEY (merchant_id, user_id)
        REFERENCES merchant_users (merchant_id, user_id) ON DELETE CASCADE
);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);
