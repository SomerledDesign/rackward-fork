# 0178 — Names for cables between switches

Status: accepted
Date: 2026-12-30

## Context

The map already draws every cable and labels its ports when there is room.
Rack patch cables have their own `label`, and printable cable labels use a
short tag. Neither names a discovered or hand-added link on the map.
Kevin wants to name some cables between switches, for example the one on
`Dumbledore` port 3, and see that name on the map.

## Decision

- A name belongs to the user and is stored only in Rackward (`cable_name`).
  Discovery never writes or clears it. Nothing is written to a switch.
- The key is the two ends (device + port), order-independent, so either end
  can name the cable and a rescan or a cable rediscovered on the same ports
  keeps the name.
- If a cable moves to another port, the name stays with the original ports.
  The moved cable is unnamed until someone names it. If the original cable
  comes back, its name comes back.
- Each member of a LAG is its own cable and can have its own name. The map
  draws the LAG as one line and shows the unique names of its members.
- A cable can be named when each end is a switch: managed, unmanaged, or
  added by hand, in any combination. An inferred unmanaged switch counts
  once it is a device with a stable identity. A cable to any other kind of
  device cannot be named.
- An end with no recorded port is keyed by the device and an empty port.
  That key stays the same across rescans while the port is still unknown.
- On the map, a named cable shows a small pill on the line. The pill slides
  along that cable so it does not cover the speed, the port labels, another
  name, or a device card. Unnamed cables look as they do today. The name is
  edited on the clicked cable's card.
- `config.yaml` may list names, addressed by device name and port (one end
  or both). A name set or cleared in the app is never overwritten from
  config.

## Consequences

- `cable_name` is created at startup with `CREATE TABLE IF NOT EXISTS`. It
  does not use a numbered migration and does not raise the schema version,
  so an official release can still apply its own 00083, 00084 and later.
  A v1.26.0 database stays at schema 82; a v1.29.0 database stays at 84.
  Official binaries ignore the extra table.
- Rack cable labels and printable labels are unchanged.
