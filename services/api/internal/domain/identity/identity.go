package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Permission is a capability granted to a merchant role.
type Permission string

const (
	PermMerchantManage        Permission = "merchant:manage"
	PermIntegrationsRead      Permission = "integrations:read"
	PermIntegrationsWrite     Permission = "integrations:write"
	PermMappingsRead          Permission = "mappings:read"
	PermMappingsWrite         Permission = "mappings:write"
	PermInventoryRead         Permission = "inventory:read"
	PermInventoryWrite        Permission = "inventory:write"
	PermSyncRead              Permission = "sync:read"
	PermSyncRun               Permission = "sync:run"
	PermReconciliationRead    Permission = "reconciliation:read"
	PermReconciliationWrite   Permission = "reconciliation:write"
	PermReconciliationApprove Permission = "reconciliation:approve"
	PermLogsRead              Permission = "logs:read"
	PermCatalogRead           Permission = "catalog:read"
	PermCatalogWrite          Permission = "catalog:write"
)

// PROViO product suite module codes granted per member.
const (
	ModulePROVIO   = "PROVIO"
	ModuleCommerce = "COMMERCE"
	ModuleProcure  = "PROCURE"
	ModuleInsight  = "INSIGHT"
	ModuleGrowth   = "GROWTH"
	ModuleFinance  = "FINANCE"
)

var ErrInvalidModules = errors.New("pilih minimal satu modul PROViO (Inventory, Commerce, Procure, Insight, Growth, atau Finance)")

// AllModules returns all PROViO product modules in canonical display order.
func AllModules() []string {
	return []string{ModulePROVIO, ModuleCommerce, ModuleProcure, ModuleInsight, ModuleGrowth, ModuleFinance}
}

// NormalizeModules validates and canonicalizes a list of PROViO module codes.
// If raw is empty/nil and defaultAll is true, all 6 modules are returned.
func NormalizeModules(raw []string, defaultAll bool) ([]string, error) {
	if len(raw) == 0 {
		if defaultAll {
			return AllModules(), nil
		}
		return nil, ErrInvalidModules
	}
	seen := map[string]bool{}
	for _, m := range raw {
		up := strings.ToUpper(strings.TrimSpace(m))
		switch up {
		case ModulePROVIO, ModuleCommerce, ModuleProcure, ModuleInsight, ModuleGrowth, ModuleFinance:
			seen[up] = true
		case "":
			continue
		default:
			return nil, fmt.Errorf("%w: modul %q tidak dikenali", ErrInvalidModules, m)
		}
	}
	out := make([]string, 0, 6)
	for _, canonical := range AllModules() {
		if seen[canonical] {
			out = append(out, canonical)
		}
	}
	if len(out) == 0 {
		return nil, ErrInvalidModules
	}
	return out, nil
}

// AugmentPermissionsForModules ensures that when a non-Owner role is explicitly
// granted PROViO PROVIO, PROViO Insight, PROViO Procure, or PROViO Growth access,
// the minimum read permissions required to render that suite's overview/menus are included.
func AugmentPermissionsForModules(perms []Permission, allowedModules []string) []Permission {
	set := make(map[Permission]struct{}, len(perms)+6)
	for _, p := range perms {
		set[p] = struct{}{}
	}
	modSet := make(map[string]bool, len(allowedModules))
	for _, m := range allowedModules {
		modSet[strings.ToUpper(strings.TrimSpace(m))] = true
	}
	if modSet[ModulePROVIO] {
		set[PermIntegrationsRead] = struct{}{}
		set[PermInventoryRead] = struct{}{}
		set[PermCatalogRead] = struct{}{}
		set[PermSyncRead] = struct{}{}
		set[PermMappingsRead] = struct{}{}
	}
	if modSet[ModuleInsight] {
		set[PermIntegrationsRead] = struct{}{}
		set[PermInventoryRead] = struct{}{}
		set[PermCatalogRead] = struct{}{}
		set[PermSyncRead] = struct{}{}
	}
	if modSet[ModuleGrowth] {
		set[PermIntegrationsRead] = struct{}{}
		set[PermInventoryRead] = struct{}{}
		set[PermCatalogRead] = struct{}{}
	}
	if modSet[ModuleCommerce] {
		set[PermIntegrationsRead] = struct{}{}
		set[PermInventoryRead] = struct{}{}
		set[PermCatalogRead] = struct{}{}
		set[PermMappingsRead] = struct{}{}
	}
	if modSet[ModuleProcure] || modSet[ModuleFinance] {
		set[PermIntegrationsRead] = struct{}{}
		set[PermInventoryRead] = struct{}{}
		set[PermCatalogRead] = struct{}{}
	}
	return slices.Sorted(maps.Keys(set))
}

