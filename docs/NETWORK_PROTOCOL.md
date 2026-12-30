# Freelands — Network Protocol Specification

**Version:** `1.0`  
**Status:** Active  
**Transport:** HTTP REST (Auth & Discovery) + WebSocket (Realtime Gameplay)  
**Encoding:** UTF-8 JSON (codec isolated for future binary swap)

---

## 1. Overview

Client and server communicate over HTTP REST for account authentication/discovery and over WebSocket using typed JSON envelopes for realtime gameplay:

* **`request` (Client → Server):** Carries a namespaced `action`, optional `request_id`, and `payload`. The server validates the request and replies using a `response` with the same `request_id` (or processes the action and emits stage events).
* **`response` (Server → Client only):** Direct reply to a client `request`, echoing `request_id`. Delivered on the connection's **reliable** channel.
* **`event` (Server → Client):** Server-pushed notifications and state updates, split into two delivery classes:
  * **Reliable events** (`stage.load`, `player.joined`, `player.left`, `player.respawned`, `entity.died`, `attack.started`, `attack.executed`, `attack.stopped`, `chat.message`) — queued on the `Reliable` channel and prioritized over snapshots.
  * **Droppable / latest-wins events** (`snapshot`) — queued on a 1-slot `Snapshots` channel where newer snapshots evict unread stale ones.

Both the Go server ([server/internal/protocol](../server/internal/protocol/protocol.go)) and TypeScript client ([client/src/lib/protocol](../client/src/lib/protocol/index.ts)) implement this specification and are verified against shared golden fixtures in [docs/protocol-fixtures/](protocol-fixtures/valid.json).

---

## 2. Transport, HTTP Endpoints & Limits

* **Development base URLs:** `http://localhost:4321/api` and `ws://localhost:4321/ws`
* **Production endpoints:** `https://<server-domain>/api` and `wss://<server-domain>/ws`
* **Max incoming WebSocket message size:** `4 KiB` (`4096` bytes)
* **Max auth JSON body size:** `4 KiB` (`4096` bytes)
* **Identifiers:**
  * `account_id`: persistent account UUID.
  * `character_id`: persistent, account-owned character UUID (survives disconnects and stage transitions).
  * `stage_id`: stage UUID.
  * `entity.id` / `entity_id` / `local_entity_id`: ephemeral ECS world entity UUID representing an object, NPC, or a character's live in-world avatar inside a stage; distinct from `character_id` and regenerated when spawning into a stage (`Player` binds the persistent character to its runtime ECS entity).

### HTTP REST Endpoints

| Method & Path | Auth | Request / Response |
|---|---|---|
| `GET /api/info` | None | `200 OK` `{ name, version, protocol: { version, supported_versions }, endpoints: { http, websocket } }` |
| `GET /api/health` | None | `200 OK` `{ status, uptime_seconds, timestamp }` |
| `POST /api/auth/register` | None | Body `{ username, password }` → `201 Created` `{ account_id, username }`; `400` validation error; `409` username taken |
| `POST /api/auth/login` | None | Body `{ username, password }` → `200 OK` `{ token, expires_at, account_id, username }`; `401` invalid credentials |
| `POST /api/auth/logout` | `Authorization: Bearer <token>` | `204 No Content` (revokes token and closes active WebSocket for that account); `401` missing/invalid token |
| `GET /api/auth/me` | `Authorization: Bearer <token>` | `200 OK` `{ account_id, username }`; `401` missing, invalid, or expired token |
| `GET /api/characters` | `Authorization: Bearer <token>` | `200 OK` `[ { id, owner, name, attributes, appearance, wait_period, last_respecialized_at, created_at }, ... ]`; `401` missing/invalid token |
| `GET /api/characters/appearance-catalog` | None | `200 OK` (`Cache-Control: no-store`) versioned appearance catalog (`version`, `default`, `bodies[]`, `outfits[]`, `hairs[]`, `skin_colors[]`, `hair_colors[]`, `outfit_colors[]`, `presets?`) loaded from `data/characters/appearance.json` |
| `POST /api/characters` | `Authorization: Bearer <token>` | Body `{ name, attributes: { vigor, might, quickness, acuity, resolve }, appearance? }` → `201 Created` character object; `400` validation error; `401` missing/invalid token; `409` name taken or max 3 character slots reached |
| `DELETE /api/characters/{id}` | `Authorization: Bearer <token>` | `204 No Content`; `400` invalid UUID; `401` missing/invalid token; `404` character not found; `409` character is currently active in a live session |
| `GET /api/progression/catalog` | None | `200 OK` (`Cache-Control: no-store`) `{ disciplines[], seams[], techniques[] }` sorted deterministically by canonical technique ID |
| `GET /api/stages/{slug}/visual.glb` | None | `200 OK` (`Content-Type: model/gltf-binary`, `Cache-Control: no-cache`) visual-only GLB for authored folder stages (`collision.glb`, `traversal.glb`, and `stage.json` are never served); `400` invalid slug; `404` missing |
| `GET /api/assets/characters/{file}` | None | `200 OK` (`Content-Type: model/gltf-binary`, `Cache-Control: no-cache`) reusable character GLB asset from `data/assets/characters/`; `400` invalid filename; `404` missing |

