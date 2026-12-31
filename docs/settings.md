# Settings

The setup page is enough for most uses. Everything can also be set with variables, in
a file named `.env` beside `compose.yaml` (see `.env.example`). They win over the page.

## The setup page

The page of the first start stays at http://localhost:8090/setup. It turns each part
on or off, tries it with a "Test" button, and saves. The program then starts again
by itself, in the same container.

- The settings, the passwords and the certificate are kept in the `data` volume, in
  `settings.json` and `certs/`. They are not encrypted: only the program can read
  them, and whoever can read that volume. A saved password is never shown again.
- A variable wins over the page, which then shows it as locked.
- If the settings are not complete, only this page runs, and it says why.
- The page is plain HTTP: what you type there, certificate included, crosses the
  network as it is. Use it on the machine itself or on a network you trust.
- Lost the password? Run `docker compose exec xpeng-bridge /xpeng-bridge reset-password`,
  then `docker compose restart xpeng-bridge`: the logs give a new code.

## The variables

| Variable | Default | |
|---|---|---|
| `XPENG_EMAIL`, `XPENG_PASSWORD` | | second account; without both, exports alone |
| `LOGIN_PASSWORD` | | protects the login page, 12 characters or more |
| `XPENG_VIN` | the only car | needed when the account sees several cars |
| `MQTT_URL`, `MQTT_USER`, `MQTT_PASSWORD` | | home broker; without it, log only |
| `MQTT_DEVICE_ID` | `car` | used in the topics and the unique ids |
| `CAR_MQTT` | `off` | see [Asking the car](asking-the-car.md) |
| `CAR_HEARTBEAT` | `off` | on trial, with `follow`: see [Asking the car](asking-the-car.md) |
| `POLL_CLOUD` | `5m` | time between two cloud readings; they send nothing to the car |
| `POLL_PARKED`, `POLL_ACTIVE` | `1h`, `1m` | passive queries, with `query` |
| `VM_URL` | | VictoriaMetrics, for the history and the exports: `http://victoriametrics:8428` with this `compose.yaml` |
| `EXPORT_LOCALE` | `fr-FR` | version of XPENG's website used by the automatic exports |
| `LANGUAGE` | `en` | see [Language](#language) |
| `CERT_DIR` | `/certs`, else `certs` in the `data` volume | the app's certificate |
| `TZ` | `Europe/Paris` | must be the car's time zone |

## Passwords and certificate in files

Every password also exists as `NAME_FILE`. An empty file counts as no password.
To mount the certificate and secret files instead of using the page, add a
`compose.override.yaml`:

    services:
      xpeng-bridge:
        environment:
          XPENG_PASSWORD_FILE: /run/secrets/xpeng_password
        secrets: [xpeng_password]
        volumes: ["./certs:/certs:ro"]
    secrets:
      xpeng_password:
        file: ./secrets/xpeng_password

On a Linux host the container runs as user 65532, which must be able to read them.
`docker compose run --rm xpeng-bridge probe` checks the certificate.

## Language

`LANGUAGE` sets the language of the entity names, of text states such as `charging`,
and of the pages. [The 29 languages and their codes](translations.md#the-languages) are in one table.
Until you choose one, the setup page follows your browser.

Choose it before you build automations: Home Assistant sees a text state as it is written.
[Automations in any language](home-assistant.md#automations-in-any-language) says how to avoid that.

Each language is one file in `internal/i18n`, built into the program. A missing text is shown in English.

---

[All the documentation](README.md) · [Back to the project](../README.md)
