package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"go-hephaestus/internal/core/features"
	"go-hephaestus/internal/database"
)

// SynchronizeFeaturePermissions adds newly registered feature keys to stored
// roles. Without it a module added in a later release is missing from every
// role's JSONB permissions and can never be granted from Settings.
func (r *UserRepository) SynchronizeFeaturePermissions(ctx context.Context) error {
	pool, err := database.GetPool()
	if err != nil {
		return err
	}
	rows, err := pool.Query(ctx, `SELECT id, name, permissions FROM system_roles`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type roleUpdate struct {
		id    int
		perms []byte
	}
	var updates []roleUpdate
	for rows.Next() {
		var id int
		var name string
		var raw []byte
		if err := rows.Scan(&id, &name, &raw); err != nil {
			return err
		}
		perms := map[string]string{}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &perms); err != nil {
				return fmt.Errorf("role %q has invalid permissions JSON: %w", name, err)
			}
		}
		changed := false
		for key, perm := range features.DefaultsPerRole(name) {
			if _, ok := perms[key]; !ok {
				perms[key] = perm
				changed = true
			}
		}
		if !changed {
			continue
		}
		encoded, err := json.Marshal(perms)
		if err != nil {
			return err
		}
		updates = append(updates, roleUpdate{id: id, perms: encoded})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, u := range updates {
		if _, err := pool.Exec(ctx, `UPDATE system_roles SET permissions = $1 WHERE id = $2`, u.perms, u.id); err != nil {
			return err
		}
	}
	return nil
}
