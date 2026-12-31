# Privacy Policy

_Last updated: 2026-12-31_

Athena is a desktop app that runs on your own computer. The project has no server that receives your content, and the app collects no analytics and shows no ads.

## What stays on your computer

Your profile, study sessions, notes, settings, local backups and logs are stored in `~/.athena`. Removing the app keeps that folder; delete it to erase the data.

## Google Drive (optional)

Athena uses Google Drive only if you connect it, with an OAuth client that you create yourself.

- **Access:** only the `drive.file` permission. Athena can see and change the files and folders it created through your client, not the rest of your Drive.
- **Use:** to create the backup folder and to upload, list, restore and move to the trash your backups. Nothing else is done with your Google data.
- **Transfer:** backups go directly from your computer to your Google Drive. They are not sent to the authors of Athena, sold, shared with third parties, or used for advertising or to train AI models.
- **Content:** a backup contains your study content, usage history and preferences. It does not include your profile or your OpenRouter key, and it is not encrypted, so whoever has access to your Google account can read it.
- **Credentials:** the client ID, the client secret and the Google access are kept in the keychain of your system.
- **Leaving:** **Disconnect** asks Google to revoke the access and removes the credentials from your computer. You can also remove the access in your [Google Account](https://myaccount.google.com/permissions). The backups stay in your Drive until you delete them.

## Other services the app contacts

- **OpenRouter:** to answer you, Athena sends it text such as your study conversation, excerpts of your notes, and the profile and preferences that adapt the answers. It uses your own key, and the [OpenRouter privacy policy](https://openrouter.ai/privacy) applies.
- **draw.io:** the diagram and mind map editor is loaded from `embed.diagrams.net`.
- **Web pages:** when you add a link as a source, Athena downloads that page directly from its site.

## Changes and contact

Changes to this policy are published in this file. For questions, open an [issue](https://github.com/santaniello/athena_school/issues); issues are public, so do not include personal data.
