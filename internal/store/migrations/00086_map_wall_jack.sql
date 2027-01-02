-- A wall jack on the map is a manual device of kind jack. It may point at the
-- floor-plan wall jack of the same name (decision 0179). The floor jack stays
-- its own object: same name is allowed, and deleting either side leaves the other.

-- +goose Up
ALTER TABLE device ADD COLUMN floor_jack_id INTEGER REFERENCES floor_item (id) ON DELETE SET NULL;
CREATE INDEX device_floor_jack ON device (floor_jack_id) WHERE floor_jack_id IS NOT NULL;

-- +goose Down
DROP INDEX device_floor_jack;
ALTER TABLE device DROP COLUMN floor_jack_id;