---

## 3. Envelope Format

```json
{
  "type": "request",
  "action": "session.handshake",
  "request_id": "req-1",
  "payload": {}
}
```

| Field | Type | Required | Description |
|---|---|---|---|
| `type` | `"request" \| "response" \| "event"` | Yes | Message category |
| `action` | string | Yes | Hierarchical dot-separated `handler1.handler2...action` path (e.g., `door.open`, with `snapshot` and `error` as top-level actions) |
| `request_id` | string | No | Correlation ID sent by client on requests and echoed by server on responses/errors |
| `payload` | object | Yes | Action-specific JSON object (`snake_case` fields) |

---

## 4. Connection & Stage Lifecycle

```text
Client                             Server
  | -- POST /api/auth/login -----> |  Verify credentials
  | <- 200 OK { token, ... } ----- |
  | ----- WebSocket Connect -----> |  Start SERVER_WS_AUTH_TIMEOUT (default 5s)
  | -- request: session.handshake> |  Validate version, Bearer token & character_id ownership
  | <- response: session.handshake |  (Reliable; { success, protocol_version, tick_rate_hz })
  | <- event: stage.load --------- |  (Reliable; player is in stage.loading state)
  |   [client loads 3D stage]      |
  | -- request: stage.loaded ----> |  Validate pending stage_id; bind Player to new runtime ECS entity
  | <- event: snapshot ----------- |  (Initial snapshot, Reliable; includes local_entity_id)
  |                                |  Broadcast event: player.joined to others in stage
  | <- event: snapshot ----------- |  (GAME_TICK_RATE_HZ, droppable latest-wins; omits local_entity_id)
```

* **Authentication gate:** Before registering a socket in the active hub or entering gameplay, the client must complete `session.handshake` with a valid `token` and owned `character_id` within `SERVER_WS_AUTH_TIMEOUT` (default `5s`):
  * Timeout (`2004`) sends an `error` frame and closes the socket with WebSocket status `1008` (Policy Violation).
  * Invalid `character_id` format or nil UUID returns `ErrInvalidPayload` (`1002`) without closing the socket so the client may retry before the handshake deadline expires.
  * Invalid/expired `token` or character not found / not owned by account sends `ErrUnauthorized` (`2003`) and closes the socket with WebSocket status `1008` (Policy Violation).
  * Unexpected internal error during character lookup sends `ErrInternal` (`5000`) and closes the socket with WebSocket status `1011` (Internal Error).
* **Single active socket per account:** A new authenticated WebSocket connection for an account disconnects any existing active socket for that account (`1008`, `"logged in from another location"`).
* **Stage loading state:** Keeping the player in `stage.loading` until `stage.loaded` prevents other players from seeing the player before their client finishes loading the stage.

