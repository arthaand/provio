package shopee

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	DefaultProductionBaseURL = "https://partner.shopeemobile.com"
	DefaultStagingBaseURL    = "https://openplatform.sandbox.test-stable.shopee.sg"
)

type Environment string

const (
	EnvStaging    Environment = "STAGING"
	EnvProduction Environment = "PRODUCTION"
)

type AppStatus string

const (
	AppStatusInDevelopment AppStatus = "IN_DEVELOPMENT"
	AppStatusTesting       AppStatus = "TESTING"
	AppStatusLive          AppStatus = "LIVE"
)

// AppConfig holds Shopee Open Platform partner application settings loaded from
// environment variables or a secret manager. Partner keys are never serialized or logged.
type AppConfig struct {
	PartnerID            int64
	partnerKey           string
	StagingPartnerID     int64
	stagingPartnerKey    string
	ProductionPartnerID  int64
	productionPartnerKey string
	Environment          Environment
	ProductionBaseURL    string
	StagingBaseURL       string
	CallbackURL          string
	ApplicationStatus    AppStatus
	GrantedPermissions   []string
	Disabled             bool
}

func NewAppConfig(
	partnerID int64,
	partnerKey string,
	env Environment,
	productionBaseURL string,
	stagingBaseURL string,
	callbackURL string,
	status AppStatus,
	grantedPermissions []string,
) AppConfig {
	cfg := AppConfig{
		PartnerID:          partnerID,
		partnerKey:         strings.TrimSpace(partnerKey),
		Environment:        env,
		ProductionBaseURL:  strings.TrimSpace(productionBaseURL),
		StagingBaseURL:     strings.TrimSpace(stagingBaseURL),
		CallbackURL:        strings.TrimSpace(callbackURL),
		ApplicationStatus:  status,
		GrantedPermissions: grantedPermissions,
	}
	if env == EnvProduction {
		cfg.ProductionPartnerID = partnerID
		cfg.productionPartnerKey = cfg.partnerKey
	} else {
		cfg.StagingPartnerID = partnerID
		cfg.stagingPartnerKey = cfg.partnerKey
	}
	return cfg
}

// NewDualAppConfig builds an AppConfig holding both Test/Staging and Live/Production
// Partner credentials (e.g. loaded and decrypted from PostgreSQL).
func NewDualAppConfig(
	env Environment,
	stagingID int64,
	stagingKey string,
	prodID int64,
	prodKey string,
	productionBaseURL string,
	stagingBaseURL string,
	callbackURL string,
	status AppStatus,
	grantedPermissions []string,
) AppConfig {
	stagingKey = strings.TrimSpace(stagingKey)
	prodKey = strings.TrimSpace(prodKey)
	if strings.TrimSpace(productionBaseURL) == "" {
		productionBaseURL = DefaultProductionBaseURL
	}
	if strings.TrimSpace(stagingBaseURL) == "" {
		stagingBaseURL = DefaultStagingBaseURL
	}
	cfg := AppConfig{
		StagingPartnerID:     stagingID,
		stagingPartnerKey:    stagingKey,
		ProductionPartnerID:  prodID,
		productionPartnerKey: prodKey,
		Environment:          env,
		ProductionBaseURL:    strings.TrimSpace(productionBaseURL),
		StagingBaseURL:       strings.TrimSpace(stagingBaseURL),
		CallbackURL:          strings.TrimSpace(callbackURL),
		ApplicationStatus:    status,
		GrantedPermissions:   grantedPermissions,
	}
	return cfg.WithEnvironment(env)
}

// WithEnvironment returns a copy of AppConfig switched to targetEnv using the
// environment-specific Partner ID & Partner Key when available.
func (c AppConfig) WithEnvironment(targetEnv Environment) AppConfig {
	next := c
	next.Environment = targetEnv
	if targetEnv == EnvProduction {
		if next.ProductionPartnerID > 0 && next.productionPartnerKey != "" {
			next.PartnerID = next.ProductionPartnerID
			next.partnerKey = next.productionPartnerKey
		}
		if next.ApplicationStatus == AppStatusInDevelopment || next.ApplicationStatus == AppStatusTesting {
			next.ApplicationStatus = AppStatusLive
		}
	} else {
		if next.StagingPartnerID > 0 && next.stagingPartnerKey != "" {
			next.PartnerID = next.StagingPartnerID
			next.partnerKey = next.stagingPartnerKey
		}
		if next.ApplicationStatus == AppStatusLive {
			next.ApplicationStatus = AppStatusTesting
		}
	}
	return next
}

func (c AppConfig) PartnerKey() string           { return c.partnerKey }
func (c AppConfig) StagingPartnerKey() string    { return c.stagingPartnerKey }
func (c AppConfig) ProductionPartnerKey() string { return c.productionPartnerKey }

func (c AppConfig) ActiveBaseURL() string {
	if c.Environment == EnvProduction {
		if c.ProductionBaseURL != "" {
			return strings.TrimRight(c.ProductionBaseURL, "/")
		}
		return DefaultProductionBaseURL
	}
	if c.StagingBaseURL != "" {
		return strings.TrimRight(c.StagingBaseURL, "/")
	}
	return DefaultStagingBaseURL
}

