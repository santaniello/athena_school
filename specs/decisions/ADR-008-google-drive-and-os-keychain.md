# ADR-008 — Google Drive Access and the OS Keychain

**Status:** Accepted
**Date:** 2026-12-31

---

## Context

Backups live on the same disk as the data. [Spec 1.18](../phases/phase-01-desktop-mvp/18-google-drive-backup.md)
copies them to the user's Google Drive, which needs long-lived Google
credentials. The repository is public, and until now every secret lived in
`~/.athena/config.yaml` in plain text.

## Decision

1. **Each user brings their own OAuth client** (type Desktop app). Nothing of
   Google is in the repository or the binary, and no shared project has to be
   maintained. The cost is a one-time setup in the Google Cloud console.
2. **Only the `drive.file` scope.** Athena sees only the files it created, so a
   leaked token does not expose the rest of the Drive. The cost is that the user
   names a folder instead of picking an existing one.
3. **Google secrets live in the OS keychain**, through the
   `internal/domain/secret` port and `zalando/go-keyring` (Secret Service over
   D-Bus, no CGO). There is no fallback to a file: without a keychain the
   feature is unavailable, which is acceptable because it is optional.
4. **A small REST client instead of the Google SDK.** Six calls do not justify
   its dependency tree. OAuth uses `golang.org/x/oauth2`, since PKCE and the
   token refresh are not worth writing by hand.

## Consequences

- The security rule in `AGENTS.md` now lists the keychain as a place for secrets.
- The OpenRouter key stays in `config.yaml` for now. It can move behind the same
  port, but the app cannot work without that key, so it needs a fallback and its
  own spec.
