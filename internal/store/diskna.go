package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Bestbow35/rackward/internal/model"
)

// Guests whose disk usage is not applicable (decision 0177).

func (s *Store) diskNA(ctx context.Context) (map[string]bool, error) {
	out := map[string]bool{}
	err := s.each(ctx, "guests whose disk usage is not applicable", `SELECT device_id FROM guest_disk_na`, func(rows *sql.Rows) error {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		out[id] = true
		return nil
	})
	return out, err
}

// SetDiskNA says that disk usage of these guests is not applicable, or that it is again. All of them or none.
// Turning it on also drops any filesystem health items already stored for them, so Health stops counting them
// before the next cycle.
func (s *Store) SetDiskNA(ctx context.Context, devices []string, na bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range devices {
		if na {
			_, err = tx.ExecContext(ctx, `INSERT INTO guest_disk_na (device_id, created_at) VALUES (?, ?)
				ON CONFLICT (device_id) DO NOTHING`, id, ts(time.Now()))
			if err == nil {
				_, err = tx.ExecContext(ctx, `DELETE FROM health WHERE device_id = ? AND kind = ?`, id, string(model.HealthFilesystem))
			}
		} else {
			_, err = tx.ExecContext(ctx, `DELETE FROM guest_disk_na WHERE device_id = ?`, id)
		}
		if err != nil {
			return fmt.Errorf("store: guest %s disk usage not applicable: %w", id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	return nil
}
