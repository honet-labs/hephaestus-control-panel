package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go-hephaestus/internal/core/domain"
	"go-hephaestus/internal/database"
)

type UserRepository struct{}

func NewUserRepository() *UserRepository {
	return &UserRepository{}
}

func (r *UserRepository) GetByUsername(ctx context.Context, username string) (*domain.User, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}

	query := `SELECT u.id, u.username, u.password_hash, u.role, u.force_password_change, u.created_at,
                     COALESCE(sr.permissions, '{}'::jsonb),
                     u.mfa_enabled, COALESCE(u.mfa_secret, ''), u.mfa_last_step,
                     COALESCE(u.email, ''), COALESCE(u.email_verified, false)
              FROM users u
              LEFT JOIN system_roles sr ON LOWER(u.role) = LOWER(sr.name)
              WHERE LOWER(u.username) = LOWER($1)`
	row := pool.QueryRow(ctx, query, strings.TrimSpace(username))

	var u domain.User
	var rawPerms []byte
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.ForcePasswordChange, &u.CreatedAt, &rawPerms, &u.MFAEnabled, &u.MFASecret, &u.MFALastStep, &u.Email, &u.EmailVerified); err != nil {
		return nil, err
	}

	u.Permissions = make(map[string]string)
	if len(rawPerms) > 0 {
		_ = json.Unmarshal(rawPerms, &u.Permissions)
	}
	if u.IsAdmin() || domain.IsAdminRole(u.Role) {
		u.Permissions["*"] = "manage"
	}

	return &u, nil
}

func (r *UserRepository) GetByID(ctx context.Context, id int) (*domain.User, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}

	query := `SELECT u.id, u.username, u.password_hash, u.role, u.force_password_change, u.created_at,
                     COALESCE(sr.permissions, '{}'::jsonb),
                     u.mfa_enabled, COALESCE(u.mfa_secret, ''), u.mfa_last_step,
                     COALESCE(u.email, ''), COALESCE(u.email_verified, false)
              FROM users u
              LEFT JOIN system_roles sr ON LOWER(u.role) = LOWER(sr.name)
              WHERE u.id = $1`
	row := pool.QueryRow(ctx, query, id)

	var u domain.User
	var rawPerms []byte
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.ForcePasswordChange, &u.CreatedAt, &rawPerms, &u.MFAEnabled, &u.MFASecret, &u.MFALastStep, &u.Email, &u.EmailVerified); err != nil {
		return nil, err
	}

	u.Permissions = make(map[string]string)
	if len(rawPerms) > 0 {
		_ = json.Unmarshal(rawPerms, &u.Permissions)
	}
	if u.IsAdmin() || domain.IsAdminRole(u.Role) {
		u.Permissions["*"] = "manage"
	}

	return &u, nil
}

