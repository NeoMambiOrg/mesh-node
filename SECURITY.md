# Security Policy

The mesh node relays private communication for people who may be at risk. We
take security reports seriously and appreciate responsible disclosure.

## Supported versions

Only the latest release receives security fixes.

## Reporting a vulnerability

**Please do not open a public issue, pull request or discussion for a
security problem.**

Report it privately by either:

- using GitHub's **"Report a vulnerability"** button on the repository's
  *Security* tab (private vulnerability reporting), or
- emailing **admin@neomambi.com** with the subject `SECURITY: mesh-node`.

Please include a description of the problem and its impact, the affected
version, steps to reproduce or a proof of concept, and any suggested fix.

## What to expect

- We acknowledge reports within **5 business days**.
- We keep you informed while we investigate and fix the issue.
- We aim to release a fix within **90 days**, sooner for severe issues, and
  coordinate the disclosure date with you.
- With your permission, we credit you in the release notes.

## Scope notes

The node never decrypts payloads and keeps no message history, but it does see
packet metadata (types, sizes, timing and ephemeral peer ids). Reports about
crashes triggered by crafted packets, resource exhaustion, or ways to make the
node amplify traffic are especially welcome.
