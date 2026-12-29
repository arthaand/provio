-- PROViO Backoffice (platform administration). Idempotent: applied at API
-- startup and by `PROVIOctl bootstrap-backoffice-admin`.
--
-- Backoffice admins are platform operators, separate from merchant users in
-- identity.users: they never belong to a merchant and their sessions live in
-- their own table and cookie.
CREATE SCHEMA IF NOT EXISTS backoffice;

-- ---------------------------------------------------------------- RBAC
CREATE TABLE IF NOT EXISTS backoffice.roles (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code         varchar(50)  NOT NULL UNIQUE,
    name         varchar(100) NOT NULL,
    description  text         NOT NULL DEFAULT '',
    is_system    boolean      NOT NULL DEFAULT false,  -- SUPER_ADMIN: cannot be edited or deleted
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_at   timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS backoffice.role_menus (
    role_id    uuid        NOT NULL REFERENCES backoffice.roles (id) ON DELETE CASCADE,
    menu_code  varchar(50) NOT NULL,
    PRIMARY KEY (role_id, menu_code)
);

CREATE TABLE IF NOT EXISTS backoffice.admins (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email          varchar(320) NOT NULL,
    full_name      varchar(200) NOT NULL,
    password_hash  text         NOT NULL,
    role_id        uuid         NOT NULL REFERENCES backoffice.roles (id),
    status         varchar(20)  NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'DISABLED')),
    last_login_at  timestamptz,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at     timestamptz  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS backoffice_admins_email_uq ON backoffice.admins (lower(email));

CREATE TABLE IF NOT EXISTS backoffice.sessions (
    token_hash  char(64)    PRIMARY KEY,  -- hex SHA-256; the raw token is never stored
    admin_id    uuid        NOT NULL REFERENCES backoffice.admins (id) ON DELETE CASCADE,
    expires_at  timestamptz NOT NULL,
    revoked_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS backoffice_sessions_admin_idx ON backoffice.sessions (admin_id);

CREATE TABLE IF NOT EXISTS backoffice.audit_logs (
    id          bigserial PRIMARY KEY,
    admin_id    uuid,
    admin_email varchar(320) NOT NULL DEFAULT '',
    action      varchar(80)  NOT NULL,
    target      varchar(200) NOT NULL DEFAULT '',
    detail      text         NOT NULL DEFAULT '',
    created_at  timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS backoffice_audit_created_idx ON backoffice.audit_logs (created_at DESC);

-- ---------------------------------------------------------------- Support
CREATE TABLE IF NOT EXISTS backoffice.tickets (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_no    varchar(30)  NOT NULL UNIQUE,
    merchant_id  uuid         REFERENCES identity.merchants (id) ON DELETE SET NULL,
    user_id      uuid         REFERENCES identity.users (id) ON DELETE SET NULL,
    subject      varchar(200) NOT NULL,
    message      text         NOT NULL,
    category     varchar(40)  NOT NULL DEFAULT 'GENERAL',
    priority     varchar(10)  NOT NULL DEFAULT 'MEDIUM' CHECK (priority IN ('LOW', 'MEDIUM', 'HIGH')),
    status       varchar(20)  NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'IN_PROGRESS', 'RESOLVED', 'CLOSED')),
    created_at   timestamptz  NOT NULL DEFAULT now(),
    updated_at   timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS backoffice_tickets_created_idx ON backoffice.tickets (created_at DESC);

CREATE TABLE IF NOT EXISTS backoffice.ticket_replies (
    id           bigserial PRIMARY KEY,
    ticket_id    uuid        NOT NULL REFERENCES backoffice.tickets (id) ON DELETE CASCADE,
    author_type  varchar(10) NOT NULL CHECK (author_type IN ('ADMIN', 'USER')),
    author_id    uuid,
    author_name  varchar(200) NOT NULL DEFAULT '',
    message      text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS backoffice_ticket_replies_ticket_idx ON backoffice.ticket_replies (ticket_id, created_at);

CREATE TABLE IF NOT EXISTS backoffice.feedback (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    merchant_id      uuid     REFERENCES identity.merchants (id) ON DELETE SET NULL,
    user_id          uuid     REFERENCES identity.users (id) ON DELETE SET NULL,
    csat_score       smallint NOT NULL CHECK (csat_score BETWEEN 1 AND 5),
    nps_score        smallint NOT NULL CHECK (nps_score BETWEEN 0 AND 10),
    ux_score         smallint NOT NULL CHECK (ux_score BETWEEN 1 AND 5),
    csat_comment     text     NOT NULL DEFAULT '',
    general_comment  text     NOT NULL DEFAULT '',
    reviewed_at      timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS backoffice_feedback_created_idx ON backoffice.feedback (created_at DESC);

-- ---------------------------------------------------------------- Content
CREATE TABLE IF NOT EXISTS backoffice.blog_posts (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug          varchar(220) NOT NULL UNIQUE,
    title         varchar(200) NOT NULL,
    category      varchar(60)  NOT NULL DEFAULT '',
    author        varchar(120) NOT NULL DEFAULT '',
    excerpt       text         NOT NULL DEFAULT '',
    content       text         NOT NULL DEFAULT '',
    status        varchar(20)  NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'PUBLISHED', 'ARCHIVED')),
    published_at  timestamptz,
    created_by    uuid,
    created_at    timestamptz  NOT NULL DEFAULT now(),
    updated_at    timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS backoffice.settings (
    key        varchar(100) PRIMARY KEY,
    value      jsonb        NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS backoffice.password_resets (
    token_hash char(64)    PRIMARY KEY,
    admin_id   uuid        NOT NULL REFERENCES backoffice.admins (id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS backoffice_password_resets_admin_idx ON backoffice.password_resets (admin_id);

-- ---------------------------------------------------------------- Seed data
INSERT INTO backoffice.roles (code, name, description, is_system) VALUES
    ('SUPER_ADMIN', 'Super Admin', 'Akses penuh ke seluruh menu backoffice', true),
    ('FINANCE', 'Finance Manager', 'Paket, langganan, dan transaksi pembayaran', false),
    ('SUPPORT', 'Customer Support', 'Tiket bantuan dan feedback pengguna', false),
    ('CONTENT', 'Content Editor', 'Blog dan artikel', false)
ON CONFLICT (code) DO NOTHING;

INSERT INTO backoffice.role_menus (role_id, menu_code)
SELECT r.id, m.menu
FROM backoffice.roles r
JOIN (VALUES
    ('FINANCE', 'insight'), ('FINANCE', 'plans'), ('FINANCE', 'subscriptions'), ('FINANCE', 'transactions'),
    ('SUPPORT', 'insight'), ('SUPPORT', 'subscriptions'), ('SUPPORT', 'tickets'), ('SUPPORT', 'feedback'),
    ('CONTENT', 'blogs')
) AS m(code, menu) ON m.code = r.code
WHERE NOT EXISTS (SELECT 1 FROM backoffice.role_menus x WHERE x.role_id = r.id)
ON CONFLICT DO NOTHING;
