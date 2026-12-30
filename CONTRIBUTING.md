# Contributing to LinkLab

Thank you for helping build an open, honest, self-hosted network management console!

## Development Setup

```bash
# Backend
go vet ./...
go test -race ./...

# Frontend
cd web
pnpm install
pnpm run test
pnpm run build

# Run explicit Demo Mode locally
make demo
```

## Engineering Rules

1. **No fabricated production metrics**: Missing/unsupported values must use `model.Missing`, `model.Unsupported`, or `model.Unbound` and render as `—`.
2. **No hardcoded personal setups**: Keep hardware models, IPs, MACs, regions, and node lists strictly dynamic.
3. **Never leak secrets**: Run `config.RedactString` on logs/errors/exports and never commit real credentials, MACs, or private configs.
4. **License hygiene**: Do not copy source code from noncommercial or AGPL repositories into this MIT-licensed codebase.
5. **Test real paths**: Prefer local Unix sockets, `httptest.Server`, real SQLite files, and real compiled test binaries over mocked stubs.
