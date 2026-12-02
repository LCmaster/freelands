# Freelands — Network Protocol Specification

**Version:** 1  
**Status:** Active  
**Transport:** WebSocket  
**Encoding:** UTF-8 JSON (codec isolated for future binary swap)

---

## 1. Overview

This document defines the client–server WebSocket protocol for Freelands.

The protocol supports:
- Explicit versioned handshake (`hello` → `welcome`)
- Two-phase level loading (`load_level` → `level_loaded`) so players are only spawned into a level once their client finishes loading it
- Per-level authoritative snapshots (`level_state`) sent only to players inside active levels
- Player presence events (`player_joined`, `player_left`) scoped to each level
- Authoritative movement input (`move`)
- Level-scoped player chat (`chat`) and server-only global announcements (`server_broadcast`)
- Application-level latency/liveness checks (`ping` / `pong`)
- Structured, client-safe error reporting (`error`)

Both the Go server ([server/internal/protocol](file:///home/luizv/Workspace/freelands/server/internal/protocol/protocol.go)) and TypeScript client ([client/src/lib/protocol](file:///home/luizv/Workspace/freelands/client/src/lib/protocol/index.ts)) implement this specification and are verified against shared golden fixtures in [docs/protocol-fixtures/](file:///home/luizv/Workspace/freelands/docs/protocol-fixtures/valid.json).

---

## 2. Transport & Limits

- **Development endpoint:** `ws://localhost:4321/ws`
- **Production endpoint:** `wss://<server-domain>/ws`
- **Encoding:** One UTF-8 JSON object per WebSocket text message.
- **Max incoming message size:** `4 KiB` (`4096` bytes). Messages exceeding this limit are rejected.
- **Identifiers:**
  - `player_id`: Server-generated UUID string.
  - `level_id`: UUID string.

---

## 3. Envelope Format

Every message on the wire shares the same envelope:

```json
{
  "type": "hello",
  "id": "req-1",
  "payload": {}
}
```

| Field | Type | Required | Description |
|---|---|---|---|
| `type` | string | Yes | Lowercase `snake_case` message identifier |
| `id` | string | No | Optional correlation ID. Omitted on broadcasts; echoed by the server on direct responses and errors |
| `payload` | object | Yes | Message-specific JSON object (`snake_case` fields) |

### Validation Rules
- Unknown JSON keys inside payloads are ignored for forward compatibility.
- Required fields are strictly validated; numeric fields must be finite.
- Unknown message types return `unknown_message_type`.
- Malformed JSON or missing `type` returns `invalid_message`.
- Invalid payloads return `invalid_payload` (or `unsupported_version` on version mismatch).
- Error messages must never expose internal server details or stack traces.

---

## 4. Connection & Level Lifecycle

### 4.1 Initial Connection & Spawn

```text
Client                          Server
  | ---- WebSocket Connect ----> |
  | ---- hello (v1, name) -----> |  Validate version & name; assign UUID
  | <--- welcome (id, hz) ------ |
  | <--- load_level (id, name) - |  Player is in "loading" state (not yet spawned)
  |   [client loads 3D scene]    |
  | ---- level_loaded (id) ----> |  Validate pending level_id; spawn player in level
  | <--- level_state (init) ---- |  Initial snapshot including the player
  |                              |  Broadcast player_joined to other players in level
  | <--- level_state (20 Hz) --- |  Periodic snapshots while spawned in level
```

Keeping the player unspawned until `level_loaded` prevents other players from seeing or interacting with a player before their client finishes loading the level scene.

### 4.2 Level Transition (e.g., Entering an Inn)

1. Server detects a level transition (e.g., player activates a door/portal from Level A to Level B).
2. Server removes the player from Level A and broadcasts `player_left` to remaining players in Level A.
3. Server marks the player as pending load for Level B and sends `load_level` (`level_id: B`).
4. Client unloads Level A, loads Level B, and replies with `level_loaded` (`level_id: B`).
5. Server validates `level_id == B`, spawns the player at the destination spawn point in Level B, sends initial `level_state` for Level B to the player, broadcasts `player_joined` to existing players in Level B, and resumes 20 Hz `level_state` snapshots for Level B.

### 4.3 Disconnection

1. If the player was spawned in a level, the server removes them from that level and broadcasts `player_left` to remaining players in that level.
2. Removal is idempotent and releases all connection resources.

---

## 5. Message Catalog

### 5.1 Client → Server

| Type | Payload | Description |
|---|---|---|
| `hello` | `{ protocol_version, player_name }` | Negotiates protocol version (`1`) and display name (`1..32` chars) |
| `level_loaded` | `{ level_id }` | Confirms client finished loading `level_id` and is ready to spawn |
| `move` | `{ x, z }` | Intended movement direction on the XZ plane (finite floats, normalized server-side) |
| `chat` | `{ text }` | Sends a chat message (`1..256` chars) to the player's **current level only** |
| `ping` | `{ client_ts }` | Client Unix ms timestamp for RTT measurement and liveness |

### 5.2 Server → Client

| Type | Payload | Description |
|---|---|---|
| `welcome` | `{ player_id, tick_rate_hz }` | Confirms handshake, assigns UUID `player_id`, reports tick rate |
| `load_level` | `{ level_id, level_name }` | Instructs client to load a level before spawning |
| `level_state` | `{ level_id, tick, players[] }` | Authoritative 20 Hz snapshot for an active level |
| `player_joined` | `{ level_id, player }` | Announces a newly spawned player in the level |
| `player_left` | `{ level_id, player_id }` | Announces a player leaving the level or disconnecting |
| `chat` | `{ level_id, player_id, player_name, text }` | Level-scoped chat broadcast from a player |
| `server_broadcast` | `{ text, severity }` | **Server-only** global announcement (`severity`: `info`, `warning`, `alert`) |
| `pong` | `{ client_ts, server_ts }` | Echoes `client_ts` with server Unix ms timestamp |
| `error` | `{ code, message }` | Client-safe error (echoes envelope `id` if present) |

---

## 6. Shared Types & Error Codes

### `PlayerState`

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "name": "Aldric",
  "x": 10.5,
  "y": 0.0,
  "z": 20.0,
  "rotation": 1.57
}
```

### Error Codes

| Code | Meaning |
|---|---|
| `invalid_message` | Envelope JSON is malformed or missing `type` |
| `unknown_message_type` | Unsupported `type` |
| `invalid_payload` | Payload is missing, wrong type, or fails validation |
| `unsupported_version` | Client `protocol_version` does not match server (`1`) |
| `handshake_required` | Gameplay message sent before `hello` completed |
| `invalid_level_state` | `level_loaded` for non-pending level, or gameplay action sent while loading |
| `rate_limited` | Client exceeded the permitted message rate |