---

## 5. Actions

### 5.1 Client → Server (`type: "request"`)

| Action | Payload | Description |
|---|---|---|
| `session.handshake` | `{ protocol_version, client_version, token, character_id }` | Negotiates protocol `"1.0"`, authenticates with login `token`, and selects the account's `character_id` to play (must be a valid UUID; the server validates ownership) |
| `stage.loaded` | `{ stage_id }` | Confirms client finished loading `stage_id` and is ready to spawn |
| `player.move` | `{ x, z, y? }` | Authoritative destination in world space (finite floats, clamped to stage bounds; optional `y` hints target elevation on multi-level stages) |
| `chat.message` | `{ text }` | Sends a chat message (`1..256` chars) to the player's **current stage only** |
| `door.open` | `{ target_id }` | Requests opening (or entering, for portal doors) an interactable door entity within range |
| `door.close` | `{ target_id }` | Requests closing an open in-stage door entity within range |
| `npc.talk` | `{ target_id }` | Requests initiating a server-authoritative dialogue session with an interactable NPC within range |
| `dialogue.choose` | `{ session_id, npc_id, node_id, response_id }` | Submits a player response choice for the active dialogue session |
| `dialogue.close` | `{ session_id }` | Explicitly closes the player's active dialogue session |
| `target.attack` | `{ target_id }` | Requests initiating continuous melee attacks on an attackable entity within range |
| `item.pickup` | `{ target_id }` | Requests collecting a pickup-interactable world item entity within range into inventory |
| `inventory.equip` | `{ slot }` | Requests equipping an equippable item instance from inventory `slot` |
| `inventory.unequip` | `{ slot }` | Requests unequipping the item from named equipment `slot` back into inventory |
| `inventory.use` | `{ slot }` | Requests consuming 1 unit of a consumable item from inventory `slot` |
| `inventory.drop` | `{ slot, quantity? }` | Drops `quantity` (or full slot when omitted) into a nearby or new Loot Bag |
| `container.open` | `{ target_id }` | Requests opening a loot bag or world container within range |
| `container.take` | `{ target_id, slot, quantity? }` | Requests transferring `quantity` (or full slot when omitted) at `slot` from an open container into inventory |
| `merchant.open` | `{ target_id }` | Requests the current merchant catalog/stock from an in-range merchant NPC |
| `merchant.buy` | `{ target_id, item_id, quantity }` | Requests purchasing `quantity` of `item_id` from a merchant NPC |
| `merchant.sell` | `{ target_id, slot, quantity }` | Requests selling `quantity` from inventory `slot` to a merchant NPC |
| `contemplation.open` | `{ target_id }` | Requests opening the Knowledge Atlas loadout view at an in-range Place of Contemplation |
| `technique.discover` | `{ technique_id }` | Requests discovering a technique whose proficiency and prerequisite requirements are met |
| `loadout.update` | `{ technique_ids }` | Atomically replaces the character's 5-slot loadout while at a Place of Contemplation |
| `technique.toggle` | `{ technique_id, active }` | Requests activating or deactivating an equipped sustained technique |
| `technique.use` | `{ technique_id }` | Requests using/queueing/toggling an equipped active or sustained technique |

### 5.2 Server → Client (`type: "response"` / `"event"`)

