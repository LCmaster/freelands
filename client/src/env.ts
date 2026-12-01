import { defineEnvVars } from '@sveltejs/kit/env';

export const variables = defineEnvVars({
	PUBLIC_WS_URL: {
		public: true,
		schema: (value) => value || 'ws://localhost:4321/ws',
		description: 'WebSocket URL for the Freelands game server'
	}
});
