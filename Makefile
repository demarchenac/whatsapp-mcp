.PHONY: setup test audit verify build setup-comms test-comms

setup-comms:
	cd chat-webhook && pnpm install --frozen-lockfile

test-comms:
	cd chat-webhook && pnpm verify

setup:
	cd whatsapp-mcp-server && uv sync --locked

test:
	cd whatsapp-mcp-server && uv run --locked ruff check .
	cd whatsapp-mcp-server && uv run --locked ruff format --check .
	cd whatsapp-mcp-server && uv run --locked pytest -q
	cd whatsapp-bridge && go vet ./...
	cd whatsapp-bridge && go test -race -cover ./...

audit:
	cd whatsapp-mcp-server && uv run --locked pip-audit
	cd whatsapp-bridge && go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

verify: test audit

build:
	cd whatsapp-bridge && go build -o bridge .
