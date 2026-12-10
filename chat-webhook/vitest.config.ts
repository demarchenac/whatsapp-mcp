import { defineConfig } from "vitest/config";

export default defineConfig({
	test: {
		maxWorkers: 1,
		pool: "forks",
		testTimeout: 15000,
		hookTimeout: 15000,
	},
});