// StoreAccessScope defines whether a Seller member can view all Stores or only
// an explicit allowlist of Store IDs/codes.
type StoreAccessScope string

const (
	StoreScopeAll      StoreAccessScope = "ALL_STORES"
	StoreScopeSelected StoreAccessScope = "SELECTED_STORES"
)

// Principal is an authenticated user acting within one Seller (tenant boundary).
type Principal struct {
	UserID            string
	MerchantID        string
	roleCode          string
	roleName          string
	permissions       map[Permission]struct{}
	storeScope        StoreAccessScope
	allowedStores     map[string]struct{}
	allowedStoreCodes []string
	allowedModules    map[string]struct{}
	deniedFeatures    []string // features turned off inside the allowed modules
	// planModules is the set of modules the Seller's subscription plan grants.
	// nil means the Seller has no plan and is not restricted by one. It applies
	// to every role, owners included.
	planModules map[string]struct{}
}

func NewPrincipal(userID, merchantID string, perms []Permission) Principal {
	set := make(map[Permission]struct{}, len(perms))
	for _, p := range perms {
		set[p] = struct{}{}
	}
	mods := map[string]struct{}{
		ModulePROVIO:   {},
		ModuleCommerce: {},
		ModuleProcure:  {},
		ModuleInsight:  {},
		ModuleGrowth:   {},
		ModuleFinance:  {},
	}
	return Principal{
		UserID:         userID,
		MerchantID:     merchantID,
		permissions:    set,
		storeScope:     StoreScopeAll,
		allowedModules: mods,
	}
}

// WithRole attaches the resolved role code and display name to the Principal.
func (p Principal) WithRole(code, name string) Principal {
	p.roleCode = strings.ToUpper(strings.TrimSpace(code))
	p.roleName = strings.TrimSpace(name)
	return p
}

func (p Principal) RoleCode() string {
	if p.roleCode != "" {
		return p.roleCode
	}
	if p.Can(PermMerchantManage) {
		return "OWNER"
	}
	return "MEMBER"
}

func (p Principal) RoleName() string {
	if p.roleName != "" {
		return p.roleName
	}
	if _, name, _, ok := RoleDefinition(p.RoleCode()); ok {
		return name
	}
	if p.Can(PermMerchantManage) {
		return "Owner"
	}
	return "Member"
}

// IsOwner reports whether the Principal is the Seller Owner (or holds merchant:manage).
func (p Principal) IsOwner() bool {
	return p.RoleCode() == "OWNER" || p.Can(PermMerchantManage)
}

func (p Principal) StoreScope() StoreAccessScope {
	if p.storeScope == StoreScopeSelected {
		return StoreScopeSelected
	}
	return StoreScopeAll
}

func (p Principal) AllowedStoreCodes() []string {
	return append([]string{}, p.allowedStoreCodes...)
}

// WithSelectedStores restricts a Principal to an explicit list of Store IDs or codes.
func (p Principal) WithSelectedStores(storeIDs []string) Principal {
	allowed := make(map[string]struct{}, len(storeIDs)*2)
	for _, raw := range storeIDs {
		id := strings.TrimSpace(raw)
		if id != "" {
			allowed[id] = struct{}{}
			allowed[strings.ToUpper(id)] = struct{}{}
			allowed[strings.ToLower(id)] = struct{}{}
		}
	}
	p.storeScope = StoreScopeSelected
	p.allowedStores = allowed
	return p
}