| Type | Action | Channel | Payload |
|---|---|---|---|
| `response` | `session.handshake` | Reliable | `{ success, protocol_version, tick_rate_hz }` |
| `response` | `player.move` | Reliable | `{ success }` |
| `response` | `inventory.use` | Reliable | `{ slot, item_id, health_restored?, stamina_restored?, cooldown_ms? }` |
| `response` | `inventory.drop` | Reliable | `{ slot, item_id, quantity, bag_id }` |
| `response` | `door.open` / `door.close` / `npc.talk` / `target.attack` / `item.pickup` | Reliable | `{ target_id, success, message? }` |
| `event` | `stage.load` | Reliable | `{ stage_id, stage_name, stage_slug?, bounds?: { min_x, max_x, min_z, max_z }, visual_asset?, presentation?: { background_color?, hide_authored_shells?, camera?, lighting?, atmosphere? } }` |
| `event` | `snapshot` | Reliable (initial) / Latest-wins (tick) | `{ stage_id, tick, entities[], local_entity_id? }` |
| `event` | `player.joined` | Reliable | `{ stage_id, character_id, player_name, entity }` |
| `event` | `player.left` | Reliable | `{ stage_id, character_id, entity_id }` |
| `event` | `player.respawned` | Reliable | `{ stage_id, character_id, entity_id, position, rotation }` |
| `event` | `player.resources` | Reliable (join/respawn) / Latest-wins (tick) | `{ stage_id, entity_id, stamina?, focus? }` (private to owning session only) |
| `event` | `player.inventory` | Reliable | `{ stage_id, entity_id, capacity, slots[], equipment }` (private to owning session only) |
| `event` | `player.progression` | Reliable | `{ stage_id, entity_id, proficiencies, highest_stratum, global_capacity, masteries[], discovered_techniques[], loadout[], equipped_status[], at_place_of_contemplation, queued_technique_id?, cooldowns_ms?, catalog? }` (private to owning session only) |
| `response` | `technique.discover` | Reliable | `{ technique_id, success }` |
| `response` | `loadout.update` | Reliable | `{ success, loadout[] }` |
| `response` | `technique.toggle` | Reliable | `{ technique_id, active }` |
| `response` | `technique.use` | Reliable | `{ technique_id, queued?, active?, cooldown_ms?, restored_health? }` |
| `response` | `contemplation.open` | Reliable | `{ target_id, success, message? }` |
| `event` | `dialogue.state` | Reliable | `{ session_id, npc_id, npc_name, node_id, text, responses: [{ id, text }], is_terminal }` |
| `event` | `dialogue.ended` | Reliable | `{ session_id, reason }` (`completed`, `closed`, `out_of_range`, `interrupted`, `invalid_target`) |
| `event` | `quest.state` | Reliable | `{ quests[] }` (private to owning session on stage entry) |
| `event` | `quest.updated` | Reliable | `{ quest }` |
| `event` | `quest.completed` | Reliable | `{ quest }` |
| `event` | `quest.abandoned` | Reliable | `{ quest_id, quest }` |
| `response` | `container.open` / `container.take` | Reliable | `{ target_id, name, items[] }` |
| `response` | `merchant.open` / `merchant.buy` | Reliable | `{ target_id, name, greeting?, offers[] }` |
| `event` | `entity.died` | Reliable | `{ stage_id, entity_id, killer_id? }` |
| `event` | `attack.started` | Reliable | `{ stage_id, attacker_id, target_id }` |
| `event` | `attack.executed` | Reliable | `{ stage_id, attacker_id, target_id, damage }` |
| `event` | `attack.stopped` | Reliable | `{ stage_id, attacker_id, target_id }` |
| `event` | `chat.message` | Reliable | `{ stage_id, character_id, player_name, text }` |
| `response \| event` | `error` | Reliable | `{ code, message }` |

* **`local_entity_id` on `snapshot`:**
  * `local_entity_id` is included **only** on the reliable initial `snapshot` sent after `stage.loaded` and is omitted on shared periodic tick snapshots.
  * Clients must match their avatar in `entities[]` using `local_entity_id` (not `character_id`), while using `character_id` for persistent identity (`chat.message`, `player.joined`, `player.left`).
  * On stage transitions (`stage.load` → `stage.loaded`), the old stage's ECS entity is destroyed and the destination stage's initial `snapshot` delivers a new `local_entity_id`.
