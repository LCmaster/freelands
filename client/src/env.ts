import { defineEnvVars } from '@sveltejs/kit/env';

export const variables = defineEnvVars({
	PUBLIC_API_URL: {
		public: true,
		schema: (value) => value || 'http://localhost:4321/api',
		description: 'HTTP API base URL for the Freelands game server'
	},
	PUBLIC_WS_URL: {
		public: true,
		schema: (value) => value || 'ws://localhost:4321/ws',
		description: 'WebSocket URL for the Freelands game server'
	}
});
