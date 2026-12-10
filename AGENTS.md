# WhatsApp MCP

This fork provides a scoped WhatsApp MCP and optional generic chat middleware. Read
`docs/readiness.md` and preserve its distinction between offline evidence and
real-account verification.

- Keep Go and Python source files under 300 lines. Use early returns and named options.
- Configuration, account state, tokens, and downloaded media live outside this checkout.
- Sending stays disabled by default. An empty chat policy denies all access.
- MCP tools cannot change the administrator's allowed chats or enable sending.
- Enforce policy in the bridge and historical database reads, including direct calls.
- Keep HTTP loopback-only, authenticated, bounded, and isolated from browser origins.
- Never log chat content, keys, bearer tokens, or raw protocol upload responses.
- `make setup`, `make verify`, and `make build` are the local checks. The Go suite
  includes a real stdio MCP client against a synthetic authenticated bridge.
- Automated tests use synthetic messages and mocked WhatsApp operations, never a real account.
- Do not count vendored dependencies' tests as application coverage.
- Follow Conventional Commits. Preserve the upstream MIT attribution.
- `chat-webhook/` uses TypeScript, pnpm, Biome, and Vitest. Its middleware core must
  stay independent of application prompts, research files, and agent providers.
