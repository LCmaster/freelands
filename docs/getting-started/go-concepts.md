# Go Concepts Used in Freelands

This guide explains the specific Go language features and standard-library idioms you will see when reading the Freelands server. Every section points directly to where that pattern lives in this codebase and why it is used there.

If you have not walked through the codebase yet, pair this page with the [Guided Code Tour](code-tour.md).

---

## 1. Structs, Pointers, Value Receivers, and `Options` Constructors

* **Value vs. pointer receivers:**
  * Most stateful services (`*Game`, `*Network`, `*events.Bus`, `*stage.Stage`, `*gameInbox`) use **pointer receivers** (`func (g *Game) Start(...)`) because methods mutate fields on the shared instance or hold a mutex (copying a `sync.Mutex` by value breaks synchronization).
  * Component structs in [`internal/game/stage/components.go`](../../server/internal/game/stage/components.go) intentionally define `ComponentName() string` with a **value receiver** (`func (DoorComponent) ComponentName() string`), because Go only lets both value (`DoorComponent{}`) and pointer (`&DoorComponent{}`) values satisfy an interface when the method uses a value receiver.
* **`Options` + constructor pattern (`New`):** Every module takes a plain `Options` struct instead of raw config objects (for example, [`game.New(opts Options, bus *events.Bus)`](../../server/internal/game/game.go) and [`network.New(opts Options, bus *events.Bus, authSvc AuthService)`](../../server/internal/network/network.go)). Zero-value fields fall back to safe package defaults (such as `logger.Nop()`), keeping tests concise.

---

## 2. Consumer-Defined Interfaces & Dependency Boundaries

In Go, interfaces are satisfied **implicitly** — a type does not write `implements Foo`. Because of that, Freelands defines small interfaces on the **caller's** side:

* [`network.AuthService`](../../server/internal/network/auth_handler.go) lists only the 4 methods `network` needs (`Register`, `Login`, `Logout`, `ValidateToken`). `auth.Service` happens to have matching signatures without importing `network`.
* [`auth.AccountStore`, `TokenStore`, and `PasswordHasher`](../../server/internal/auth/store.go) let `auth.Service` stay independent of whether storage is in-memory today or SQLite tomorrow.
* [`game.tickSystem`](../../server/internal/game/game.go) is an unexported 2-method interface (`Name()`, `Tick(*stage.Stage, float64)`) so `Game.step` can loop cleanly over tickable systems.

Notice we do **not** add interfaces where there is only one concrete caller/owner boundary already decoupled by `events.Bus` (for example, `App` holds concrete `*network.Network` and `*game.Game`).

---

## 3. Goroutines, Channels, and `select`

A goroutine is a lightweight concurrent execution path started with `go fn()`. Channels pass values or signal events between goroutines safely, and `select` lets a goroutine wait on whichever channel becomes ready first:

* **Running modules concurrently (`App.Run`):** [`server/internal/app/app.go`](../../server/internal/app/app.go) launches `go a.game.Run(gameCtx)` and `go a.network.Run(netCtx)`, then waits in a `select` on `<-ctx.Done()`, `<-fatalErr`, and `<-a.game.Fatal()`.
* **Signal channels (close-to-broadcast):** Closing a `chan struct{}` wakes *every* goroutine waiting on it without sending values. Freelands uses `stopCh`, `runningCh`, `stoppedCh`, and `fatalCh` in [`game.go`](../../server/internal/game/game.go), plus `readyCh`, `httpQuiescedCh` ([`network.go`](../../server/internal/network/network.go)), and `quiescedCh` ([`ws_handler.go`](../../server/internal/network/ws_handler.go)).
* **Prioritized non-blocking reads (`client.writePump`):** In [`internal/network/client.go`](../../server/internal/network/client.go), `writePump` runs an inner `select` with `default:` checking `c.reliable` *first*, and only falls back to reading either `c.reliable` or `c.snapshots` if `c.reliable` is currently empty. In `sendSnapshot`, a 2-step `select` evicts an unread stale snapshot so the channel always holds at most the latest tick.

---

## 4. `context.Context` & Cancellation

A `context.Context` carries cancellation signals and deadlines down call trees:

* **Root OS signal context:** [`cmd/server/main.go`](../../server/cmd/server/main.go) creates `ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)` so pressing `Ctrl+C` cancels `ctx`.
* **Fresh per-phase timeout contexts:** In [`app.go`](../../server/internal/app/app.go), once root `ctx` is already cancelled, `App.Run` cannot pass that dead `ctx` to `Stop` (operations would time out instantaneously). Instead, it creates `context.WithTimeout(context.Background(), netBudget)` for `Network.Stop` and a separate `context.WithTimeout(context.Background(), gameBudget)` for `Game.Stop`/`EmergencyStop`, always calling `defer cancel()` so timer resources are released.
* **Linking parent shutdown to connection contexts (`context.AfterFunc`):** [`ws_handler.go`](../../server/internal/network/ws_handler.go) registers `unlinkStop := context.AfterFunc(h.stopCtx, cancelConn)` so cancelling `stopCtx` on server shutdown immediately cancels every active WebSocket's `connCtx` (and `defer unlinkStop()` unregisters it cleanly when a client disconnects earlier).

---

## 5. Mutexes, Atomics, `sync.Once`, and `sync.WaitGroup`

Go gives explicit primitives for synchronizing shared memory:

