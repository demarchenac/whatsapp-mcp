# chat-webhook

- Keep the core independent of research, ticketing, T3, and other applications.
- Request, result, and response middleware use explicit `await next()` semantics.
- Queueing and business deduplication are optional policies. Persist their acceptance atomically.
- Channel adapters enforce authentication and current access policy at delivery time.
- Results cannot choose or replace the original reply destination.
- Callback retries and uncertain sends must not produce duplicate outbound messages.
- Use synthetic channels and workers in automated tests.
- Keep TypeScript files below 300 lines and use pnpm, Biome, and Vitest.
- `pnpm verify` checks formatting, types, behavior, and built exports.
