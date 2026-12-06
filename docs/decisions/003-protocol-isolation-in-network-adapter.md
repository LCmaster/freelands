# ADR 003: Wire Protocol Isolation Inside `network/game_adapter.go`

**Status:** Implemented (`2eb7bba`, `38809a9`, `998d78f`)

## Context & Current Behavior

Clients and the server exchange JSON messages over WebSockets matching [`internal/protocol`](../../server/internal/protocol/protocol.go) (`Message`, `MsgRequest`/`MsgResponse`/`MsgEvent`, `Action*`, 4-digit CSNN `ErrorCode`s).

In the current implementation:
* [`internal/network/game_adapter.go`](../../server/internal/network/game_adapter.go) is the **only** production file in the server that translates between `internal/protocol` JSON envelopes and `internal/game/events` domain structs.
* Inbound wire errors (`ErrInvalidMessage`, `ErrAlreadyHandshaked`, `ErrUnknownAction`, `ErrInvalidPayload`) are answered directly by `gameAdapter` via `hub.Send` without waking `Game`.
* Outbound domain events use typed domain values such as `gameevents.InteractionAction` (`InteractionDoorOpen`, `InteractionDoorClose`, `InteractionNPCTalk`) on both `InteractionResolved.Action` and `InteractableView.Action`, alongside `StageSnapshotUpdated.Initial`. `snapshot.go` (`mapStageInteractionAction`) converts stage interactable action strings at the ECS snapshot boundary (omitting unsupported actions cleanly), and `gameAdapter` (`mapInteractionAction`) maps `InteractionAction` to wire constants rather than forwarding arbitrary strings. `gameAdapter` also decides reliable vs. 1-slot droppable snapshot delivery from `evt.Initial`.

## Constraint / Problem Addressed

* Earlier code parsed `protocol.Message` payloads inside `game/router.go` and passed raw action strings (`"door.open"`) and transport hints (`Reliable bool`) through game events.
* Coupling `internal/game` to wire JSON and WebSocket delivery classes makes it harder to keep gameplay rules transport-independent and forces game tests to assemble wire JSON.

## Decision

Keep `internal/protocol` isolated strictly inside `internal/network` (with `game_adapter.go` as the single translation boundary for gameplay traffic), express gameplay interactions using typed domain enums (`InteractionAction`), and let `Game` emit domain facts (`StageSnapshotUpdated.Initial`) while `gameAdapter` chooses network delivery channels.

## Alternatives Considered (Evidenced)

* **Protocol decoding inside `game/router.go`:** Previously implemented before `2eb7bba` and removed during the domain-owned events refactoring.
* **Separate `internal/adapters` package or generic delivery envelopes:** Deliberately avoided (commit `38809a9` retained a straightforward struct field `Initial` mapped directly in `game_adapter.go` rather than adding routing/envelope abstractions).
* **Removing `Initial` completely:** Not done cleanly without another mechanism to distinguish initial stage-entry snapshots (must be delivered reliably) from 20 Hz periodic snapshots (safe to drop/overwrite via `SendSnapshot`). Whether initial snapshots might later become a distinct event type is undecided and left simple for now.

## Consequences & Trade-offs

* **Positive:** `internal/game` and `internal/game/systems` have zero dependency on `internal/protocol` or `encoding/json` envelopes, and [`game_test.go`](../../server/internal/game/game_test.go) exercises full gameplay without JSON fixtures. Outbound broadcasts are JSON-marshaled once per broadcast in `gameAdapter` before fanning out to `Recipients`.
* **Trade-off / Cost:** Adding a new player action requires touching both `internal/protocol` (plus `client/src/lib/protocol/index.ts`) and `internal/game/events`, with explicit switch translation in `game_adapter.go`.

## Limitations Developers Should Understand

* `stage.InteractableComponent.Action` (loaded from `data/` JSON and mutated by `systems.Door`) still stores action strings (`"door.open"`, `"door.close"`, `"npc.talk"`) matching [`internal/game/stage/stage.go`](../../server/internal/game/stage/stage.go) constants; both cross-module event contracts (`InteractionResolved.Action` and `InteractableView.Action`) now convert at the boundary to typed `gameevents.InteractionAction`. Changing `InteractableComponent` in `data/` JSON was left untouched.

## Related Code

* [`server/internal/network/game_adapter.go`](../../server/internal/network/game_adapter.go)
* [`server/internal/network/adapter_test.go`](../../server/internal/network/adapter_test.go)
* [`server/internal/game/events/events.go`](../../server/internal/game/events/events.go)
* [`server/internal/protocol/protocol.go`](../../server/internal/protocol/protocol.go)
