# Phase 1.18 — Google Drive backup

## Goal

Every backup the user makes ([17-backup.md](17-backup.md)) is also copied to a
folder of their Google Drive, and can be restored straight from there. The
integration is opt-in, stores no Google secret in the repository, the binary or
a plain file, and has access only to what Athena itself created in the Drive.
See [ADR-008](../../decisions/ADR-008-google-drive-and-os-keychain.md).

## Scope

- Linux only. The code must still compile for the Windows release build, where
  the feature is neither tested nor supported.
- Out of scope: encrypting the zip, choosing an existing folder, moving the
  OpenRouter key to the keychain (separate issue).

## Behaviour

- The user creates their own OAuth client of type **Desktop app** and types its
  client ID and client secret (the secret is optional, Google documents it so).
- **Connect** opens the system browser. After the consent, Athena finds or
  creates the folder with the chosen name (default `Athena Backups`) and turns
  the copy on.
- **Create backup** stores the zip locally and then uploads it when the copy is
  on. A failed upload keeps the local backup and tells the user; **Send to
  Drive** retries it.
- The safety backup made before a restore stays local, so a restore does not
  depend on an upload.
- Local and Drive backups are two lists; deleting one copy never touches the
  other. Deleting in Drive moves the file to the trash.
- **Restore** from Drive downloads and verifies the zip to a temporary owner-only
  directory, before any operation is suspended or anything is replaced, and
  then follows the same path as a local restore. The download is not kept.
- Changing the folder name finds or creates another folder. Earlier backups stay
  where they are and are not listed any more.
- A folder deleted in Drive is reported, not silently recreated; saving the
  folder again recreates it.
- **Disconnect** revokes the access at Google and removes everything from the
  keychain and the config. If Google cannot be reached the local secrets are
  removed all the same and the user is told to remove the access by hand. The
  backups in Drive are kept.
- The factory reset also disconnects.

## Security

| Data | Where |
|---|---|
| Client ID, client secret, refresh token | OS keychain (Secret Service), one entry. No file fallback |
| Access token | memory only |
| Connected, enabled, folder name and ID | `config.yaml`, section `google_drive`; never in a backup |

- OAuth authorization code flow with PKCE S256 and a random `state` compared in
  constant time. The callback listens on `127.0.0.1` on a random port, only
  during the login (5 minutes at most, cancellable). A request with a wrong
  `state` gets a 400 and does not end the login. The answer page is static.
- The only scope is `drive.file`; the granted scope is checked.
- The authenticated client never follows redirects, and an upload session URL is
  accepted only on the API's own scheme and host.
- Errors are sentinels: no response body, URL or token. The log redaction also
  masks Google tokens and client secrets.
- No binding returns a secret.
- What comes from Drive is untrusted: names go through `ValidName`, the size is
  capped, the SHA-256 is checked on upload and download, and the zip goes
  through every check of a local restore. The properties of a Drive file are
  only used to list it.
- The keychain is read only once the config says Drive is connected, so opening
  the Backup screen never asks to unlock it otherwise.

## Design

- `internal/domain/secret`: the `Store` port, `ErrNotFound`, `ErrUnavailable`.
- `internal/domain/backup`: the ports `RemoteAccount` and `RemoteStore`.
  `Archive` gains `Read` and `OpenFrom`.
- `internal/application/backup.RemoteService`: the use cases of the Drive copy.
  `Service` uses it to upload a new backup and to download one.
- `internal/infrastructure/keychain`: `secret.Store` over the OS keychain.
- `internal/infrastructure/googledrive`: the OAuth login and a small REST client
  (resumable upload in 8 MiB chunks, retries on 429 and 5xx). Backups carry
  their app version, schema version and date in `appProperties`, so listing
  downloads nothing. The folder carries a marker that finds it again after a
  reinstall.
- Disconnect and the factory reset first cancel a pending login and wait for it
  to end, so a late consent cannot bring the connection back. Leaving the screen
  cancels it too.
- The ID of the folder is asked for before it is created, so a retry after a lost
  answer does not make a second one. A file under the name of a backup counts as
  already uploaded only when its SHA-256 is the same.
- A login runs inside the operation gate, so a restore cancels it instead of
  racing with its config write.

## Known risks

- The keychain protects against a copied disk or home directory, not against a
  malicious program running in the user's session.
- Whoever has access to the Google account can read the zip.
- The refresh token expires after six months unused, and after 7 days while the
  Google project is in *Testing*. The user then reconnects.
- `drive.file` only reaches files made by the same Google project, so another
  computer must use a client of the same project.
- An app closed in the middle of an upload leaves only the local backup.

## Acceptance Criteria

- Connecting, changing the folder, turning the copy on and off and disconnecting
  work from the Backup section
- A new backup is stored locally and in Drive; if the upload fails the local one
  is there and the user is told
- A local backup can be sent to Drive later; sending it twice makes no duplicate
- A backup in Drive can be restored and moved to the trash
- A download that fails, is altered or is too large changes nothing and leaves
  no temporary file
- Without a keychain the connection fails and no secret is written anywhere
- No secret appears in `config.yaml`, the logs, a backup or a binding's result
- A restore keeps the current Drive settings
- An expired or revoked access asks the user to reconnect
- The local list works without a network
