package backoffice

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Role is a backoffice role with the menus it grants.
type Role struct {
	ID          string    `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	IsSystem    bool      `json:"is_system"`
	Menus       []string  `json:"menus"`
	AdminCount  int       `json:"admin_count"`
	CreatedAt   time.Time `json:"created_at"`
}

type RoleInput struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Menus       []string `json:"menus"`
}

var roleCodeRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,49}$`)

func normalizeMenus(in []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, m := range in {
		m = strings.TrimSpace(m)
		if m == "" || seen[m] {
			continue
		}
		if !validMenu(m) {
			return nil, invalid("Menu %q tidak dikenali.", m)
		}
		seen[m] = true
		out = append(out, m)
	}
	return out, nil
}

func (m *Module) ListRoles(ctx context.Context) ([]Role, error) {
	rows, err := m.pool.Query(ctx, `
		SELECT r.id::text, r.code, r.name, r.description, r.is_system,
		       COALESCE((SELECT array_agg(menu_code ORDER BY menu_code) FROM backoffice.role_menus x WHERE x.role_id = r.id), '{}'),
		       (SELECT count(*) FROM backoffice.admins a WHERE a.role_id = r.id), r.created_at
		FROM backoffice.roles r ORDER BY r.is_system DESC, r.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Role, error) {
		var r Role
		err := row.Scan(&r.ID, &r.Code, &r.Name, &r.Description, &r.IsSystem, &r.Menus, &r.AdminCount, &r.CreatedAt)
		if r.IsSystem {
			r.Menus = menuCodes()
		}
		return r, err
	})
}

func menuCodes() []string {
	out := []string{}
	for _, m := range AllMenus() {
		out = append(out, m.Code)
	}
	return out
}

func (m *Module) CreateRole(ctx context.Context, by Admin, in RoleInput) (string, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	if !roleCodeRe.MatchString(in.Code) {
		return "", invalid("Kode role hanya huruf kapital, angka, dan underscore (2-50 karakter).")
	}
	if in.Name == "" {
		return "", invalid("Nama role wajib diisi.")
	}
	menus, err := normalizeMenus(in.Menus)
	if err != nil {
		return "", err
	}
	var id string
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO backoffice.roles (code, name, description) VALUES ($1, $2, $3) RETURNING id::text`,
			in.Code, in.Name, strings.TrimSpace(in.Description)).Scan(&id); err != nil {
			return err
		}
		return setRoleMenus(ctx, tx, id, menus)
	})
	if err != nil {
		return "", mapPgErr(err)
	}
	m.Audit(ctx, by, "role.create", in.Code, strings.Join(menus, ","))
	return id, nil
}

func setRoleMenus(ctx context.Context, tx pgx.Tx, roleID string, menus []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM backoffice.role_menus WHERE role_id = $1`, roleID); err != nil {
		return err
	}
	if len(menus) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO backoffice.role_menus (role_id, menu_code) SELECT $1, unnest($2::text[])`, roleID, menus)
	return err
}

func (m *Module) systemRole(ctx context.Context, id string) (string, bool, error) {
	var code string
	var sys bool
	err := m.pool.QueryRow(ctx, `SELECT code, is_system FROM backoffice.roles WHERE id = $1`, id).Scan(&code, &sys)
	return code, sys, mapPgErr(err)
}

func (m *Module) UpdateRole(ctx context.Context, by Admin, id string, in RoleInput) error {
	code, sys, err := m.systemRole(ctx, id)
	if err != nil {
		return err
	}
	if sys {
		return invalid("Role sistem %s tidak dapat diubah.", code)
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return invalid("Nama role wajib diisi.")
	}
	menus, err := normalizeMenus(in.Menus)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, m.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE backoffice.roles SET name = $2, description = $3, updated_at = now() WHERE id = $1`,
			id, in.Name, strings.TrimSpace(in.Description)); err != nil {
			return err
		}
		return setRoleMenus(ctx, tx, id, menus)
	})
	if err != nil {
		return mapPgErr(err)
	}
	m.Audit(ctx, by, "role.update", code, strings.Join(menus, ","))
	return nil
}

func (m *Module) DeleteRole(ctx context.Context, by Admin, id string) error {
	code, sys, err := m.systemRole(ctx, id)
	if err != nil {
		return err
	}
	if sys {
		return invalid("Role sistem %s tidak dapat dihapus.", code)
	}
	var n int
	_ = m.pool.QueryRow(ctx, `SELECT count(*) FROM backoffice.admins WHERE role_id = $1`, id).Scan(&n)
	if n > 0 {
		return invalid("Role masih dipakai oleh %d admin. Pindahkan admin tersebut terlebih dahulu.", n)
	}
	if _, err := m.pool.Exec(ctx, `DELETE FROM backoffice.roles WHERE id = $1`, id); err != nil {
		return mapPgErr(err)
	}
	m.Audit(ctx, by, "role.delete", code, "")
	return nil
}

// ------------------------------------------------------------------ admins

type AdminInput struct {
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Password string `json:"password"`
	RoleID   string `json:"role_id"`
	Status   string `json:"status"`
}

func (m *Module) ListAdmins(ctx context.Context) ([]Admin, error) {
	rows, err := m.pool.Query(ctx, adminSelect+` ORDER BY (r.code = 'SUPER_ADMIN') DESC, a.created_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Admin, error) { return scanAdmin(row) })
}