* **`player.respawned`:**
  * Emitted on same-stage respawn or relocation (`stage.load` is not used when the destination stage matches the current stage, preserving the entity ID). Cross-stage respawns use `stage.load` → `stage.loaded` → initial `snapshot`.

---

## 6. Shared Types & Error Codes

### `EntitySnapshot`

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "kind": "npc",
  "archetype_id": "town_guard",
  "item_id": "/weapons/rusty_dagger",
  "quantity": 1,
  "name": "Aldric",
  "position": { "x": 20, "y": 0, "z": 20 },
  "rotation": { "x": 0, "y": 0, "z": 0, "w": 1 },
  "health": { "current": 125, "maximum": 125 },
  "interactable": { "action": "npc.talk", "label": "Talk to Guard", "range": 3.5 },
  "door": { "is_open": false }
}
```

* `name` is present when the entity carries a display name (e.g., player characters).
* `health` (`{ current: number, maximum: number }`) is present only when the entity has a `HealthComponent`.
* `interactable` is present only when the entity has an `InteractableComponent`.
* `door` (`{ is_open: boolean }`) is present only when the entity has a `DoorComponent`.
* `item_id` and `quantity` are present only when the entity represents a world item (`kind: "item"` with `ItemComponent`).
* `LockComponent`, `PortalComponent`, `DialogueComponent`, and internal `LootContainerComponent` contents stay server-only and are never broadcast in public snapshots. `StaminaComponent`, `FocusComponent`, `InventoryComponent`, `EquipmentComponent`, `DisciplinesComponent`, and `ProgressionComponent` are replicated only to their owning session via private `player.resources`, `player.inventory`, and `player.progression` events.

### Error Codes (`CSNN`)

Error codes follow a 4-digit `CSNN` structure used exclusively on `action: "error"` envelopes:
* `C` — Category (`1xxx` Protocol, `2xxx` Session, `3xxx` Stage, `4xxx` Gameplay, `5xxx` Server, `6xxx`–`9xxx` reserved)
* `S` — Subsystem within the category (`0` = general)
* `NN` — Specific error (`00` = generic category/subsystem fallback, `01`–`99` = specific error)

| Code | Constant | Meaning |
|---|---|---|
| `1000` | `ErrProtocol` | Generic protocol error |
| `1001` | `ErrInvalidMessage` | Envelope JSON is malformed or missing `type`/`action` |
| `1002` | `ErrInvalidPayload` | Payload is missing, wrong type, or fails validation |
| `1101` | `ErrUnsupportedVersion` | Client `protocol_version` does not match `"1.0"` |
| `1201` | `ErrUnknownAction` | Unsupported `action` |
| `1301` | `ErrRateLimited` | Client exceeded the permitted message rate |
| `2000` | `ErrSession` | Generic session error |
| `2001` | `ErrHandshakeRequired` | Gameplay request sent before `session.handshake` completed |
| `2002` | `ErrAlreadyHandshaked` | Duplicate `session.handshake` on an active session |
| `2003` | `ErrUnauthorized` | Invalid or expired authentication token, or character not found / not owned by account during handshake |
| `2004` | `ErrAuthTimeout` | Client did not complete authentication handshake within deadline |
| `3000` | `ErrStage` | Generic stage error |
| `3001` | `ErrInvalidStageState` | Action disallowed in current stage state (e.g. while loading) |
| `3002` | `ErrStageNotFound` | Referenced stage does not exist |
| `3101` | `ErrEntityNotFound` | Player or target entity not found in stage |
| `4000` | `ErrGameplay` | Generic gameplay error |
| `4101` | `ErrCannotMove` | Entity cannot move |
| `4201` | `ErrNotInteractable` | Target is not interactable or does not support action |
| `4202` | `ErrOutOfRange` | Interaction target is farther than `interactable.range` |
| `5000` | `ErrInternal` | Unexpected internal server error |
| `5001` | `ErrServerBusy` | Server simulation queue is temporarily saturated; retry shortly |
