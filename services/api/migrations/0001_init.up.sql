-- SENTRIX — skema awal database provio-db
-- Syarat: PostgreSQL 15+ (memakai UNIQUE ... NULLS NOT DISTINCT).
--
-- Konvensi:
--   * Primary key UUIDv7 dibuat oleh aplikasi (internal/domain/shared/uuidv7.go).
--   * Tabel yang memuat merchant_id memakai foreign key komposit (id, merchant_id)
--     sehingga relasi lintas tenant tidak dapat disimpan di level database.
--   * Credential provider hanya disimpan dalam bentuk terenkripsi.
--   * Inventory ledger Loopa TIDAK disalin. Tabel inventory_snapshots hanya
--     menyimpan kondisi terakhir yang diamati dan dapat dibangun ulang.

-- ---------------------------------------------------------------------------
-- Identitas dan merchant
-- ---------------------------------------------------------------------------

CREATE TABLE merchants (
    id          uuid PRIMARY KEY,
    name        varchar(200) NOT NULL,
    status      varchar(20)  NOT NULL DEFAULT 'ACTIVE'
                CHECK (status IN ('ACTIVE', 'SUSPENDED', 'CLOSED')),
    created_at  timestamptz  NOT NULL DEFAULT now(),
    updated_at  timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE users (
    id             uuid PRIMARY KEY,
    email          varchar(320) NOT NULL,
    password_hash  text         NOT NULL,
    status         varchar(20)  NOT NULL DEFAULT 'ACTIVE'
                   CHECK (status IN ('ACTIVE', 'DISABLED')),
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at     timestamptz  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_lower_uq ON users (lower(email));

CREATE TABLE merchant_roles (
    id           uuid PRIMARY KEY,
    merchant_id  uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    code         varchar(50)  NOT NULL,
    name         varchar(100) NOT NULL,
    created_at   timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT merchant_roles_code_uq UNIQUE (merchant_id, code),
    CONSTRAINT merchant_roles_tenant_uq UNIQUE (id, merchant_id)
);

CREATE TABLE merchant_permissions (
    id           uuid PRIMARY KEY,
    merchant_id  uuid         NOT NULL,
    role_id      uuid         NOT NULL,
    permission   varchar(100) NOT NULL,
    created_at   timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT merchant_permissions_role_fk
        FOREIGN KEY (role_id, merchant_id) REFERENCES merchant_roles (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT merchant_permissions_uq UNIQUE (role_id, permission)
);

CREATE TABLE merchant_users (
    id           uuid PRIMARY KEY,
    merchant_id  uuid        NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role_id      uuid        NOT NULL,
    status       varchar(20) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'INVITED', 'DISABLED')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT merchant_users_membership_uq UNIQUE (merchant_id, user_id),
    CONSTRAINT merchant_users_role_fk
        FOREIGN KEY (role_id, merchant_id) REFERENCES merchant_roles (id, merchant_id)
);

-- ---------------------------------------------------------------------------
-- Integrasi provider
-- ---------------------------------------------------------------------------

CREATE TABLE integration_providers (
    id          uuid PRIMARY KEY,
    code        varchar(50)  NOT NULL UNIQUE,   -- SHOPEE, LOOPA, TOKOPEDIA, ...
    name        varchar(100) NOT NULL,
    status      varchar(20)  NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'DISABLED')),
    created_at  timestamptz  NOT NULL DEFAULT now(),
    updated_at  timestamptz  NOT NULL DEFAULT now()
);

-- Kemampuan per provider. Fitur dengan supported = false / COMPLIANCE_APPROVAL_REQUIRED
-- tidak boleh ditampilkan atau diaktifkan. Diisi setelah diverifikasi terhadap dokumentasi resmi.
CREATE TABLE integration_capabilities (
    id                uuid PRIMARY KEY,
    provider_id       uuid        NOT NULL REFERENCES integration_providers (id) ON DELETE CASCADE,
    capability_code   varchar(100) NOT NULL,
    status            varchar(40)  NOT NULL
                      CHECK (status IN ('SUPPORTED', 'NOT_SUPPORTED', 'VERIFICATION_REQUIRED',
                                        'COMPLIANCE_APPROVAL_REQUIRED')),
    verified_at       timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT integration_capabilities_uq UNIQUE (provider_id, capability_code)
);

