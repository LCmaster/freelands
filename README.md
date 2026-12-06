# Freelands

An open-source, 3D isometric fantasy MMORPG built for the web.

Freelands is a shared fantasy world where players are free to explore, fight, craft, trade, discover ancient places and forge their own adventures.

No predefined classes. No predetermined destiny. Your journey is yours to shape.

## Tech Stack

- **Client:** SvelteKit, Svelte 5, TypeScript, Three.js / Threlte, Tailwind CSS
- **Server:** Go
- **Communication:** HTTP REST (Auth & Discovery) + WebSocket (JSON)

## Project Structure

```text
freelands/
├── client/    # SvelteKit + Threlte 3D web client
├── data/      # Shared archetype catalog and stage JSON definitions
├── docs/      # Design and network protocol documentation
├── server/    # Authoritative Go game server
└── README.md
```

## Running Locally

### Server

```bash
cd server
go run ./cmd/server
# or with Air live-reload (watches server/ and data/):
air
```

The server listens on `http://localhost:4321` by default (`GET /api/health` and `GET /ws`).

### Client

```bash
cd client
pnpm install
pnpm run dev
```

Open the Vite dev URL (typically `http://localhost:5173`), enter a username and password, and click **Register** (first time) or **Login** to connect.

## Documentation

* **New to the codebase?** Start with [Architecture Overview](docs/architecture/overview.md), [Guided Code Tour](docs/getting-started/code-tour.md), and [Go Concepts Used in Freelands](docs/getting-started/go-concepts.md).
* **Architecture & Specs:**
  * [Package Responsibilities](docs/architecture/package-responsibilities.md)
  * [Execution Flows](docs/architecture/flows.md)
  * [Architecture Decision Records](docs/decisions/)
  * [Server Engineering Reference](docs/SERVER_ARCHITECTURE.md)
  * [Network Protocol Specification](docs/NETWORK_PROTOCOL.md)
  * [Game Design Document](docs/GDD.md)
* **Developer Guides & Contributing:**
  * [Contributing Guide](CONTRIBUTING.md)
  * [Server Guide](server/README.md)
  * [Client Developer Guide](client/README.md)

## License

- Source code: [Apache License 2.0](LICENSE)
- Original game assets: [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/)

Freelands is a work in progress. Contributions and community involvement are welcome.
