package repositories

import (
	"context"
	"time"
)

// AuditEntry is one audit record. Details must not contain credentials or
// personal data beyond identifiers.
type AuditEntry struct {
	MerchantID    string
	ActorUserID   string
	ActorType     string // USER, SYSTEM, PROVIDER
	Action        string
	EntityType    string
	EntityID      string // UUID or empty
	CorrelationID string // UUID or empty
	Details       map[string]any
}

// AuditLogView is one stored audit row returned to GET /api/v1/audit-logs.
type AuditLogView struct {
	ID            string         `json:"id"`
	CreatedAt     time.Time      `json:"created_at"`
	ActorUserID   string         `json:"actor_user_id,omitempty"`
	ActorEmail    string         `json:"actor_email,omitempty"`
	ActorRole     string         `json:"actor_role,omitempty"`
	ActorType     string         `json:"actor_type"`
	Action        string         `json:"action"`
	EntityType    string         `json:"entity_type"`
	EntityID      string         `json:"entity_id,omitempty"`
	CorrelationID string         `json:"correlation_id,omitempty"`
	BeforeState   map[string]any `json:"before_state"`
	AfterState    map[string]any `json:"after_state"`
}

type AuditRepository interface {
	Record(ctx context.Context, e AuditEntry) error
}