* **`sync.Mutex` (exclusive lock):** Guards short in-memory mutations such as [`gameInbox.mu`](../../server/internal/game/inbox.go) (`enqueue` vs `takeBatch` vs `closeAndDrain`) and [`Game.mu`](../../server/internal/game/game.go) (state transitions and `unsubs`). Rule in this codebase: **never publish on `events.Bus` or perform network I/O while holding a mutex.**
* **`sync.RWMutex` (many readers OR one writer):** Used in [`events.Bus`](../../server/internal/events/bus.go) and [`network/hub.go`](../../server/internal/network/hub.go). Notice `bus.Publish` holds `RLock()` *only long enough to copy the subscriber slice*, then unlocks before calling handlers — preventing deadlocks if a handler calls `On`, `unsub`, or `Publish`.
* **`sync/atomic` (lock-free single flags):** `atomic.Bool` prevents data races on standalone lifecycle flags such as `App.started` (`CompareAndSwap`), `Game.faulted`, `Game.emergencyStop`, and `Network.httpQuiesced` / `unsubbed`.
* **`sync.Once` (run-at-most-once guarantee):** Ensures an action executes once even if multiple goroutines race to call it — e.g., `stopOnce`, `finalizeOnce`, and `fatalOnce` in `Game`, `quiesceOnce` in `wsHandler`, and the idempotent unsubscribe closure returned by `events.On`.
* **`sync.WaitGroup` (wait for N goroutines) + LIFO `defer`:** [`wsHandler`](../../server/internal/network/ws_handler.go) increments `h.wg.Add(1)` under `h.mu` only when `!h.closed`, registers `defer h.releaseConn()` (which decrements `activeConns` and calls `h.wg.Done()`) *first*, and registers `defer` (`SessionDisconnected` publish) *later*. Because Go runs `defer`s last-in-first-out, `SessionDisconnected` always finishes publishing before `h.wg.Done()` lets `h.wg.Wait()` unblock.

---

## 6. Errors: Sentinels, Wrapping, `Is`, `As`, and `Join`

* **Sentinel errors (`var Err... = errors.New(...)`):** Fixed exported values callers can match programmatically using `errors.Is(err, target)` even across layers — e.g., `auth.ErrUsernameTaken`, `game.ErrLifecycleOverflow`, `network.ErrShutdownIncomplete`, `network.ErrShutdownTimeout`, `app.ErrIncompleteNetworkShutdown`, `app.ErrNetworkShutdownTimeout`.
* **Error wrapping (`fmt.Errorf("...: %w", err)`):** Adds module/phase context while keeping the underlying sentinel inspectable via `errors.Is`.
* **Typed error structs (`errors.As`):** Used when an error carries structured fields, such as [`*protocol.ProtocolError`](../../server/internal/protocol/errors.go) (Wire `Code` + `Message`) and [`*stage.DoorLockedError`](../../server/internal/game/stage/errors.go) (locked door greeting text inspected in `router.handleDoorOpen`).
* **`errors.Join(...)`:** Combines multiple independent errors into one without losing any sentinel check (`errors.Is` checks every joined branch) — used in `App.Run` shutdown and `Network.Stop`.

---

## 7. Generics and Range-Over-Func Iterators (`iter.Seq`)

Freelands uses Go generics sparingly where type safety removes repetitive boilerplate:

* **`events.On[T any](bus, fn)`** ([`internal/events/bus.go`](../../server/internal/events/bus.go)): uses `reflect.TypeFor[T]()` so subscribers write typed `func(evt gameevents.MoveRequested)` callbacks with compile-time type checking.
* **`protocol.DecodePayload[T any](msg)`** ([`internal/protocol/protocol.go`](../../server/internal/protocol/protocol.go)): decodes JSON into concrete struct `T` and runs `Validate()` if `*T` implements `protocol.Validator`.
* **`stage.Get[T]` / `stage.Set[T]` / `stage.Comp[T]()`** ([`internal/game/stage/ecs.go`](../../server/internal/game/stage/ecs.go)): stores per-component maps indexed by `reflect.TypeFor[T]()` while giving callers typed `*T` pointers without manual type assertions.
* **Iterators (`iter.Seq[EntityID]`):** `Query.Iter(s.ECS)` and `Store.Entities()` yield matching entities directly to standard `for id := range snapshotQuery.Iter(s.ECS)` loops cleanly without allocating intermediate slices.

---

## 8. Testing & Go's Race Detector (`-race`)

* **White-box vs. black-box test packages:**
  * `package game` (`inbox_test.go`, `game_test.go`) and `network/adapter_test.go` (`package network`) inspect unexported internals (`gameInbox`, `sessions`, `mapInteractionAction`).
  * `package app_test`, `package events_test`, and `network_test.go` (`package network_test`) test public APIs from the outside like a real caller.
* **`t.Helper()` and `t.Cleanup()`:** Helper functions call `t.Helper()` so failure line numbers point to the test case, not inside the helper. `t.Cleanup(...)` guarantees barriers/sockets close even if an assertion fails early.
* **Deterministic barriers instead of `time.Sleep`:** Shutdown and timeout tests block on explicit channels (`entered`, `release`) rather than guessing timings.
* **The race detector (`go test -race -count=1 ./...`):** Compiles instrumentation that catches unsynchronized concurrent reads/writes at runtime (`-count=1` disables Go's test cache so tests actually re-run). Always run with `-race` after editing concurrent or lifecycle code.

---

## Further Reading

* For deep lock-order invariants across modules, see [docs/SERVER_ARCHITECTURE.md](../SERVER_ARCHITECTURE.md).
* For visual traces of startup, shutdown, and requests, see [Execution Flows](../architecture/flows.md).