func (m *Module) CreateAdmin(ctx context.Context, by Admin, in AdminInput) (string, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.FullName = strings.TrimSpace(in.FullName)
	if !strings.Contains(in.Email, "@") || len(in.Email) > 320 {
		return "", invalid("Email tidak valid.")
	}
	if in.FullName == "" {
		return "", invalid("Nama lengkap wajib diisi.")
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		return "", err
	}
	var id string
	err = m.pool.QueryRow(ctx, `INSERT INTO backoffice.admins (email, full_name, password_hash, role_id) VALUES ($1, $2, $3, $4) RETURNING id::text`,
		in.Email, in.FullName, hash, in.RoleID).Scan(&id)
	if err = mapPgErr(err); err != nil {
		if err == ErrConflict {
			return "", invalid("Email %s sudah terdaftar sebagai admin.", in.Email)
		}
		if err == ErrNotFound {
			return "", invalid("Role tidak ditemukan.")
		}
		return "", err
	}
	m.Audit(ctx, by, "admin.create", in.Email, "")
	return id, nil
}

// activeSuperAdmins counts active super admins other than excludeID.
func (m *Module) activeSuperAdmins(ctx context.Context, excludeID string) int {
	var n int
	_ = m.pool.QueryRow(ctx, `SELECT count(*) FROM backoffice.admins a JOIN backoffice.roles r ON r.id = a.role_id
		WHERE r.code = 'SUPER_ADMIN' AND a.status = 'ACTIVE' AND a.id <> $1`, excludeID).Scan(&n)
	return n
}

func (m *Module) UpdateAdmin(ctx context.Context, by Admin, id string, in AdminInput) error {
	target, err := m.adminByID(ctx, id)
	if err != nil {
		return err
	}
	in.FullName = strings.TrimSpace(in.FullName)
	if in.FullName == "" {
		return invalid("Nama lengkap wajib diisi.")
	}
	if in.Status != "ACTIVE" && in.Status != "DISABLED" {
		return invalid("Status harus ACTIVE atau DISABLED.")
	}
	var newRoleCode string
	if err := m.pool.QueryRow(ctx, `SELECT code FROM backoffice.roles WHERE id = $1`, in.RoleID).Scan(&newRoleCode); err != nil {
		return invalid("Role tidak ditemukan.")
	}
	losesSuper := target.IsSuperAdmin() && (newRoleCode != RoleSuperAdmin || in.Status != "ACTIVE")
	if id == by.ID && (in.Status != "ACTIVE" || in.RoleID != target.RoleID) {
		return invalid("Anda tidak dapat menonaktifkan atau mengubah role akun Anda sendiri.")
	}
	if losesSuper && m.activeSuperAdmins(ctx, id) == 0 {
		return invalid("Harus ada minimal satu Super Admin aktif.")
	}
	if _, err := m.pool.Exec(ctx, `UPDATE backoffice.admins SET full_name = $2, role_id = $3, status = $4, updated_at = now() WHERE id = $1`,
		id, in.FullName, in.RoleID, in.Status); err != nil {
		return mapPgErr(err)
	}
	if in.Status != "ACTIVE" {
		_, _ = m.pool.Exec(ctx, `UPDATE backoffice.sessions SET revoked_at = now() WHERE admin_id = $1 AND revoked_at IS NULL`, id)
	}
	m.Audit(ctx, by, "admin.update", target.Email, newRoleCode+" "+in.Status)
	return nil
}

func (m *Module) ResetAdminPassword(ctx context.Context, by Admin, id, password string) error {
	target, err := m.adminByID(ctx, id)
	if err != nil {
		return err
	}
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	if _, err := m.pool.Exec(ctx, `UPDATE backoffice.admins SET password_hash = $2, updated_at = now() WHERE id = $1`, id, hash); err != nil {
		return err
	}
	if id != by.ID {
		_, _ = m.pool.Exec(ctx, `UPDATE backoffice.sessions SET revoked_at = now() WHERE admin_id = $1 AND revoked_at IS NULL`, id)
	}
	m.Audit(ctx, by, "admin.reset_password", target.Email, "")
	return nil
}

func (m *Module) DeleteAdmin(ctx context.Context, by Admin, id string) error {
	if id == by.ID {
		return invalid("Anda tidak dapat menghapus akun Anda sendiri.")
	}
	target, err := m.adminByID(ctx, id)
	if err != nil {
		return err
	}
	if target.IsSuperAdmin() && m.activeSuperAdmins(ctx, id) == 0 {
		return invalid("Harus ada minimal satu Super Admin aktif.")
	}
	if _, err := m.pool.Exec(ctx, `DELETE FROM backoffice.admins WHERE id = $1`, id); err != nil {
		return mapPgErr(err)
	}
	m.Audit(ctx, by, "admin.delete", target.Email, "")
	return nil
}

// AuditEntry is one row of the backoffice audit log.
type AuditEntry struct {
	ID         int64     `json:"id"`
	AdminEmail string    `json:"admin_email"`
	Action     string    `json:"action"`
	Target     string    `json:"target"`
	Detail     string    `json:"detail"`
	CreatedAt  time.Time `json:"created_at"`
}

func (m *Module) ListAudit(ctx context.Context, limit int) ([]AuditEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := m.pool.Query(ctx, `SELECT id, admin_email, action, target, detail, created_at
		FROM backoffice.audit_logs ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AuditEntry])
}