func (r *UserRepository) List(ctx context.Context) ([]domain.User, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}

	rows, err := pool.Query(ctx, `SELECT u.id, u.username, u.role, u.force_password_change, u.created_at,
                                         COALESCE(sr.permissions, '{}'::jsonb), u.mfa_enabled,
                                         COALESCE(u.email, ''), COALESCE(u.email_verified, false)
                                  FROM users u
                                  LEFT JOIN system_roles sr ON LOWER(u.role) = LOWER(sr.name)
                                  ORDER BY u.id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []domain.User
	for rows.Next() {
		var u domain.User
		var rawPerms []byte
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.ForcePasswordChange, &u.CreatedAt, &rawPerms, &u.MFAEnabled, &u.Email, &u.EmailVerified); err != nil {
			return nil, err
		}
		u.Permissions = make(map[string]string)
		if len(rawPerms) > 0 {
			_ = json.Unmarshal(rawPerms, &u.Permissions)
		}
		if u.IsAdmin() || domain.IsAdminRole(u.Role) {
			u.Permissions["*"] = "manage"
		}
		users = append(users, u)
	}
	return users, nil
}

func (r *UserRepository) Create(ctx context.Context, username, passwordHash, role string, forceChange bool, email ...string) (*domain.User, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}

	mail := ""
	if len(email) > 0 {
		mail = strings.TrimSpace(email[0])
	}
	query := `INSERT INTO users (username, password_hash, role, force_password_change, email) 
              VALUES ($1, $2, $3, $4, $5) RETURNING id, created_at`
	var u domain.User
	u.Username = username
	u.Role = role
	u.Email = mail
	u.ForcePasswordChange = forceChange
	err = pool.QueryRow(ctx, query, username, passwordHash, role, forceChange, mail).Scan(&u.ID, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *UserRepository) UpdatePassword(ctx context.Context, id int, passwordHash string, forceChange bool) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `UPDATE users SET password_hash = $1, force_password_change = $2 WHERE id = $3`, passwordHash, forceChange, id); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM user_sessions WHERE user_id = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *UserRepository) UpdateUser(ctx context.Context, id int, username string, passwordHash string, role string, forceChange *bool, email ...string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}

	mail := ""
	if len(email) > 0 {
		mail = strings.TrimSpace(email[0])
	}
	query := `UPDATE users SET 
		username = COALESCE(NULLIF($1, ''), username),
		role = COALESCE(NULLIF($2, ''), role),
		password_hash = CASE WHEN $3 <> '' THEN $3 ELSE password_hash END,
		force_password_change = COALESCE($4, force_password_change),
		email = COALESCE(NULLIF($6, ''), email),
		email_verified = CASE WHEN NULLIF($6, '') IS NOT NULL AND COALESCE($6, '') <> COALESCE(email, '') THEN false ELSE email_verified END
		WHERE id = $5`

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	res, err := tx.Exec(ctx, query, strings.TrimSpace(username), strings.TrimSpace(role), passwordHash, forceChange, id, mail)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}
	if passwordHash != "" {
		if _, err := tx.Exec(ctx, `DELETE FROM user_sessions WHERE user_id = $1`, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (r *UserRepository) Delete(ctx context.Context, id int) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}

	_, err = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
	return err
}

// Session methods
func (r *UserRepository) CreateSession(ctx context.Context, userID int, tokenHash string, duration time.Duration) (*domain.UserSession, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}

	expiresAt := time.Now().Add(duration)
	var s domain.UserSession
	s.UserID = userID
	s.Token = tokenHash
	s.ExpiresAt = expiresAt

	query := `INSERT INTO user_sessions (user_id, token, expires_at) VALUES ($1, $2, $3) RETURNING id, created_at`
	err = pool.QueryRow(ctx, query, userID, tokenHash, expiresAt).Scan(&s.ID, &s.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *UserRepository) GetSessionByToken(ctx context.Context, tokenHash string) (*domain.UserSession, *domain.User, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, nil, err
	}

	query := `SELECT s.id, s.user_id, s.token, s.expires_at, s.created_at,
                     u.id, u.username, u.role, u.force_password_change, u.created_at,
                     COALESCE(sr.permissions, '{}'::jsonb)
              FROM user_sessions s
              JOIN users u ON s.user_id = u.id
              LEFT JOIN system_roles sr ON LOWER(u.role) = LOWER(sr.name)
              WHERE s.token = $1 AND s.expires_at > NOW()
                AND s.created_at > NOW() - INTERVAL '30 days'`
	row := pool.QueryRow(ctx, query, tokenHash)

	var s domain.UserSession
	var u domain.User
	var rawPerms []byte
	err = row.Scan(&s.ID, &s.UserID, &s.Token, &s.ExpiresAt, &s.CreatedAt,
		&u.ID, &u.Username, &u.Role, &u.ForcePasswordChange, &u.CreatedAt, &rawPerms)
	if err != nil {
		return nil, nil, err
	}

	u.Permissions = make(map[string]string)
	if len(rawPerms) > 0 {
		_ = json.Unmarshal(rawPerms, &u.Permissions)
	}
	if u.IsAdmin() || domain.IsAdminRole(u.Role) {
		u.Permissions["*"] = "manage"
	}

	return &s, &u, nil
}

func (r *UserRepository) DeleteSession(ctx context.Context, tokenHash string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `DELETE FROM user_sessions WHERE token = $1`, tokenHash)
	return err
}

func (r *UserRepository) DeleteUserSessions(ctx context.Context, userID int) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `DELETE FROM user_sessions WHERE user_id = $1`, userID)
	return err
}

func (r *UserRepository) CleanExpiredSessions(ctx context.Context) (int64, error) {
	pool, err := database.GetPool()
	if err != nil {
		return 0, err
	}
	res, err := pool.Exec(ctx, `DELETE FROM user_sessions WHERE expires_at < NOW()`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected(), nil
}

// Activity Log methods
func (r *UserRepository) LogActivity(ctx context.Context, module, action, details, status string, userID *int, ipAddress ...string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}

	ip := ""
	if len(ipAddress) > 0 && ipAddress[0] != "" {
		ip = ipAddress[0]
	} else if ctxIp, ok := ctx.Value(domain.ClientIPContextKey{}).(string); ok {
		ip = ctxIp
	}

	_, err = pool.Exec(ctx, `INSERT INTO activity_logs (module, action, details, status, user_id, ip_address) VALUES ($1, $2, $3, $4, $5, $6)`,
		module, action, details, status, userID, ip)
	return err
}

func (r *UserRepository) ListActivityLogs(ctx context.Context, limit, offset int) ([]domain.ActivityLog, int, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, 0, err
	}

	var count int
	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM activity_logs`).Scan(&count)

	query := `SELECT l.id, l.timestamp, l.module, l.action, l.details, l.status, l.user_id, u.username, COALESCE(l.ip_address, '')
              FROM activity_logs l
              LEFT JOIN users u ON l.user_id = u.id
              ORDER BY l.timestamp DESC LIMIT $1 OFFSET $2`
	rows, err := pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var logs []domain.ActivityLog
	for rows.Next() {
		var l domain.ActivityLog
		if err := rows.Scan(&l.ID, &l.Timestamp, &l.Module, &l.Action, &l.Details, &l.Status, &l.UserID, &l.Username, &l.IPAddress); err != nil {
			return nil, 0, err
		}
		logs = append(logs, l)
	}
	return logs, count, nil
}