CREATE TABLE integrations (
    id           uuid PRIMARY KEY,
    merchant_id  uuid        NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    provider_id  uuid        NOT NULL REFERENCES integration_providers (id),
    status       varchar(30) NOT NULL DEFAULT 'PENDING'
                 CHECK (status IN ('PENDING', 'CONNECTED', 'DISCONNECTED', 'ERROR')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT integrations_merchant_provider_uq UNIQUE (merchant_id, provider_id),
    CONSTRAINT integrations_tenant_uq UNIQUE (id, merchant_id),
    CONSTRAINT integrations_tenant_provider_uq UNIQUE (id, merchant_id, provider_id)
);

CREATE TABLE integration_stores (
    id                       uuid PRIMARY KEY,
    merchant_id              uuid        NOT NULL,
    integration_id           uuid        NOT NULL,
    provider_id              uuid        NOT NULL,
    external_store_id        varchar(100) NOT NULL,   -- Shopee shop_id atau store_id Loopa
    store_name               varchar(200),
    authorization_status     varchar(30) NOT NULL DEFAULT 'PENDING'
                             CHECK (authorization_status IN ('PENDING', 'AUTHORIZED', 'EXPIRED', 'REVOKED')),
    connection_status        varchar(30) NOT NULL DEFAULT 'PENDING'
                             CHECK (connection_status IN ('PENDING', 'CONNECTED', 'DISCONNECTED')),
    health_status            varchar(20) NOT NULL DEFAULT 'UNKNOWN'
                             CHECK (health_status IN ('UNKNOWN', 'HEALTHY', 'DEGRADED', 'UNHEALTHY')),
    connected_at             timestamptz,
    last_synced_at           timestamptz,
    created_at               timestamptz NOT NULL DEFAULT now(),
    updated_at               timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT integration_stores_integration_fk
        FOREIGN KEY (integration_id, merchant_id, provider_id)
        REFERENCES integrations (id, merchant_id, provider_id) ON DELETE CASCADE,
    CONSTRAINT integration_stores_tenant_uq UNIQUE (id, merchant_id),
    -- Satu toko eksternal hanya boleh terhubung ke satu merchant SENTRIX.
    CONSTRAINT integration_stores_external_uq UNIQUE (provider_id, external_store_id)
);

CREATE TABLE integration_credentials (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid        NOT NULL,
    integration_store_id  uuid        NOT NULL,
    encrypted_payload     bytea       NOT NULL,   -- access/refresh token terenkripsi (AEAD)
    nonce                 bytea       NOT NULL,
    encryption_key_id     varchar(100) NOT NULL,  -- memungkinkan rotasi kunci
    version               integer     NOT NULL CHECK (version > 0),
    access_expires_at     timestamptz,
    refresh_expires_at    timestamptz,
    rotated_at            timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT integration_credentials_store_fk
        FOREIGN KEY (integration_store_id, merchant_id)
        REFERENCES integration_stores (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT integration_credentials_version_uq UNIQUE (integration_store_id, version)
);

CREATE TABLE integration_permissions (
    id              uuid PRIMARY KEY,
    merchant_id     uuid         NOT NULL,
    integration_id  uuid         NOT NULL,
    scope_code      varchar(150) NOT NULL,       -- scope OAuth / izin API yang disetujui
    granted         boolean      NOT NULL DEFAULT false,
    granted_at      timestamptz,
    revoked_at      timestamptz,
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT integration_permissions_integration_fk
        FOREIGN KEY (integration_id, merchant_id)
        REFERENCES integrations (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT integration_permissions_uq UNIQUE (integration_id, scope_code)
);

-- ---------------------------------------------------------------------------
-- Pemetaan produk
-- ---------------------------------------------------------------------------

CREATE TABLE external_product_mappings (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid         NOT NULL,
    integration_store_id  uuid         NOT NULL,
    external_item_id      bigint       NOT NULL,      -- Shopee item_id
    loopa_store_id        varchar(100) NOT NULL,
    loopa_product_id      varchar(100) NOT NULL,
    status                varchar(20)  NOT NULL DEFAULT 'ACTIVE'
                          CHECK (status IN ('ACTIVE', 'SUSPENDED', 'REMOVED')),
    created_at            timestamptz  NOT NULL DEFAULT now(),
    updated_at            timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT external_product_mappings_store_fk
        FOREIGN KEY (integration_store_id, merchant_id)
        REFERENCES integration_stores (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT external_product_mappings_item_uq UNIQUE (integration_store_id, external_item_id),
    CONSTRAINT external_product_mappings_loopa_uq UNIQUE (merchant_id, loopa_product_id),
    CONSTRAINT external_product_mappings_tenant_uq UNIQUE (id, merchant_id)
);

CREATE TABLE external_variant_mappings (
    id                   uuid PRIMARY KEY,
    merchant_id          uuid         NOT NULL,
    product_mapping_id   uuid         NOT NULL,
    external_model_id    bigint       NOT NULL,       -- Shopee model_id
    loopa_variant_id     varchar(100) NOT NULL,
    status               varchar(20)  NOT NULL DEFAULT 'ACTIVE'
                         CHECK (status IN ('ACTIVE', 'SUSPENDED', 'REMOVED')),
    version              integer      NOT NULL DEFAULT 1,
    created_at           timestamptz  NOT NULL DEFAULT now(),
    updated_at           timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT external_variant_mappings_product_fk
        FOREIGN KEY (product_mapping_id, merchant_id)
        REFERENCES external_product_mappings (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT external_variant_mappings_model_uq UNIQUE (product_mapping_id, external_model_id),
    CONSTRAINT external_variant_mappings_loopa_uq UNIQUE (merchant_id, loopa_variant_id),
    CONSTRAINT external_variant_mappings_tenant_uq UNIQUE (id, merchant_id)
);

CREATE TABLE external_sku_mappings (
    id                   uuid PRIMARY KEY,
    merchant_id          uuid         NOT NULL,
    variant_mapping_id   uuid         NOT NULL,
    internal_sku         varchar(100) NOT NULL,     -- SKU inventori Loopa
    external_sku         varchar(100),              -- SKU seller Shopee (opsional)
    source               varchar(20)  NOT NULL DEFAULT 'MANUAL' CHECK (source IN ('AUTO', 'MANUAL')),
    status               varchar(20)  NOT NULL DEFAULT 'ACTIVE'
                         CHECK (status IN ('ACTIVE', 'CONFLICT', 'REMOVED')),
    created_at           timestamptz  NOT NULL DEFAULT now(),
    updated_at           timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT external_sku_mappings_variant_fk
        FOREIGN KEY (variant_mapping_id, merchant_id)
        REFERENCES external_variant_mappings (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT external_sku_mappings_variant_uq UNIQUE (variant_mapping_id),
    CONSTRAINT external_sku_mappings_internal_uq UNIQUE (merchant_id, internal_sku),
    CONSTRAINT external_sku_mappings_tenant_uq UNIQUE (id, merchant_id)
);
CREATE INDEX external_sku_mappings_external_sku_idx ON external_sku_mappings (merchant_id, external_sku);

-- ---------------------------------------------------------------------------
-- Inventori
-- ---------------------------------------------------------------------------

CREATE TABLE inventory_channels (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid        NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    provider_id           uuid        NOT NULL REFERENCES integration_providers (id),
    integration_store_id  uuid,
    channel_code          varchar(50) NOT NULL,      -- LOOPA, SHOPEE
    status                varchar(20) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'PAUSED', 'DISABLED')),
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT inventory_channels_store_fk
        FOREIGN KEY (integration_store_id, merchant_id)
        REFERENCES integration_stores (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT inventory_channels_scope_uq
        UNIQUE NULLS NOT DISTINCT (merchant_id, provider_id, integration_store_id),
    CONSTRAINT inventory_channels_tenant_uq UNIQUE (id, merchant_id)
);

-- Pengaturan alokasi per SKU, per gudang, per kanal. Total alokasi tidak boleh
-- melebihi stok yang dapat dialokasikan; pengecekan dilakukan di transaksi
-- dengan baris inventory_snapshots terkunci (SELECT ... FOR UPDATE).
CREATE TABLE inventory_allocations (
    id              uuid PRIMARY KEY,
    merchant_id     uuid         NOT NULL,
    channel_id      uuid         NOT NULL,
    internal_sku    varchar(100) NOT NULL,
    warehouse_code  varchar(50)  NOT NULL DEFAULT 'DEFAULT',
    mode            varchar(10)  NOT NULL CHECK (mode IN ('FIXED', 'PERCENT')),
    value           integer      NOT NULL CHECK (value >= 0),
    min_qty         integer      NOT NULL DEFAULT 0 CHECK (min_qty >= 0),
    max_qty         integer      CHECK (max_qty IS NULL OR max_qty >= 0),
    version         integer      NOT NULL DEFAULT 1,      -- optimistic locking
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT inventory_allocations_percent_chk CHECK (mode <> 'PERCENT' OR value <= 100),
    CONSTRAINT inventory_allocations_bounds_chk CHECK (max_qty IS NULL OR max_qty >= min_qty),
    CONSTRAINT inventory_allocations_channel_fk
        FOREIGN KEY (channel_id, merchant_id) REFERENCES inventory_channels (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT inventory_allocations_uq UNIQUE (merchant_id, channel_id, internal_sku, warehouse_code)
);

-- Kondisi stok terakhir yang diamati (bukan ledger). Satu baris per SKU per gudang.
CREATE TABLE inventory_snapshots (
    id              uuid PRIMARY KEY,
    merchant_id     uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    internal_sku    varchar(100) NOT NULL,
    warehouse_code  varchar(50)  NOT NULL DEFAULT 'DEFAULT',
    physical_qty    integer      NOT NULL CHECK (physical_qty >= 0),
    reserved_qty    integer      NOT NULL DEFAULT 0 CHECK (reserved_qty >= 0),
    safety_stock    integer      NOT NULL DEFAULT 0 CHECK (safety_stock >= 0),
    source          varchar(30)  NOT NULL CHECK (source IN ('LOOPA_API', 'MANUAL', 'RECONCILIATION')),
    version         bigint       NOT NULL DEFAULT 1,
    captured_at     timestamptz  NOT NULL,
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT inventory_snapshots_uq UNIQUE (merchant_id, internal_sku, warehouse_code)
);

-- Status sinkronisasi per kanal dan SKU (apa yang terakhir dikirim dan dikonfirmasi).
CREATE TABLE inventory_sync_states (
    id                   uuid PRIMARY KEY,
    merchant_id          uuid         NOT NULL,
    channel_id           uuid         NOT NULL,
    internal_sku         varchar(100) NOT NULL,
    warehouse_code       varchar(50)  NOT NULL DEFAULT 'DEFAULT',
    last_requested_qty   integer      CHECK (last_requested_qty IS NULL OR last_requested_qty >= 0),
    last_confirmed_qty   integer      CHECK (last_confirmed_qty IS NULL OR last_confirmed_qty >= 0),
    last_external_qty    integer,                -- nilai yang dilaporkan provider; tidak diasumsikan sama
    status               varchar(20)  NOT NULL DEFAULT 'PENDING'
                         CHECK (status IN ('PENDING', 'SYNCED', 'FAILED', 'CONFLICT')),
    last_synced_at       timestamptz,
    version              integer      NOT NULL DEFAULT 1,
    created_at           timestamptz  NOT NULL DEFAULT now(),
    updated_at           timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT inventory_sync_states_channel_fk
        FOREIGN KEY (channel_id, merchant_id) REFERENCES inventory_channels (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT inventory_sync_states_uq UNIQUE (channel_id, internal_sku, warehouse_code)
);

-- ---------------------------------------------------------------------------
-- Sinkronisasi
-- ---------------------------------------------------------------------------

CREATE TABLE sync_jobs (
    id               uuid PRIMARY KEY,                -- juga Operation ID pada log
    merchant_id      uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    channel_id       uuid,
    provider_code    varchar(50)  NOT NULL,
    job_type         varchar(50)  NOT NULL,            -- STOCK_PUSH, STOCK_PULL, PRODUCT_SYNC, ...
    direction        varchar(20)  NOT NULL CHECK (direction IN ('INBOUND', 'OUTBOUND', 'INTERNAL')),
    trigger_type     varchar(20)  NOT NULL CHECK (trigger_type IN ('EVENT', 'SCHEDULED', 'MANUAL', 'RETRY')),
    status           varchar(30)  NOT NULL DEFAULT 'PENDING'
                     CHECK (status IN ('PENDING', 'RUNNING', 'SUCCEEDED', 'PARTIALLY_FAILED', 'FAILED', 'CANCELLED')),
    idempotency_key  varchar(200) NOT NULL,
    correlation_id   uuid         NOT NULL,
    attempt_count    integer      NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    max_attempts     integer      NOT NULL DEFAULT 5 CHECK (max_attempts > 0),
    next_attempt_at  timestamptz,
    locked_until     timestamptz,                      -- lease worker
    created_at       timestamptz  NOT NULL DEFAULT now(),
    updated_at       timestamptz  NOT NULL DEFAULT now(),
    finished_at      timestamptz,
    CONSTRAINT sync_jobs_channel_fk
        FOREIGN KEY (channel_id, merchant_id) REFERENCES inventory_channels (id, merchant_id),
    CONSTRAINT sync_jobs_idempotency_uq UNIQUE (merchant_id, idempotency_key),
    CONSTRAINT sync_jobs_tenant_uq UNIQUE (id, merchant_id)
);
CREATE INDEX sync_jobs_due_idx ON sync_jobs (status, next_attempt_at)
    WHERE status IN ('PENDING', 'RUNNING');

CREATE TABLE sync_job_items (
    id               uuid PRIMARY KEY,
    merchant_id      uuid         NOT NULL,
    job_id           uuid         NOT NULL,
    internal_sku     varchar(100) NOT NULL,
    external_sku     varchar(100),
    warehouse_code   varchar(50)  NOT NULL DEFAULT 'DEFAULT',
    previous_qty     integer,
    requested_qty    integer      NOT NULL CHECK (requested_qty >= 0),
    applied_qty      integer,
    status           varchar(30)  NOT NULL DEFAULT 'PENDING'
                     CHECK (status IN ('PENDING', 'SUCCEEDED', 'FAILED', 'SKIPPED', 'CONFLICT')),
    error_code       varchar(100),
    created_at       timestamptz  NOT NULL DEFAULT now(),
    updated_at       timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT sync_job_items_job_fk
        FOREIGN KEY (job_id, merchant_id) REFERENCES sync_jobs (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT sync_job_items_uq UNIQUE (job_id, internal_sku, warehouse_code),
    CONSTRAINT sync_job_items_tenant_uq UNIQUE (id, merchant_id)
);

CREATE TABLE sync_attempts (
    id               uuid PRIMARY KEY,
    merchant_id      uuid         NOT NULL,
    job_id           uuid         NOT NULL,
    item_id          uuid,
    attempt_no       integer      NOT NULL CHECK (attempt_no > 0),
    started_at       timestamptz  NOT NULL,
    finished_at      timestamptz,
    outcome          varchar(20)  NOT NULL CHECK (outcome IN ('SUCCEEDED', 'FAILED', 'TIMEOUT', 'RATE_LIMITED')),
    http_status      integer,
    error_code       varchar(100),
    error_summary    varchar(500),                      -- sudah disanitasi, tanpa token atau secret
    CONSTRAINT sync_attempts_job_fk
        FOREIGN KEY (job_id, merchant_id) REFERENCES sync_jobs (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT sync_attempts_item_fk
        FOREIGN KEY (item_id, merchant_id) REFERENCES sync_job_items (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT sync_attempts_uq UNIQUE NULLS NOT DISTINCT (job_id, item_id, attempt_no)
);

-- Log operasional. Retensi dikendalikan oleh kebijakan (lihat docs/architecture.md).
CREATE TABLE sync_logs (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    operation_id          uuid         NOT NULL,
    correlation_id        uuid         NOT NULL,
    provider_code         varchar(50)  NOT NULL,
    integration_store_id  uuid,
    internal_sku          varchar(100),
    external_sku          varchar(100),
    operation_type        varchar(50)  NOT NULL,
    direction             varchar(20)  NOT NULL,
    previous_qty          integer,
    requested_qty         integer,
    result                varchar(20)  NOT NULL,
    error_code            varchar(100),
    retry_status          varchar(20)  NOT NULL DEFAULT 'NONE'
                          CHECK (retry_status IN ('NONE', 'SCHEDULED', 'EXHAUSTED', 'SUCCEEDED')),
    occurred_at           timestamptz  NOT NULL,
    created_at            timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX sync_logs_merchant_time_idx ON sync_logs (merchant_id, occurred_at DESC);
CREATE INDEX sync_logs_operation_idx ON sync_logs (operation_id);
CREATE INDEX sync_logs_sku_idx ON sync_logs (merchant_id, internal_sku, occurred_at DESC);

CREATE TABLE sync_conflicts (
    id               uuid PRIMARY KEY,
    merchant_id      uuid         NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    job_id           uuid,
    item_id          uuid,
    conflict_type    varchar(50)  NOT NULL,
    status           varchar(20)  NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'RESOLVED', 'IGNORED')),
    detail           jsonb        NOT NULL DEFAULT '{}'::jsonb,   -- tanpa credential
    resolved_by      uuid REFERENCES users (id),
    resolved_at      timestamptz,
    created_at       timestamptz  NOT NULL DEFAULT now(),
    updated_at       timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT sync_conflicts_job_fk
        FOREIGN KEY (job_id, merchant_id) REFERENCES sync_jobs (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT sync_conflicts_item_fk
        FOREIGN KEY (item_id, merchant_id) REFERENCES sync_job_items (id, merchant_id) ON DELETE CASCADE
);
CREATE INDEX sync_conflicts_open_idx ON sync_conflicts (merchant_id) WHERE status = 'OPEN';

-- ---------------------------------------------------------------------------
-- Rekonsiliasi
-- ---------------------------------------------------------------------------

CREATE TABLE reconciliation_jobs (
    id              uuid PRIMARY KEY,
    merchant_id     uuid        NOT NULL REFERENCES merchants (id) ON DELETE CASCADE,
    status          varchar(20) NOT NULL DEFAULT 'PENDING'
                    CHECK (status IN ('PENDING', 'RUNNING', 'COMPLETED', 'FAILED')),
    scope           jsonb       NOT NULL DEFAULT '{}'::jsonb,
    requested_by    uuid REFERENCES users (id),
    started_at      timestamptz,
    finished_at     timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT reconciliation_jobs_tenant_uq UNIQUE (id, merchant_id)
);

CREATE TABLE reconciliation_items (
    id                     uuid PRIMARY KEY,
    merchant_id            uuid         NOT NULL,
    job_id                 uuid         NOT NULL,
    internal_sku           varchar(100) NOT NULL,
    external_sku           varchar(100),
    warehouse_code         varchar(50)  NOT NULL DEFAULT 'DEFAULT',
    loopa_qty              integer,
    shopee_qty             integer,
    sentrix_allocated_qty  integer,
    diff_qty               integer,
    status                 varchar(20)  NOT NULL DEFAULT 'WAITING'
                           CHECK (status IN ('WAITING', 'MATCHED', 'MISMATCHED', 'NEEDS_REVIEW', 'COMPLETED')),
    last_synced_at         timestamptz,
    created_at             timestamptz  NOT NULL DEFAULT now(),
    updated_at             timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT reconciliation_items_job_fk
        FOREIGN KEY (job_id, merchant_id) REFERENCES reconciliation_jobs (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT reconciliation_items_uq UNIQUE (job_id, internal_sku, warehouse_code),
    CONSTRAINT reconciliation_items_tenant_uq UNIQUE (id, merchant_id)
);

-- Tindakan rekonsiliasi harus melalui persetujuan. Tidak ada penimpaan stok otomatis.
CREATE TABLE reconciliation_actions (
    id               uuid PRIMARY KEY,
    merchant_id      uuid        NOT NULL,
    item_id          uuid        NOT NULL,
    action_type      varchar(30) NOT NULL
                     CHECK (action_type IN ('ACKNOWLEDGE', 'PUSH_ALLOCATION', 'ADJUST_LOOPA', 'ADJUST_SHOPEE', 'IGNORE')),
    status           varchar(20) NOT NULL DEFAULT 'REQUESTED'
                     CHECK (status IN ('REQUESTED', 'APPROVED', 'EXECUTED', 'REJECTED', 'FAILED')),
    payload          jsonb       NOT NULL DEFAULT '{}'::jsonb,
    result           jsonb       NOT NULL DEFAULT '{}'::jsonb,
    correlation_id   uuid        NOT NULL,
    requested_by     uuid REFERENCES users (id),
    approved_by      uuid REFERENCES users (id),
    requested_at     timestamptz NOT NULL DEFAULT now(),
    executed_at      timestamptz,
    CONSTRAINT reconciliation_actions_item_fk
        FOREIGN KEY (item_id, merchant_id) REFERENCES reconciliation_items (id, merchant_id) ON DELETE CASCADE,
    CONSTRAINT reconciliation_actions_approval_chk
        CHECK (approved_by IS NULL OR approved_by <> requested_by)
);

-- ---------------------------------------------------------------------------
-- Pemrosesan event (at-least-once + idempotent consumer)
-- ---------------------------------------------------------------------------

CREATE TABLE webhook_events (
    id                    uuid PRIMARY KEY,
    merchant_id           uuid REFERENCES merchants (id) ON DELETE SET NULL,
    provider_id           uuid         NOT NULL REFERENCES integration_providers (id),
    external_event_id     varchar(200) NOT NULL,
    event_type            varchar(100) NOT NULL,
    signature_verified    boolean      NOT NULL DEFAULT false,
    payload               jsonb        NOT NULL,
    status                varchar(20)  NOT NULL DEFAULT 'RECEIVED'
                          CHECK (status IN ('RECEIVED', 'PROCESSED', 'FAILED', 'IGNORED')),
    received_at           timestamptz  NOT NULL DEFAULT now(),
    processed_at          timestamptz,
    CONSTRAINT webhook_events_dedup_uq UNIQUE (provider_id, external_event_id)
);

CREATE TABLE inbox_events (
    id              uuid PRIMARY KEY,
    consumer        varchar(100) NOT NULL,
    event_id        uuid         NOT NULL,
    event_type      varchar(100) NOT NULL,
    event_version   integer      NOT NULL DEFAULT 1,
    processed_at    timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT inbox_events_dedup_uq UNIQUE (consumer, event_id)
);

CREATE TABLE outbox_events (
    id              uuid PRIMARY KEY,                 -- Event ID
    merchant_id     uuid REFERENCES merchants (id) ON DELETE CASCADE,
    aggregate_type  varchar(100) NOT NULL,
    aggregate_id    uuid         NOT NULL,
    event_type      varchar(100) NOT NULL,
    event_version   integer      NOT NULL DEFAULT 1,
    correlation_id  uuid         NOT NULL,
    payload         jsonb        NOT NULL,
    occurred_at     timestamptz  NOT NULL,
    status          varchar(20)  NOT NULL DEFAULT 'PENDING'
                    CHECK (status IN ('PENDING', 'PUBLISHED', 'DEAD')),
    attempts        integer      NOT NULL DEFAULT 0,
    next_attempt_at timestamptz  NOT NULL DEFAULT now(),
    published_at    timestamptz
);
CREATE INDEX outbox_events_pending_idx ON outbox_events (next_attempt_at) WHERE status = 'PENDING';

-- ---------------------------------------------------------------------------
-- Audit
-- ---------------------------------------------------------------------------

CREATE TABLE audit_logs (
    id              uuid PRIMARY KEY,
    merchant_id     uuid REFERENCES merchants (id) ON DELETE SET NULL,
    actor_user_id   uuid REFERENCES users (id) ON DELETE SET NULL,
    actor_type      varchar(20)  NOT NULL CHECK (actor_type IN ('USER', 'SYSTEM', 'PROVIDER')),
    action          varchar(100) NOT NULL,
    entity_type     varchar(100) NOT NULL,
    entity_id       uuid,
    correlation_id  uuid,
    before_state    jsonb,                             -- tanpa credential atau data pribadi yang tidak perlu
    after_state     jsonb,
    created_at      timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_merchant_time_idx ON audit_logs (merchant_id, created_at DESC);
CREATE INDEX audit_logs_entity_idx ON audit_logs (entity_type, entity_id);
