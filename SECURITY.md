# Security Policy

Arman VPN signs in with a Mozilla account and stores session tokens on the
user's device, so security reports need a private route.

## Reporting a vulnerability

Please report security issues privately through GitHub's private
vulnerability reporting for this repository (**Security → Report a
vulnerability**), not as a public issue or pull request.

If private reporting is unavailable, open a minimal public issue that says
only that you have a security report and how the maintainer can reach you —
without technical details, logs, or proof of concept.

Please include, in the private report:

- The affected version, platform, and component (core, app, TUN service,
  update mechanism, dashboard API).
- Steps to reproduce, ideally with synthetic credentials.
- The impact you believe it has (token exposure, traffic leak, privilege
  escalation, update tampering, …).

## What never to post publicly

- Mozilla account credentials, session or refresh tokens, cookies.
- Signing keys or any private key material.
- Unredacted logs: they can contain account emails, server hostnames tied to
  your session, and local paths. Redact before sharing, even privately.

## Supported versions

Only the latest release is supported. Please confirm an issue still exists
on the latest version before reporting, and update before re-testing a fix.
