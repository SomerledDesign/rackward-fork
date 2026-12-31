# 0177 — A guest whose disk usage is not applicable

Status: accepted
Date: 2026-12-31
Amends: 0091 (guest disk space), 0141 (fine as it is)

## Context
Rackward reads how full a running VM's disks are through the QEMU guest agent. A guest that can't run that agent, such as a DOS VM, gets a filesystem health item of status *unknown* ("can't tell how full: the QEMU guest agent is off"). That item shows on Health and counts toward the unknown total, although nothing can be done about it.

## Decision
- **A VM or container can be "disk usage not applicable"**: a switch on its page, next to *Fine when it's off*. Default off, so existing behaviour is unchanged.
- **While it is on, no filesystem health item is recorded for that guest.** Not marked OK: usage isn't known. Up or down, backups and everything else about the guest stay as they were.
- Kept in `guest_disk_na`, written by `PUT /api/guests/disk-na` `{devices, na}` only. Devices then have `disk_na`. The collector still reports what it sees; the cycle drops the items, as other user choices are applied after collection.
- Turning it on drops any filesystem items already stored for those guests, so Health stops counting them at once. Turning it off lets the next health read record them again.

## Consequences
- A guest with node_exporter (or another source that can see inside it) also loses those filesystem items while the setting is on: the user said disk usage does not apply.
- There is no CLI for this, as there is none for *Fine when it's off*.