// PruneOldActivityLogs deletes activity logs older than retentionDays (default: 60 days) to prevent unbounded table growth
func (r *UserRepository) PruneOldActivityLogs(ctx context.Context, retentionDays int) (int64, error) {
	pool, err := database.GetPool()
	if err != nil {
		return 0, err
	}
	if retentionDays <= 0 {
		retentionDays = 60
	}

	query := `DELETE FROM activity_logs WHERE timestamp < NOW() - ($1 || ' days')::INTERVAL`
	tag, err := pool.Exec(ctx, query, retentionDays)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ==============================================================================
// SYSTEM ROLES & PERMISSIONS REPOSITORY
// ==============================================================================

func (r *UserRepository) ListRoles(ctx context.Context) ([]domain.SystemRole, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}

	rows, err := pool.Query(ctx, `SELECT id, name, description, is_default, permissions, created_at FROM system_roles ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var roles []domain.SystemRole
	for rows.Next() {
		var role domain.SystemRole
		var rawPerms []byte
		if err := rows.Scan(&role.ID, &role.Name, &role.Description, &role.IsDefault, &rawPerms, &role.CreatedAt); err != nil {
			return nil, err
		}
		role.Permissions = make(map[string]string)
		if len(rawPerms) > 0 {
			_ = json.Unmarshal(rawPerms, &role.Permissions)
		}
		roles = append(roles, role)
	}
	return roles, nil
}

func (r *UserRepository) GetRoleByName(ctx context.Context, name string) (*domain.SystemRole, error) {
	pool, err := database.GetPool()
	if err != nil {
		return nil, err
	}

	row := pool.QueryRow(ctx, `SELECT id, name, description, is_default, permissions, created_at FROM system_roles WHERE LOWER(name) = LOWER($1)`, name)
	var role domain.SystemRole
	var rawPerms []byte
	if err := row.Scan(&role.ID, &role.Name, &role.Description, &role.IsDefault, &rawPerms, &role.CreatedAt); err != nil {
		return nil, err
	}
	role.Permissions = make(map[string]string)
	if len(rawPerms) > 0 {
		_ = json.Unmarshal(rawPerms, &role.Permissions)
	}
	return &role, nil
}

func (r *UserRepository) SaveRole(ctx context.Context, role *domain.SystemRole) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}

	if role.Permissions == nil {
		role.Permissions = make(map[string]string)
	}
	rawPerms, err := json.Marshal(role.Permissions)
	if err != nil {
		return err
	}

	if role.ID > 0 {
		_, err = pool.Exec(ctx, `UPDATE system_roles SET name = $1, description = $2, permissions = $3 WHERE id = $4`,
			role.Name, role.Description, rawPerms, role.ID)
	} else {
		err = pool.QueryRow(ctx, `INSERT INTO system_roles (name, description, is_default, permissions) VALUES ($1, $2, $3, $4) RETURNING id, created_at`,
			role.Name, role.Description, role.IsDefault, rawPerms).Scan(&role.ID, &role.CreatedAt)
	}
	return err
}

func (r *UserRepository) DeleteRole(ctx context.Context, id int) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}

	// Prevent deleting built-in default roles
	var isDefault bool
	err = pool.QueryRow(ctx, `SELECT is_default FROM system_roles WHERE id = $1`, id).Scan(&isDefault)
	if err != nil {
		return err
	}
	if isDefault {
		return fmt.Errorf("cannot delete built-in default role")
	}

	_, err = pool.Exec(ctx, `DELETE FROM system_roles WHERE id = $1`, id)
	return err
}

func (r *UserRepository) UpdateUserRole(ctx context.Context, userID int, role string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `UPDATE users SET role = $1 WHERE id = $2`, role, userID)
	return err
}

// ==================== MFA ====================

func (r *UserRepository) SetPendingMFASecret(ctx context.Context, id int, secret string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `UPDATE users SET mfa_secret = $1, mfa_enabled = false, mfa_last_step = 0 WHERE id = $2`, secret, id)
	return err
}

func (r *UserRepository) EnableMFA(ctx context.Context, id int, step int64) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `UPDATE users SET mfa_enabled = true, mfa_last_step = $1 WHERE id = $2 AND COALESCE(mfa_secret, '') <> ''`, step, id)
	return err
}

func (r *UserRepository) DisableMFA(ctx context.Context, id int) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `UPDATE users SET mfa_enabled = false, mfa_secret = '', mfa_last_step = 0 WHERE id = $1`, id)
	return err
}

func (r *UserRepository) UpdateMFALastStep(ctx context.Context, id int, step int64) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `UPDATE users SET mfa_last_step = $1 WHERE id = $2`, step, id)
	return err
}

// ==================== Email verification ====================

func (r *UserRepository) SetEmail(ctx context.Context, id int, email string) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `UPDATE users SET email = $1, email_verified = false WHERE id = $2`, strings.TrimSpace(email), id)
	return err
}

func (r *UserRepository) CreateEmailToken(ctx context.Context, userID int, tokenHash string, duration time.Duration) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	// Only one active token per user.
	if _, err := pool.Exec(ctx, `DELETE FROM email_tokens WHERE user_id = $1 AND used_at IS NULL`, userID); err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `INSERT INTO email_tokens (user_id, token, expires_at) VALUES ($1, $2, $3)`, userID, tokenHash, time.Now().Add(duration))
	return err
}

// ConsumeEmailToken marks the token used and returns the owning user ID. Returns 0 if invalid/expired/used.
func (r *UserRepository) ConsumeEmailToken(ctx context.Context, tokenHash string) (int, error) {
	pool, err := database.GetPool()
	if err != nil {
		return 0, err
	}
	var userID int
	err = pool.QueryRow(ctx, `UPDATE email_tokens SET used_at = NOW()
		WHERE token = $1 AND used_at IS NULL AND expires_at > NOW()
		RETURNING user_id`, tokenHash).Scan(&userID)
	if err != nil {
		return 0, err
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET email_verified = true WHERE id = $1`, userID); err != nil {
		return 0, err
	}
	return userID, nil
}
