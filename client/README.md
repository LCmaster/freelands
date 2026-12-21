# Freelands — Web Client

3D isometric web client built with SvelteKit 3, Svelte 5, TypeScript, Three.js / Threlte, and Tailwind CSS 4.

## Project Structure

```text
client/
├── src/
│   ├── env.ts                     # Public env configuration (PUBLIC_API_URL, PUBLIC_WS_URL)
│   ├── lib/
│   │   ├── auth/                  # Credential validation, localStorage/sessionStorage adapter, reactive session store
│   │   ├── components/            # Reusable medieval UI kit (ui/) + auth/, lobby/, play/ components
│   │   ├── data/schema.ts         # Shared TypeScript types for data/stages & archetypes
│   │   ├── game/                  # Threlte 3D scene, entities, interactables
│   │   ├── knowledge/             # Mock Knowledge Atlas models, evaluator, dataset, controller, specs
│   │   ├── net/                   # REST auth/status clients & WebSocket GameConnection
│   │   └── protocol/              # Protocol codec, actions, error codes, Vitest specs
│   └── routes/
│       ├── +layout.ts / .svelte   # Client-only SPA shell & startup session verification
│       ├── +page.svelte           # Frontier landing page
│       ├── login/+page.svelte     # Account sign-in screen (with Remember Me & server status)
│       ├── register/+page.svelte  # Account creation screen (redirects to /login on success)
│       ├── lobby/+page.svelte     # Authenticated 3-column lobby, server status, Character Slots & Summary
│       └── play/+page.svelte      # 3D stage viewport, HUD, stage chat, reconnect overlay
├── static/ui/                     # Dusk frontier backdrops & tileable material textures
└── package.json
```

## Running Locally

```bash
cd client
pnpm install
pnpm run dev
```

Make sure the Go server is running (see `../server/README.md`), open the Vite URL, create an account on `/register` (or sign in on `/login`), and click **Enter World** from `/lobby`.

### Environment Variables

| Variable         | Default                     | Description                   |
| ---------------- | --------------------------- | ----------------------------- |
| `PUBLIC_API_URL` | `http://localhost:4321/api` | Game server HTTP API base URL |
| `PUBLIC_WS_URL`  | `ws://localhost:4321/ws`    | Game server WebSocket URL     |

### Controls

- **Left-click ground:** Move toward clicked point
- **Left-click interactable:** Interact when in range, or walk into range when out of range
- **Right-click / middle-click drag:** Rotate isometric camera
- **Mouse wheel:** Zoom in / out
- **`E` key:** Interact with the nearest in-range interactable
- **`I` key:** Toggle Inventory panel
- **`K` key:** Toggle Knowledge Atlas (local mock preview)

## Scripts

```bash
pnpm run dev                         # Start Vite dev server
pnpm run check                       # SvelteKit sync + svelte-check TypeScript diagnostics
pnpm run lint                        # Prettier + ESLint checks
pnpm exec vitest run --project server # Run server-environment Vitest unit tests once
pnpm run test:unit                   # Run Vitest in watch mode
- `pnpm run build` — Production build

See [`../docs/client/knowledge-graph.md`](../docs/client/knowledge-graph.md) for the client Knowledge Atlas architecture and mock data notes.
```
