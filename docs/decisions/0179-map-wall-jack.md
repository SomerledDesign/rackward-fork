# 0179 — Wall jacks on the map

Status: accepted
Date: 2027-01-02
Amends: 0178 (a cable on a wall jack outlet can be named)

## Context

The map can already add a passive LAN wall plate, but only as Kind *other*.
Floor plans have a separate Wall jack object: a labelled plate with ports,
wired through a patch panel or a device. That object is not a node on the
map, so a cable drawn on the map cannot land on it.

## Decision

- A new manual device kind, `jack`, shown as *wall jack*. It is added from
  Map → Add → Device. Default 1 port, allowed 1–8, matching wall plates
  that come with that many outlets. *Add port* on the side panel and the
  device page adds one more outlet, as a switch added by hand can grow.
- It is passive: no management IP, no catalog model, no polling, no health
  checks, and it never raises a reachability alert. Its map card uses a
  small wall-plate icon in the same line style as the other kinds, and
  shows each outlet numbered 1..N so several runs from one plate stay
  readable.
- Each outlet is its own line: it can be cabled to a different device and
  port, and that cable can have its own name. Names for cables between two
  switches (decision 0178) still work. A cable with a wall jack on either
  end can be named too.
- Floor-plan wall jacks stay as they are. When exactly one map jack and
  exactly one floor jack share a name (case-insensitive), the map device
  stores `floor_jack_id`. Ambiguous names stay unlinked. Deleting either
  side leaves the other. The same name is allowed and is not a conflict.
- Schema 86 adds `device.floor_jack_id`. Existing migrations are not
  reordered.

## Consequences

- Devices already added as Kind *other* are not converted.
- A map jack can also be placed on a floor as a device, the same way any
  other inventory device can.
