import { defineConfig } from "tsdown";

export default defineConfig({
	entry: {
		index: "src/index.ts",
		sqlite: "src/sqlite.ts",
		whatsapp: "src/whatsapp.ts",
		http: "src/http.ts",
		example: "examples/whatsapp.ts",
	},
	platform: "node",
	target: "node24",
	format: "esm",
	dts: true,
	clean: true,
});
