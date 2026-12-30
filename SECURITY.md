# Security Policy

## Supported versions

Only the latest release on `main` receives security fixes. `dev` is a preview branch.

## Reporting a vulnerability

Do **not** open a public issue for a vulnerability.

Use GitHub's private vulnerability reporting (Security → Report a vulnerability) on
this repository. Include:

- affected version or commit,
- reproduction steps,
- impact (what an attacker gains),
- any suggested fix.

You can expect an acknowledgement within 72 hours and a status update within 7 days.
Please give us a reasonable window to ship a fix before public disclosure.

## Trust model

HCP is an infrastructure control panel. An account with the `ADMIN` role is
equivalent to root on every host it can reach:

- The engine executes SSH commands on registered hosts, including `sudo`.
- The engine talks to the Docker socket and can manage containers.
- Integrations (Prometheus, OpenSearch, S3, webhooks) fetch URLs configured by
  an administrator. Those URLs are trusted input and are not an SSRF boundary.
- Stored credentials are encrypted with `APP_ENCRYPTION_KEY`. Losing that key
  means losing the stored secrets; it is never recoverable.

Operational requirements:

- Serve HCP over HTTPS only; session cookies are `Secure` when TLS is detected.
- Keep `APP_ENCRYPTION_KEY` secret and out of backups of the database alone.
- Restrict network access to the panel; use the IP allowlist feature when exposing it.
- Rate limiting is enforced per engine instance. Multi-replica deployments need
  a shared limiter (reverse proxy or Redis) in front.
