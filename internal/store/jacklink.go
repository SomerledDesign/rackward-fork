package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// FloorJackRef is the floor-plan wall jack a map wall jack is linked to.
type FloorJackRef struct {
	ID    int64  `json:"id"`
	Floor string `json:"floor"`
	Label string `json:"label"`
}

// FloorJackOf is the floor-plan jack linked to a map device, or nil.
func (s *Store) FloorJackOf(ctx context.Context, deviceID string) (*FloorJackRef, error) {
	var r FloorJackRef
	err := s.db.QueryRowContext(ctx, `SELECT i.id, f.name, i.label FROM device d
		JOIN floor_item i ON i.id = d.floor_jack_id
		JOIN floor f ON f.id = i.floor_id
		WHERE d.id = ?`, deviceID).Scan(&r.ID, &r.Floor, &r.Label)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: floor jack of %s: %w", deviceID, err)
	}
	return &r, nil
}

// syncJackLinks links a map wall jack to a floor-plan wall jack when exactly
// one of each has that name (case-insensitive). Ambiguous names stay unlinked.
func syncJackLinks(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `UPDATE device SET floor_jack_id = NULL WHERE floor_jack_id IS NOT NULL`); err != nil {
		return fmt.Errorf("store: clear jack links: %w", err)
	}
	type named struct {
		id   string
		name string
	}
	var maps []named
	rows, err := tx.QueryContext(ctx, `SELECT id, name FROM device WHERE source = 'manual' AND kind = 'jack'`)
	if err != nil {
		return fmt.Errorf("store: map jacks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var n named
		if err := rows.Scan(&n.id, &n.name); err != nil {
			return err
		}
		maps = append(maps, n)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	floors := map[string][]int64{}
	rows, err = tx.QueryContext(ctx, `SELECT id, label FROM floor_item WHERE kind = 'jack'`)
	if err != nil {
		return fmt.Errorf("store: floor jacks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var label string
		if err := rows.Scan(&id, &label); err != nil {
			return err
		}
		key := strings.ToLower(strings.TrimSpace(label))
		floors[key] = append(floors[key], id)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	mapCount := map[string]int{}
	for _, m := range maps {
		mapCount[strings.ToLower(strings.TrimSpace(m.name))]++
	}
	for _, m := range maps {
		key := strings.ToLower(strings.TrimSpace(m.name))
		ids := floors[key]
		if key == "" || mapCount[key] != 1 || len(ids) != 1 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE device SET floor_jack_id = ? WHERE id = ?`, ids[0], m.id); err != nil {
			return fmt.Errorf("store: link jack: %w", err)
		}
	}
	return nil
}