func (c AppConfig) Configured() bool {
	if c.Disabled {
		return false
	}
	return c.PartnerID > 0 && c.partnerKey != "" && c.CallbackURL != ""
}

func (c AppConfig) Validate() error {
	if c.PartnerID <= 0 {
		return errors.New("shopee: Partner ID must be a positive integer")
	}
	if strings.TrimSpace(c.partnerKey) == "" {
		return errors.New("shopee: Partner Key is required")
	}
	u, err := url.Parse(c.CallbackURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("shopee: SHOPEE_REDIRECT_URL must be a valid http(s) URL")
	}
	return nil
}

// String and GoString redact PartnerKey so secrets never leak to logs.
func (c AppConfig) String() string {
	return fmt.Sprintf("ShopeeAppConfig{PartnerID:%d Env:%s Status:%s PartnerKey:[REDACTED]}",
		c.PartnerID, c.Environment, c.ApplicationStatus)
}
func (c AppConfig) GoString() string { return c.String() }

func parsePositiveInt64(raw string) int64 {
	if v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && v > 0 {
		return v
	}
	return 0
}

// IsDisabledFromEnv reports whether Shopee integration is explicitly disabled
// via SHOPEE_ENABLED=false/0/no/off or SHOPEE_DISABLED=true/1/yes/on.
func IsDisabledFromEnv() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("SHOPEE_ENABLED"))) {
	case "false", "0", "no", "off":
		return true
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("SHOPEE_DISABLED"))) {
	case "true", "1", "yes", "on":
		return true
	}
	return false
}

// LoadConfigFromEnv reads Shopee Open Platform application configuration from
// environment variables, supporting dedicated Test/Staging and Live/Production
// Partner credentials as well as single-pair SHOPEE_PARTNER_ID / SHOPEE_PARTNER_KEY.
func LoadConfigFromEnv() AppConfig {
	fallbackID := parsePositiveInt64(os.Getenv("SHOPEE_PARTNER_ID"))
	fallbackKey := strings.TrimSpace(os.Getenv("SHOPEE_PARTNER_KEY"))

	stagingID := parsePositiveInt64(os.Getenv("SHOPEE_STAGING_PARTNER_ID"))
	stagingKey := strings.TrimSpace(os.Getenv("SHOPEE_STAGING_PARTNER_KEY"))

	prodID := parsePositiveInt64(os.Getenv("SHOPEE_PRODUCTION_PARTNER_ID"))
	prodKey := strings.TrimSpace(os.Getenv("SHOPEE_PRODUCTION_PARTNER_KEY"))

	env := EnvStaging
	switch strings.ToUpper(strings.TrimSpace(os.Getenv("SHOPEE_ENV"))) {
	case "PRODUCTION", "PROD", "LIVE":
		env = EnvProduction
	}

	activeID, activeKey := fallbackID, fallbackKey
	if env == EnvProduction {
		if prodID > 0 && prodKey != "" {
			activeID, activeKey = prodID, prodKey
		}
	} else {
		if stagingID > 0 && stagingKey != "" {
			activeID, activeKey = stagingID, stagingKey
		}
	}

	status := AppStatusInDevelopment
	switch strings.ToUpper(strings.TrimSpace(os.Getenv("SHOPEE_APP_STATUS"))) {
	case "TESTING", "SANDBOX":
		status = AppStatusTesting
	case "LIVE", "PRODUCTION", "APPROVED":
		status = AppStatusLive
	}

	prodURL := strings.TrimSpace(os.Getenv("SHOPEE_PRODUCTION_BASE_URL"))
	if prodURL == "" {
		prodURL = DefaultProductionBaseURL
	}
	stagingURL := strings.TrimSpace(os.Getenv("SHOPEE_STAGING_BASE_URL"))
	if stagingURL == "" {
		stagingURL = DefaultStagingBaseURL
	}
	callbackURL := strings.TrimSpace(os.Getenv("SHOPEE_REDIRECT_URL"))
	if callbackURL == "" {
		callbackURL = "http://localhost:5000/api/v1/integrations/shopee/callback"
	}

	var perms []string
	for _, p := range strings.Split(os.Getenv("SHOPEE_GRANTED_PERMISSIONS"), ",") {
		if p = strings.TrimSpace(p); p != "" {
			perms = append(perms, p)
		}
	}

	return AppConfig{
		PartnerID:            activeID,
		partnerKey:           activeKey,
		StagingPartnerID:     stagingID,
		stagingPartnerKey:    stagingKey,
		ProductionPartnerID:  prodID,
		productionPartnerKey: prodKey,
		Environment:          env,
		ProductionBaseURL:    prodURL,
		StagingBaseURL:       stagingURL,
		CallbackURL:          callbackURL,
		ApplicationStatus:    status,
		GrantedPermissions:   perms,
		Disabled:             IsDisabledFromEnv(),
	}
}