// AllowedStoreIDs returns the canonical UUIDs of stores permitted for a SELECTED_STORES
// Principal (sorted deterministically). Returns nil for ALL_STORES Principals.
func (p Principal) AllowedStoreIDs() []string {
	if p.storeScope != StoreScopeSelected {
		return nil
	}
	seen := make(map[string]struct{}, len(p.allowedStores))
	for k := range p.allowedStores {
		low := strings.ToLower(strings.TrimSpace(k))
		if isStrictUUID(low) {
			seen[low] = struct{}{}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// AllowedStoreRefs returns all normalized store identifiers (UUIDs + uppercase store codes)
// permitted for a SELECTED_STORES Principal. Returns nil for ALL_STORES Principals.
func (p Principal) AllowedStoreRefs() []string {
	if p.storeScope != StoreScopeSelected {
		return nil
	}
	seen := make(map[string]struct{}, len(p.allowedStores)+len(p.allowedStoreCodes))
	for _, id := range p.AllowedStoreIDs() {
		seen[id] = struct{}{}
	}
	for _, code := range p.allowedStoreCodes {
		up := strings.ToUpper(strings.TrimSpace(code))
		if up != "" {
			seen[up] = struct{}{}
		}
	}
	for k := range p.allowedStores {
		t := strings.TrimSpace(k)
		if t == "" {
			continue
		}
		if isStrictUUID(strings.ToLower(t)) {
			seen[strings.ToLower(t)] = struct{}{}
		} else {
			seen[strings.ToUpper(t)] = struct{}{}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

func isStrictUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < 36; i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

// WithAllowedStoreCodes records the human-readable store codes for /api/v1/me.
func (p Principal) WithAllowedStoreCodes(codes []string) Principal {
	cleaned := make([]string, 0, len(codes))
	for _, c := range codes {
		if t := strings.TrimSpace(c); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	p.allowedStoreCodes = cleaned
	return p
}

// WithAllowedModules restricts a Principal to the specified PROViO product modules.
// Owners always retain access to all 3 modules.
func (p Principal) WithAllowedModules(modules []string) Principal {
	if p.IsOwner() {
		p.allowedModules = map[string]struct{}{
			ModulePROVIO:   {},
			ModuleCommerce: {},
			ModuleProcure:  {},
			ModuleInsight:  {},
			ModuleGrowth:   {},
			ModuleFinance:  {},
		}
		return p
	}
	norm, err := NormalizeModules(modules, true)
	if err != nil {
		norm = AllModules()
	}
	set := make(map[string]struct{}, len(norm))
	for _, m := range norm {
		set[m] = struct{}{}
	}
	p.allowedModules = set
	return p
}

// WithPlanModules limits the Principal to the modules of the Seller's
// subscription plan, on top of any per-member restriction.
func (p Principal) WithPlanModules(modules []string) Principal {
	set := make(map[string]struct{}, len(modules))
	for _, m := range modules {
		set[strings.ToUpper(strings.TrimSpace(m))] = struct{}{}
	}
	p.planModules = set
	return p
}

func (p Principal) planAllows(module string) bool {
	if p.planModules == nil {
		return true
	}
	_, ok := p.planModules[strings.ToUpper(strings.TrimSpace(module))]
	return ok
}

// CanAccessModule reports whether the Principal may access the given PROViO module.
func (p Principal) CanAccessModule(module string) bool {
	if !p.planAllows(module) {
		return false
	}
	if p.IsOwner() {
		return true
	}
	if len(p.allowedModules) == 0 {
		return true
	}
	_, ok := p.allowedModules[strings.ToUpper(strings.TrimSpace(module))]
	return ok
}

// CanAccessAnyModule reports whether the Principal may access at least one of modules.
func (p Principal) CanAccessAnyModule(modules ...string) bool {
	for _, m := range modules {
		if p.CanAccessModule(m) {
			return true
		}
	}
	return false
}

// AllowedModules returns the Principal's permitted PROViO modules in canonical order.
func (p Principal) AllowedModules() []string {
	out := make([]string, 0, 6)
	for _, m := range AllModules() {
		if p.CanAccessModule(m) {
			out = append(out, m)
		}
	}
	return out
}

// CanAccessStore reports whether the Principal is authorized to access the given
// Store within their Seller tenant. Empty storeID represents consolidated "All Stores".
func (p Principal) CanAccessStore(storeID string) bool {
	if p.storeScope != StoreScopeSelected {
		return true
	}
	trimmed := strings.TrimSpace(storeID)
	if trimmed == "" || strings.EqualFold(trimmed, "ALL") || strings.EqualFold(trimmed, "ALL_STORES") {
		return false
	}
	if _, ok := p.allowedStores[trimmed]; ok {
		return true
	}
	if _, ok := p.allowedStores[strings.ToUpper(trimmed)]; ok {
		return true
	}
	if _, ok := p.allowedStores[strings.ToLower(trimmed)]; ok {
		return true
	}
	for _, c := range p.allowedStoreCodes {
		if strings.EqualFold(c, trimmed) {
			return true
		}
	}
	return false
}

// Can reports whether the principal holds perm. Access is denied by default.
func (p Principal) Can(perm Permission) bool {
	_, ok := p.permissions[perm]
	return ok
}

// Permissions returns the granted permissions in sorted order.
func (p Principal) Permissions() []Permission {
	return slices.Sorted(maps.Keys(p.permissions))
}

const sessionTokenBytes = 32

// NewSessionToken returns a random opaque token for the client and its SHA-256
// hash for storage. Only the hash is persisted.
func NewSessionToken() (raw string, hash string, err error) {
	b := make([]byte, sessionTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("session token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, HashSessionToken(raw), nil
}

// HashSessionToken returns the storage form of a raw session token.
func HashSessionToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// AllPermissions lists every permission; it is granted exclusively to a Seller Owner.
func AllPermissions() []Permission {
	return []Permission{
		PermMerchantManage, PermIntegrationsRead, PermIntegrationsWrite,
		PermMappingsRead, PermMappingsWrite, PermInventoryRead, PermInventoryWrite,
		PermSyncRead, PermSyncRun, PermReconciliationRead, PermReconciliationWrite, PermReconciliationApprove,
		PermLogsRead, PermCatalogRead, PermCatalogWrite,
	}
}

// OperationalAdminPermissions lists all operational permissions WITHOUT PermMerchantManage,
// ensuring invited admins never receive Owner-level RBAC & Approval governance access.
func OperationalAdminPermissions() []Permission {
	return []Permission{
		PermIntegrationsRead, PermIntegrationsWrite,
		PermMappingsRead, PermMappingsWrite, PermInventoryRead, PermInventoryWrite,
		PermSyncRead, PermSyncRun, PermReconciliationRead, PermReconciliationWrite, PermReconciliationApprove,
		PermLogsRead, PermCatalogRead, PermCatalogWrite,
	}
}

// IsOwnerRoleCode reports whether rawCode represents the Seller Owner role.
func IsOwnerRoleCode(rawCode string) bool {
	up := strings.ToUpper(strings.TrimSpace(rawCode))
	return up == "OWNER" || up == "BUSINESS_OWNER"
}

// RoleDefinition returns the canonical code, display name, and least-privilege
// permissions for standard enterprise RBAC roles. Only OWNER receives PermMerchantManage.
func RoleDefinition(rawCode string) (code string, name string, perms []Permission, ok bool) {
	switch strings.ToUpper(strings.TrimSpace(rawCode)) {
	case "OWNER", "BUSINESS_OWNER":
		return "OWNER", "Owner", AllPermissions(), true
	case "SUPER_ADMIN", "OPERATIONS_ADMIN":
		return "SUPER_ADMIN", "Operations Admin", OperationalAdminPermissions(), true
	case "INVENTORY_MANAGER":
		return "INVENTORY_MANAGER", "Inventory Manager", []Permission{
			PermIntegrationsRead, PermMappingsRead, PermMappingsWrite,
			PermInventoryRead, PermInventoryWrite, PermSyncRead, PermSyncRun,
			PermReconciliationRead, PermReconciliationWrite, PermReconciliationApprove,
			PermLogsRead, PermCatalogRead, PermCatalogWrite,
		}, true
	case "PURCHASING_MANAGER":
		return "PURCHASING_MANAGER", "Purchasing Manager", []Permission{
			PermIntegrationsRead, PermInventoryRead, PermInventoryWrite,
			PermCatalogRead, PermCatalogWrite, PermReconciliationRead,
			PermReconciliationApprove, PermLogsRead,
		}, true
	case "PURCHASING_STAFF":
		return "PURCHASING_STAFF", "Purchasing Staff", []Permission{
			PermIntegrationsRead, PermInventoryRead, PermInventoryWrite, PermCatalogRead,
		}, true
	case "WAREHOUSE_MANAGER":
		return "WAREHOUSE_MANAGER", "Warehouse Manager", []Permission{
			PermInventoryRead, PermInventoryWrite, PermSyncRead, PermSyncRun,
			PermReconciliationRead, PermReconciliationWrite, PermReconciliationApprove,
			PermLogsRead, PermCatalogRead,
		}, true
	case "WAREHOUSE_STAFF":
		return "WAREHOUSE_STAFF", "Warehouse Staff", []Permission{
			PermInventoryRead, PermInventoryWrite, PermCatalogRead,
		}, true
	case "INVENTORY_ANALYST":
		return "INVENTORY_ANALYST", "Inventory Analyst", []Permission{
			PermIntegrationsRead, PermMappingsRead, PermInventoryRead,
			PermSyncRead, PermReconciliationRead, PermCatalogRead, PermLogsRead,
		}, true
	case "FINANCE_MANAGER":
		return "FINANCE_MANAGER", "Finance Manager", []Permission{
			PermIntegrationsRead, PermInventoryRead, PermReconciliationRead,
			PermReconciliationApprove, PermCatalogRead, PermCatalogWrite, PermLogsRead,
		}, true
	case "AUDITOR":
		return "AUDITOR", "Auditor", []Permission{
			PermIntegrationsRead, PermMappingsRead, PermInventoryRead,
			PermSyncRead, PermReconciliationRead, PermCatalogRead, PermLogsRead,
		}, true
	default:
		return "", "", nil, false
	}
}
