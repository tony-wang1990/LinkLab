# Security Model & Reporting

## Core Safeguards

- **Local-first by default**: binds to `127.0.0.1:8420` and refuses wildcard/public binds unless `--allow-public-bind` is explicitly supplied.
- **Strong authentication**: Argon2id password hashing (`m=64MB, t=2, p=2`) with first-run admin bootstrap (no weak default production passwords).
- **Persistent, revocable sessions**: optional `Remember this device` (30-day TTL) stores only the **SHA-256 hash** of random 256-bit tokens inside SQLite, delivered via `HttpOnly; SameSite=Lax` cookies (`Secure` when TLS is active). Sessions survive browser close and daemon restart, and are invalidated immediately upon logout, revocation, user disable, or password reset.
- **Never stores secrets in browser storage or URLs**: no plaintext tokens in query parameters or `localStorage`.
- **CSRF & Origin protection**: all mutating API endpoints verify both `Origin`/`Referer` host match and the per-session `X-CSRF-Token` header.
- **RBAC**: strict `admin` vs `viewer` (read-only) separation enforced server-side on every mutating endpoint, backup export, update action, and user management route.
- **Confirmation gates**: high-risk mutations (exit switch, device pause/limit, policy commit, updates, backup restore) require explicit `confirm: true` in the request body.
- **No arbitrary web shell**: neither `linklab` nor `linklab-agent` exposes arbitrary command execution endpoints.
- **Secret redaction**: `internal/config/redact.go` scrubs `tsubasa://` passwords, `via=` params, `TSUBASA_PASSWORD`, Bearer tokens, private keys, and session cookies before writing logs, errors, events, or backups.
- **Cryptographic update integrity**: fails closed if Ed25519 signature (`SHA256SUMS-<ver>.sig`), SHA-256 archive hash, ELF architecture, or `-version` smoke verification fails.

## Known Operational Limits

- Plain HTTP should only be used over loopback; place LinkLab behind HTTPS (Caddy, Nginx, or `--tls-cert/--tls-key`) for LAN access.
- `linklab-agent` relies on Bearer token authentication — deploy it over TLS or a private WireGuard/mesh link rather than plain HTTP over the public internet.
- Anyone with filesystem read access to `/var/lib/linklab/linklab.db` can inspect hashed sessions and redacted metadata; protect the data directory with `0750` permissions.
