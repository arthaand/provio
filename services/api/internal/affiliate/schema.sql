CREATE SCHEMA IF NOT EXISTS affiliate;

CREATE TABLE IF NOT EXISTS affiliate.partners (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email text NOT NULL UNIQUE,
  password_hash text NOT NULL,
  full_name text NOT NULL,
  phone text NOT NULL DEFAULT '',
  referral_code text NOT NULL UNIQUE,
  commission_pct numeric(5,2) NOT NULL DEFAULT 20.00,
  bank_name text NOT NULL DEFAULT '',
  bank_account_no text NOT NULL DEFAULT '',
  bank_account_holder text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'SUSPENDED')),
  last_login_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS affiliate.sessions (
  token_hash text PRIMARY KEY,
  partner_id uuid NOT NULL REFERENCES affiliate.partners(id) ON DELETE CASCADE,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS affiliate_sessions_partner_idx ON affiliate.sessions (partner_id);
CREATE INDEX IF NOT EXISTS affiliate_sessions_expires_idx ON affiliate.sessions (expires_at);

CREATE TABLE IF NOT EXISTS affiliate.referrals (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  partner_id uuid NOT NULL REFERENCES affiliate.partners(id) ON DELETE CASCADE,
  merchant_id uuid UNIQUE,
  merchant_name text NOT NULL DEFAULT '',
  referred_email text NOT NULL,
  status text NOT NULL DEFAULT 'REGISTERED' CHECK (status IN ('REGISTERED', 'SUBSCRIBED', 'CHURNED')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS affiliate_referrals_partner_idx ON affiliate.referrals (partner_id, created_at DESC);

CREATE TABLE IF NOT EXISTS affiliate.commissions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  partner_id uuid NOT NULL REFERENCES affiliate.partners(id) ON DELETE CASCADE,
  referral_id uuid REFERENCES affiliate.referrals(id) ON DELETE SET NULL,
  invoice_no text NOT NULL DEFAULT '',
  gross_amount bigint NOT NULL DEFAULT 0,
  commission_pct numeric(5,2) NOT NULL DEFAULT 20.00,
  commission_amount bigint NOT NULL DEFAULT 0,
  status text NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'APPROVED', 'PAID', 'CANCELLED')),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS affiliate_commissions_partner_idx ON affiliate.commissions (partner_id, created_at DESC);
UPDATE affiliate.commissions SET status = 'APPROVED' WHERE status = 'PAID';

CREATE TABLE IF NOT EXISTS affiliate.payouts (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  partner_id uuid NOT NULL REFERENCES affiliate.partners(id) ON DELETE CASCADE,
  amount bigint NOT NULL CHECK (amount > 0),
  bank_name text NOT NULL,
  bank_account_no text NOT NULL,
  bank_account_holder text NOT NULL,
  status text NOT NULL DEFAULT 'REQUESTED' CHECK (status IN ('REQUESTED', 'PROCESSING', 'PAID', 'REJECTED')),
  notes text NOT NULL DEFAULT '',
  requested_at timestamptz NOT NULL DEFAULT now(),
  paid_at timestamptz
);
CREATE INDEX IF NOT EXISTS affiliate_payouts_partner_idx ON affiliate.payouts (partner_id, requested_at DESC);

CREATE TABLE IF NOT EXISTS affiliate.clicks (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  partner_id uuid NOT NULL REFERENCES affiliate.partners(id) ON DELETE CASCADE,
  referral_code text NOT NULL,
  ip_hash text NOT NULL DEFAULT '',
  user_agent text NOT NULL DEFAULT '',
  landing_path text NOT NULL DEFAULT '/',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS affiliate_clicks_partner_idx ON affiliate.clicks (partner_id, created_at DESC);
CREATE INDEX IF NOT EXISTS affiliate_clicks_dedupe_idx ON affiliate.clicks (partner_id, ip_hash, created_at DESC);

CREATE TABLE IF NOT EXISTS affiliate.audit_logs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  partner_id uuid REFERENCES affiliate.partners(id) ON DELETE SET NULL,
  event text NOT NULL,
  metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS affiliate_audit_logs_partner_idx ON affiliate.audit_logs (partner_id, created_at DESC);

CREATE TABLE IF NOT EXISTS affiliate.password_resets (
  token_hash char(64) PRIMARY KEY,
  partner_id uuid NOT NULL REFERENCES affiliate.partners(id) ON DELETE CASCADE,
  expires_at timestamptz NOT NULL,
  used_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS affiliate_password_resets_partner_idx ON affiliate.password_resets (partner_id);
