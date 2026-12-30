import { createReadStream, existsSync, statSync } from 'node:fs';
import { resolve } from 'node:path';
import type { Plugin } from 'vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vitest/config';
import { playwright } from '@vitest/browser-playwright';
import adapter from '@sveltejs/adapter-auto';
import { sveltekit } from '@sveltejs/kit/vite';

const SAFE_SEGMENT = /^[a-z0-9_.-]+$/i;

function freelandsDataAssetsPlugin(): Plugin {
	const dataRoot = resolve(process.cwd(), '../data');
	return {
		name: 'freelands-data-assets',
		configureServer(server) {
			server.middlewares.use((req, res, next) => {
				const rawPath = (req.url ?? '').split('?')[0];
				const stageMatch = /^\/api\/stages\/([^/]+)\/visual\.glb$/.exec(rawPath);
				const charMatch = /^\/api\/assets\/characters\/([^/]+)$/.exec(rawPath);
				let filePath: string | null = null;
				if (stageMatch && SAFE_SEGMENT.test(stageMatch[1])) {
					filePath = resolve(dataRoot, 'stages', stageMatch[1], 'visual.glb');
				} else if (
					charMatch &&
					SAFE_SEGMENT.test(charMatch[1]) &&
					charMatch[1].endsWith('.glb')
				) {
					filePath = resolve(dataRoot, 'assets', 'characters', charMatch[1]);
				}
				if (!filePath || !filePath.startsWith(dataRoot) || !existsSync(filePath)) {
					next();
					return;
				}
				const stat = statSync(filePath);
				if (!stat.isFile()) {
					next();
					return;
				}
				res.statusCode = 200;
				res.setHeader('Content-Type', 'model/gltf-binary');
				res.setHeader('Content-Length', String(stat.size));
				res.setHeader('Cache-Control', 'no-cache');
				createReadStream(filePath).pipe(res);
			});
		}
	};
}

export default defineConfig({
	plugins: [
		freelandsDataAssetsPlugin(),
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				// Force runes mode for the project, except for libraries. Can be removed in svelte 6.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},

			// adapter-auto only supports some environments, see https://svelte.dev/docs/kit/adapter-auto for a list.
			// If your environment is not supported, or you settled on a specific environment, switch out the adapter.
			// See https://svelte.dev/docs/kit/adapters for more information about adapters.
			adapter: adapter()
		})
	],
	test: {
		expect: { requireAssertions: true },
		projects: [
			{
				extends: './vite.config.ts',
				test: {
					name: 'client',
					browser: {
						enabled: true,
						provider: playwright({
							...(process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH
								? { launchOptions: { executablePath: process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH } }
								: {})
						}),
						instances: [{ browser: 'chromium', headless: true }]
					},
					include: ['src/**/*.svelte.{test,spec}.{js,ts}'],
					exclude: ['src/lib/server/**']
				}
			},

			{
				extends: './vite.config.ts',
				test: {
					name: 'server',
					environment: 'node',
					include: ['src/**/*.{test,spec}.{js,ts}'],
					exclude: ['src/**/*.svelte.{test,spec}.{js,ts}']
				}
			}
		]
	}
});
