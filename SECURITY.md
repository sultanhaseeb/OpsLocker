# Security

## Report a problem

Please [report it privately on GitHub](https://github.com/sultanhaseeb/OpsLocker/security/advisories/new),
not in a public issue. Say what an attacker could do and how to repeat it. Do not
send real passwords, keys or vault files.

This is a volunteer project, so there is no fixed response time and no bounty. You
will be credited in the release notes if you want to be.

## Supported versions

Only the latest release gets fixes.

## In scope

- Opening a vault, or learning what is in it, without the master password
  or the recovery key
- Changing a vault file without OpsLocker noticing
- Getting secrets out of the app while it is locked
- Reaching one profile's items or terminals from another profile
- Getting past Touch ID without a fingerprint that was set up on the Mac
- Showing, copying or connecting without the confirmation that Settings asks for
- Connecting to a server whose identity has changed without a warning
- Making the app's page run someone else's code, or send data out

## Out of scope

Malware that already runs as you can record what you type and read the app's
memory while it is unlocked. OpsLocker can't prevent that. The
[README](README.md#security) explains what is and is not protected.
