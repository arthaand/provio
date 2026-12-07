-- Login dengan penyedia identitas eksternal (Google OIDC).

-- Identitas eksternal yang ditautkan ke user SENTRIX. Ditautkan pertama kali
-- lewat email terverifikasi yang cocok dengan user yang sudah ada; setelah itu
-- dicocokkan lewat subject (sub) yang tidak berubah. Tidak ada pendaftaran otomatis.
CREATE TABLE user_identities (
    id          uuid PRIMARY KEY,
    user_id     uuid         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider    varchar(30)  NOT NULL CHECK (provider IN ('GOOGLE')),
    subject     varchar(255) NOT NULL,
    email       varchar(320) NOT NULL,
    created_at  timestamptz  NOT NULL DEFAULT now(),
    last_login_at timestamptz,
    CONSTRAINT user_identities_subject_uq UNIQUE (provider, subject),
    CONSTRAINT user_identities_user_provider_uq UNIQUE (user_id, provider)
);

-- State OAuth sekali pakai. Hanya hash SHA-256 dari state yang disimpan;
-- state mentah ada di URL dan cookie browser yang memulai login.
CREATE TABLE oauth_states (
    state_hash     char(64)     PRIMARY KEY,
    provider       varchar(30)  NOT NULL,
    nonce          varchar(100) NOT NULL,
    code_verifier  varchar(128) NOT NULL,
    merchant_id    uuid,
    next_path      varchar(300),
    expires_at     timestamptz  NOT NULL,
    used_at        timestamptz,
    created_at     timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX oauth_states_expiry_idx ON oauth_states (expires_at);
