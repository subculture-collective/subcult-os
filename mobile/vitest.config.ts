import { fileURLToPath } from 'node:url';

import { defineConfig } from 'vitest/config';

export default defineConfig({
	resolve: {
		alias: { '@': fileURLToPath(new URL('./src', import.meta.url).href) },
	},
	test: {
		environment: 'node',
		include: ['src/api/**/*.test.ts', 'src/modules/**/*.test.ts', 'src/tickets/**/*.test.ts', 'src/theme/**/*.test.ts', 'src/ui/**/*.test.ts'],
	},
});
