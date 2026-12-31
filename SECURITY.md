# Security

## Report a problem

**Do not open a public issue.** Use
[Report a vulnerability](https://github.com/mmornati/xpeng-bridge/security/advisories/new):
only the maintainer sees it. Say which version you run
(`docker compose exec xpeng-bridge /xpeng-bridge version`), what an attacker could do,
and how to see it. Leave out your passwords, tokens, VIN, position and the app's certificate.

This is a project of one person in their free time: there is no promised delay and no reward.
You are told when a fix is released, and named in it if you wish.

## Versions

Only the [last release](https://github.com/mmornati/xpeng-bridge/releases/latest) gets fixes.

## What to know before you report

These are known and described in the [documentation](docs/README.md):

- The pages are plain HTTP, made for the machine itself or a network you trust. Never open them to
  the internet.
- VictoriaMetrics has no password, and with live data it holds the car's position.
- The settings, the session and the certificate in the `data` volume are not encrypted.
- `appSecret` and `passwordKey` in `internal/xpeng/client.go` are not leaks: they are the same in
  every copy of XPENG's app, and `passwordKey` is a public key.

A way around the login page, a secret in the logs or in the `fields` command, or a way to make the
program send a command to the car is what we want to hear about.

A problem in XPENG's own servers, app or car must be reported to XPENG.
