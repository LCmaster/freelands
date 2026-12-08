# Execution Flows

This document traces the five core runtime execution paths from start to finish as currently implemented in the Freelands Go server.

* For component context, see the [Architecture Overview](overview.md).
* For low-level error codes, backpressure fields, and lock tables, see [docs/SERVER_ARCHITECTURE.md](../SERVER_ARCHITECTURE.md).

---

## 1. Application Startup (and Rollback on Failure)

[`main()`](../../server/cmd/server/main.go) constructs modules synchronously without starting background goroutines or opening sockets. [`App.Run(ctx)`](../../server/internal/app/app.go) starts `Game` *before* `Network` so world stages are loaded and subscribed on `events.Bus` before any player can connect.

```mermaid
sequenceDiagram
    participant Main as main.go
    participant App as App.Run
    participant Game as game.Game
    participant Net as network.Network
    participant Bus as events.Bus

    Main->>App: Run(ctx)
    App->>Game: Start(ctx)
    Note over Game: Load data/ catalog, Seal stage.EventBus,<br/>subscribeLocked() (8 handlers on Bus)
    alt Game.Start fails
        App->>Bus: Close()
        App-->>Main: return start error
    else Game.Start succeeds
        App->>Game: go Run(gameCtx)
        App->>Net: Start(ctx)
        Note over Net: net.Listen TCP + set health uptime
        alt Network.Start fails (rollback)
            App->>Net: Stop(rollbackCtx)
            App->>Game: Stop(rollbackCtx)
            App->>App: cancelGame(), wait gameDone
            App->>Bus: Close()
            App-->>Main: return joined start + rollback errors
        else Network.Start succeeds
            App->>Net: go Run(netCtx) (httpServer.Serve)
            Note over App: Wait on ctx.Done(), fatalErr, or game.Fatal()
        end
    end
```

---

## 2. Application Shutdown (Normal, Fatal Game Fault, and Emergency Timeout)

All shutdown triggers (`ctx.Done()`, unexpected module exit on `fatalErr`, or `<-game.Fatal()`) converge onto one path in [`App.Run`](../../server/internal/app/app.go): **Network -> Game -> shared `events.Bus`**.

* `ShutdownTimeout` is split so `Network` gets half (`netBudget = ShutdownTimeout / 2`) and `Game` gets at least the remaining half (`max(ShutdownTimeout - elapsed, ShutdownTimeout - netBudget)`).
* When `Game` triggers [`failFatal(ErrLifecycleOverflow)`](../../server/internal/game/game.go), `Game` does **not** close its inbox prematurely; it stops gameplay, continuously drains incoming disconnects, and lets `App.Run` stop `Network` first.

```mermaid
sequenceDiagram
    participant Trigger as Root ctx / fatalErr / game.Fatal()
    participant App as App.Run
    participant Net as Network + wsHandler
    participant Game as Game + gameInbox
    participant Bus as events.Bus

    Trigger->>App: Wake select loop
    Note over Game: If game.Fatal() closed:<br/>inbox purges non-disconnects & enters faulted mode,<br/>Game.Run halts ticks and runs drainDisconnectsOnly()

    App->>Net: Stop(netStopCtx) (sets stopped; Start rejected cleanly thereafter)
    Net->>Net: beginHTTPShutdown() & ws.beginShutdown() (503, cancelStop, CloseAll)
    Net->>Net: httpServer.Shutdown + waitQuiescent (WS & HTTP WGs)
    Net->>Bus: unsub gameAdapter
    Net-->>App: nil (Quiescent=true) OR ErrShutdownIncomplete (+ ErrShutdownTimeout on deadline)

    alt netStatus.Quiescent == true (and Stop == nil)
        App->>Game: Stop(gameStopCtx) (enterStopping(false): skip active/waiting non-disconnects)
        Game->>Bus: unsubscribe()
        Game->>Game: inbox.closeAndDrain() -> execute Disconnects ONLY
        Game->>Game: events.Close(), close(stoppedCh)
    else Network timed out, canceled, failed, or still unwinding
        App->>Game: EmergencyStop(gameStopCtx) (enterStopping(true): halt after in-flight item)
        Game->>Bus: unsubscribe()
        Game->>Game: inbox.closeAndDrain() -> DISCARD all pending items
        Game->>Game: events.Close(), close(stoppedCh)
    end

    App->>Bus: Close() (strictly last)
    App-->>App: errors.Join(runErr, extra fatalErr/FatalErr, netPhaseErr, gamePhaseErr)
```

---

## 3. Client Connection, Stage Entry, Kick-Old & Disconnection

Clients first obtain a Bearer token over HTTP REST, then authenticate over WebSocket within `SERVER_WS_AUTH_TIMEOUT` (default `5s`). If the same account opens a second socket, `hub.Add` kicks the older socket (`1008`) while `sessionRegistry.removeBySession` guards against the kicked socket's late disconnect deleting the replacement session.

