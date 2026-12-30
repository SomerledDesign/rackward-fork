-- Names Kevin gives to cables between two switches (decision 0178).
-- Keyed by the two ends, order-independent, so a rescan or a cable that
-- comes back on the same ports keeps the name. Discovery never writes here.
-- A cable that moves to another port is a different pair of ends: the old
-- name stays with the old ports and comes back if that cable returns.

-- +goose Up
CREATE TABLE cable_name (
    a_device TEXT NOT NULL,
    a_port   TEXT NOT NULL DEFAULT '',
    b_device TEXT NOT NULL,
    b_port   TEXT NOT NULL DEFAULT '',
    name     TEXT NOT NULL DEFAULT '' CHECK (length(name) <= 40),
    held     INTEGER NOT NULL DEFAULT 0 CHECK (held IN (0, 1)), -- 1 = the user set or cleared it; config won't overwrite
    PRIMARY KEY (a_device, a_port, b_device, b_port)
);

-- +goose Down
DROP TABLE cable_name;
