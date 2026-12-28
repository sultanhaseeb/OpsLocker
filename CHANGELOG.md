# Changelog

This project uses [semantic versioning](https://semver.org).

## 1.2.0

- An optional recovery key that opens a profile if you forget its master password. You
  can make one when you create a profile, or later in Settings
- Backup to your own S3 bucket, and restore from it, through the AWS CLI. OpsLocker
  never saves AWS keys. See [how to set it up](docs/s3-backup.md)
- An optional date when a variable expires. You choose how many days before the first
  reminder comes, and it repeats every day until then
- Click a task to see all its details, with the whole note
- The README explains how OpsLocker protects your secrets
- Fixed on a Mac: after an update, reminders could still come for a task that was done.
  Ones that 1.1.0 left when it closed can still come after this update, at most 12 for
  each task

After you use this version, don't open the vault with an older one again: it would drop
the expiry dates and the S3 settings. A vault with a recovery key does not open in an
older version at all.

## 1.1.0

- Variables: a new type of item with only a name and a value, such as an API key
- Tasks with a date and time. Choose when the first reminder comes and how often it
  repeats until the task is done. Reminders show in the app and, on macOS and Linux,
  as notifications. On a Mac they also come while the app is closed
- A fingerprint or the master password each time before a password is shown or copied,
  and before connecting to a server in Prod. This turns on with Touch ID; Settings has
  a choice for each environment

After you use this version, don't open the vault with 1.0.0 again: it would drop your
tasks and these settings.

## 1.0.0

The first release.

- One encrypted vault for servers, SSH keys and website logins
- SSH terminals inside the app, with one click
- A check of each server's identity, with a warning when it changes
- Several profiles, each with its own vault and master password
- Projects, your own environments, and tags, with filters for all three
- Unlock with Touch ID on a Mac, with no button to click
- Auto-lock when you are idle, when the laptop sleeps and, on a Mac, when the
  screen locks
- Clipboard clearing and encrypted backups
- Light and dark appearance
- Builds for macOS, Windows and Linux
