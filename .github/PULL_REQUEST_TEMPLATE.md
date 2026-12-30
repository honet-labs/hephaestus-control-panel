## What

<!-- One paragraph: what changes and why. Link the issue. -->

## How tested

- [ ] `go build ./... && go test ./...`
- [ ] `cd web && npm run typecheck && npm test`
- [ ] Manual check on a real host (describe below)

## Checklist

- [ ] No new dead code or commented-out blocks
- [ ] New/changed behaviour has a test or a manual verification note
- [ ] Secrets are never logged or stored unencrypted
- [ ] Incremental SQL is a new `internal/database/migrations/upgrade_NNNNNN_*.sql`
      file with the next free number (shipped files are never edited)