```mermaid
sequenceDiagram
    participant Client as Browser Client
    participant AuthH as authHandler / auth.Service
    participant CharH as character.Service
    participant WSH as wsHandler / hub / client
    participant Adapter as gameAdapter
    participant Game as Game / router

    Client->>AuthH: POST /api/auth/login {username, password}
    AuthH-->>Client: 200 OK {token, expires_at, account_id, username}

    Client->>WSH: WebSocket upgrade (/ws)
    Note over WSH: trackConn checks closed & MaxConnections (512)<br/>Starts 5s auth timer
    Client->>WSH: request: session.handshake {token, character_id}
    WSH->>AuthH: ValidateToken(token)
    AuthH-->>WSH: Identity
    WSH->>CharH: GetByIDAndAccount(character_id, account_id)
    CharH-->>WSH: character.Character
    WSH->>WSH: hub.Add(c) (closes prior WS for same AccountID if any)
    WSH-->>Client: response: session.handshake
    WSH->>Game: Bus.Publish(SessionConnected {Character}) -> gameInbox

    Note over Game: Next tick: handleConnect -> sessionStateStageLoading<br/>wraps Character in stage.Player (EntityID = nil)
    Game->>Adapter: Bus.Publish(StageLoadAssigned)
    Adapter-->>Client: event: stage.load {stage_id, stage_name}

    Client->>Adapter: request: stage.loaded {stage_id}
    Adapter->>Game: Bus.Publish(StageLoadedRequested) -> gameInbox
    Note over Game: Next tick: router.handleStageLoaded<br/>s.AddPlayer binds Player to new ECS EntityID -> StageLoaded
    Game->>Adapter: StageSnapshotUpdated {Initial: true, LocalEntityID}
    Adapter-->>Client: event: snapshot (reliable hub.Send; includes local_entity_id)
    Game->>Adapter: PlayerJoinedStage -> others in stage

    Note over Client,WSH: Later: client closes or server disconnects
    WSH->>WSH: defer hub.Remove(c.id)
    WSH->>Game: Bus.Publish(SessionDisconnected) -> gameInbox
    WSH->>WSH: defer releaseConn() (wg.Done runs AFTER Publish)
    Note over Game: handleDisconnect -> removePlayerFromStage -> PlayerLeftStage
```

---

## 4. Incoming Gameplay Request (`player.move`)

Every gameplay request crosses synchronously from the client's WebSocket reader goroutine into `gameInbox`, runs on the single `Game.Run` simulation goroutine on the next `20 Hz` tick, and sends responses/snapshots back through `gameAdapter`.

```mermaid
sequenceDiagram
    participant Client as Browser Client
    participant Pump as client.readPump / writePump
    participant Adapter as gameAdapter
    participant Inbox as gameInbox
    participant Sim as Game.step -> router -> Movement

    Client->>Pump: request: player.move (request_id: "mv-1", x, z)
    Pump->>Adapter: handleInbound(sessionID, msg)
    Adapter->>Inbox: Bus.Publish(MoveRequested) -> enqueueGameplay
    alt Session cap (16) or Global cap (256) full, or Game faulted
        Inbox-->>Adapter: ActionRejected (RateLimited 1301 / ServerBusy 5001)
        Adapter-->>Pump: hub.Send(error frame, request_id: "mv-1")
    else Admitted to queue
        Note over Inbox,Sim: Next tick (20 Hz): Game.step(dt)
        Sim->>Inbox: drainTickBatch() (atomic slice swap)
        Sim->>Sim: router.handleMove -> movement.Move (clamp + set path)
        Sim->>Adapter: Bus.Publish(MoveResolved {CorrelationID: "mv-1"})
        Adapter-->>Pump: hub.Send(response player.move, request_id: "mv-1")
        Pump-->>Client: response: player.move {success: true}
        Sim->>Sim: step 2: Movement.Tick advances position along path
        Sim->>Sim: step 4: broadcastSnapshots (StageSnapshotUpdated{Initial: false})
        Sim->>Adapter: Bus.Publish(StageSnapshotUpdated{Initial: false})
        Adapter-->>Pump: hub.SendSnapshot (1-slot latest-wins)
        Pump-->>Client: event: snapshot
    end
```

---

## 5. Game-Generated Event Crossing Modules (Portal Transition via `stage.EventBus`)

Actions like entering a portal door use the **game-scoped** `stage.EventBus` so systems never remove players from `Stage.Players` while other tick logic is still running. [`Game.events.Flush()`](../../server/internal/game/game.go) executes the transition cleanly at step 3 of the tick and emits new cross-module events back onto `events.Bus`.

```mermaid
sequenceDiagram
    participant Client as Browser Client
    participant Adapter as gameAdapter
    participant Step as Game.step / router
    participant DoorSys as systems.Door
    participant StageBus as stage.EventBus (s.Events)
    participant Handler as Game.handleStageTransition

    Client->>Adapter: request: door.open {target_id: innDoor}
    Adapter->>Step: DoorOpenRequested -> gameInbox -> drainTickBatch()
    Step->>DoorSys: Open(stage, characterID, actorID, targetID)
    Note over DoorSys: Target has PortalComponent -> defer stage swap
    DoorSys->>StageBus: Emit(StageTransitionEvent)
    DoorSys-->>Step: return nil
    Step->>Adapter: InteractionResolved {Action: InteractionDoorOpen, Success: true}
    Adapter-->>Client: response: door.open {success: true}

    Note over Step: step 2: Movement.Tick finishes on active stages
    Step->>StageBus: step 3: g.events.Flush()
    StageBus->>Handler: handleStageTransition(evt)
    Handler->>Handler: FromStage.RemovePlayer(characterID) (destroys ECS entity, clears Player.EntityID)
    Handler->>Adapter: Bus.Publish(PlayerLeftStage) -> remaining players on FromStage
    Handler->>Handler: session -> StageLoading (pendingStageID = destStage)
    Handler->>Adapter: Bus.Publish(StageLoadAssigned) -> transitioning client
    Adapter-->>Client: event: stage.load (destination stage)
    Note over Client,Adapter: Client replies stage.loaded -> destination stage<br/>spawns a fresh ECS entity and sends a new local_entity_id
```
