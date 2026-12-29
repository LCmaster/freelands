# Freelands — Game Server

Authoritative Go game server (`go 1.27+`) using SQLite (`modernc.org/sqlite`), HTTP REST, and WebSockets.

```bash
make server-run    # or: go run ./cmd/server (from server/)
make server-check  # gofmt + go vet + go test -race -count=1 ./...
```

Full documentation lives at the repository root:
- [README.md](../README.md) — setup, endpoints, and env/CLI configuration table
- [CONTRIBUTING.md](../CONTRIBUTING.md) — checks, "where to start" table, boundaries, and feature recipe
- [docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) — module topology, concurrency invariants, flows, and key decisions
- [docs/NETWORK_PROTOCOL.md](../docs/NETWORK_PROTOCOL.md) — wire protocol specification
