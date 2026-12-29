# 0177 — TrueNAS: HTTPS only, REST fallback for pre-25.04

Status: accepted
Date: 2026-12-29

## Context

Decision 0005 chose JSON-RPC over WebSocket and said `auto` would fall back to
REST for releases that predate it. Decision 0016 then made `api: rest` a config
error and left older releases out of scope. TrueNAS 25.04 deprecated REST
`/api/v2.0`; a later major release removes it. The owner still needs 25.04–25.10
on JSON-RPC, and asked to keep REST as an optional fallback where it still
works. TrueNAS revokes an API key sent over plain HTTP or `ws://`.

## Decision

- JSON-RPC 2.0 over `wss://` remains the default (`api: jsonrpc` or `auto`).
  The collector still pins the newest known version from `/api/versions`.
- `api: rest` reads REST `/api/v2.0` with `Authorization: Bearer`. `auto` uses
  REST only when `/api/versions` is missing and anonymous `GET /api/v2.0/core/ping`
  answers. REST payloads are stored under the same raw file names as the
  JSON-RPC results, so the parser is unchanged.
- `http://` is refused in config, in the collector, and in the widget client.
  The key is never sent on `ws://`.
- TLS verification stays on. `ca_file` and `insecure: true` are unchanged.
- A dropped JSON-RPC socket is redialled and re-authenticated once per call.

## Consequences

- 25.04+ must not set `api: rest`: authenticated REST returns 403.
- REST fallback is best-effort on older SCALE/CORE: apps, `update.status` and
  audit may be missing; inventory and health still parse when the REST shapes
  match the JSON-RPC fixtures.
