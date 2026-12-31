-- A guest whose disk usage is not applicable (decision 0177): Rackward records no
-- filesystem health item for it. guest_disk_na is the guests the user said so about.

-- +goose Up
CREATE TABLE guest_disk_na (
    device_id  TEXT PRIMARY KEY REFERENCES device (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL
) WITHOUT ROWID;

-- +goose Down
DROP TABLE guest_disk_na;
