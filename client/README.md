# Freelands — Web Client

3D isometric web client built with SvelteKit 3, Svelte 5, TypeScript, Three.js / Threlte, and Tailwind CSS 4.

```bash
pnpm install                          # install dependencies (from client/)
pnpm run dev                          # start Vite dev server
pnpm run check                        # SvelteKit sync + svelte-check
pnpm run lint                         # Prettier + ESLint
pnpm exec vitest run --project server # run unit tests once
```

Full documentation lives at the repository root:
- [README.md](../README.md) — setup, env vars (`PUBLIC_API_URL`, `PUBLIC_WS_URL`), and controls
- [CONTRIBUTING.md](../CONTRIBUTING.md) — checks, "where to start" table, and contributor workflow
- [docs/ARCHITECTURE.md](../docs/ARCHITECTURE.md) — client architecture & Knowledge Atlas reference
- [docs/NETWORK_PROTOCOL.md](../docs/NETWORK_PROTOCOL.md) — wire protocol specification
