# Freelands — Web Client

3D isometric web client built with SvelteKit 3, Svelte 5, TypeScript, Three.js / Threlte, and Tailwind CSS 4.

## Project Structure

```text
client/
├── src/
│   ├── env.ts                     # Public env configuration (PUBLIC_WS_URL)
│   ├── lib/
│   │   ├── data/schema.ts         # Shared TypeScript types for data/stages & archetypes
│   │   ├── game/                  # Threlte 3D scene, entities, interactables
│   │   ├── net/connection.ts      # WebSocket client connection & request/event wrapper
│   │   └── protocol/              # Protocol codec, actions, error codes, Vitest specs
│   └── routes/
│       ├── +layout.svelte
│       └── +page.svelte           # Stage viewport, connection HUD, stage chat overlay
└── package.json
```

## Running Locally

```bash
cd client
pnpm install
pnpm run dev
```

Make sure the Go server is running (see `../server/README.md`), then open the Vite URL and click **Connect**.

### Environment Variables

| Variable        | Default                  | Description               |
| --------------- | ------------------------ | ------------------------- |
| `PUBLIC_WS_URL` | `ws://localhost:4321/ws` | Game server WebSocket URL |

### Controls

- **Left-click ground:** Move toward clicked point
- **Left-click interactable:** Interact when in range, or walk into range when out of range
- **Right-click / middle-click drag:** Rotate isometric camera
- **Mouse wheel:** Zoom in / out
- **`E` key:** Interact with the nearest in-range interactable

## Scripts

```bash
pnpm run dev        # Start Vite dev server
pnpm run check      # SvelteKit sync + svelte-check TypeScript diagnostics
pnpm run lint       # Prettier + ESLint checks
pnpm run test:unit  # Run Vitest unit tests
pnpm run build      # Production build
```
