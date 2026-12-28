# xpeng-bridge

A small, read-only bridge from the XPENG cloud to Home Assistant, over MQTT.
It is one Go program in one container, and it runs outside Home Assistant.

It publishes battery, range, odometer, charge state and power, position, doors,
windows, lock, tyres, cabin temperature, climate, heated seats and sentinel mode,
the software version with any update waiting, the messages of the XPENG app, and a
picture of the car. Home Assistant finds them by MQTT discovery. It can also keep a dated history in
VictoriaMetrics.

It can also do less: [add the exports XPENG gives to every owner](#exports-alone)
to a database, without a second account, the app's certificate or Home Assistant.

> **Unofficial.** This project is not affiliated with, endorsed by or supported
> by XPENG. It relies on a private API that can change or close at any time, and
> XPENG could restrict an account that uses it. Check the terms that apply to
> you, and use it at your own risk.

Tested with one car, a European G6, on a real drive and real charges. Other
models may send other values.

## Thanks to xpengtoolkit

This project exists because of
[xpengtoolkit](https://github.com/xpengtoolkit/xpengtoolkit). Its authors worked
out the protocol, the signatures, the login and the meaning of most values. The
protocol code here is a port of theirs, under the MIT License (see `NOTICE`).

xpengtoolkit is a complete Home Assistant integration. It can also control the
car, renew its session without you, and more. If you want those features, use it.

## Why a separate program

We wanted less, with fewer rights:

- **Home Assistant holds no XPENG secret.** An integration runs inside Home
  Assistant and can reach everything it can. Here the account, the tokens and the
  certificate stay in a separate container, and Home Assistant only receives
  values over MQTT.
- **No command exists in the code.** xpengtoolkit has a read-only setting; here
  there is nothing to switch on. This does not limit the account itself: someone
  who steals its password has the rights XPENG gives it.
- **No captcha solver.** You solve the slider yourself, in your browser, when
  XPENG asks for it. The program never answers one.
- **A parked car is left alone.** See [Asking the car](#asking-the-car).

The container has a read-only file system, no Linux capability and no shell.

## What it can do

| | What it needs | What you get |
|---|---|---|
| Exports from XPENG | VictoriaMetrics, and an export you ask XPENG for | speed, battery, charging, tyres and driving, second by second, for up to 30 days per export, without the position |
| Live data | a second XPENG account and the app's certificate | the state of the car, its position and its messages |
| Home Assistant | an MQTT broker | the entities of what is on |

The program turns on what is configured, on [its setup page](#setup-page) or with
[variables](#settings). The history of an export is read in the
database, for example with Grafana: Home Assistant dates an MQTT value when it
arrives, so it cannot receive the past.

## Setup page

When nothing is configured, the program starts with a page that asks for what it
needs. Its logs give a code, which is the password of that page:

    cp .env.example .env
    mkdir -p certs secrets
    touch secrets/xpeng_password secrets/login_password
    docker compose up -d --build
    docker compose logs xpeng-bridge

Open http://localhost:8090. Any user name works. Choose a password, turn on what you
want, try it with the "Test" buttons, then save: the program starts again by itself,
in the same container. The page stays at http://localhost:8090/setup.

- The settings, the passwords and the certificate are kept in the `data` volume, in
  `settings.json` and `certs/`. They are not encrypted: only the program can read
  them, and whoever can read that volume. A saved password is never shown again.
- A variable wins over the page, which then shows it as locked.
- If the settings are not complete, only this page runs, and it says why.
- The page is plain HTTP: what you type there, certificate included, crosses the
  network as it is. Use it on the machine itself or on a network you trust.
- Lost the password? Run `docker compose exec xpeng-bridge /xpeng-bridge reset-password`,
  then `docker compose restart xpeng-bridge`: the logs give a new code.

The next two parts do the same by hand.

## Exports alone

This is for owners in Europe, where the Data Act gives them this right. It was only
tried with the export of a European G6. If another model names its columns
differently, the page lists those it did not find.

1. Run [VictoriaMetrics](https://docs.victoriametrics.com/), and keep it on a
   network you trust.
2. Create the configuration, without any account:

       cp .env.example .env          # then set VM_URL
       mkdir -p certs secrets
       touch secrets/xpeng_password
       openssl rand -hex 12 > secrets/login_password
       chmod 700 secrets
       docker compose up -d --build

   On a Linux host the container runs as user 65532, which must be able to read
   `secrets/`.

3. Open http://localhost:8090. Any user name works; the password is in
   `secrets/login_password`. The page says how to ask for the export and where to
   drop it. See [Filling the holes](#filling-the-holes-with-xpengs-export).

The rest of this page is about the live data.

## What you need

- Docker, and an MQTT broker that Home Assistant uses.
- **A second XPENG account**, with the car shared to it from your main account.
  XPENG allows one session per account, so using your own would sign your phone
  out. Do not leave the second account signed in to the XPENG app.
- **The app's client certificate**, which this project does not provide.

### The certificate

XPENG's servers use mutual TLS. Without the client certificate of the official
app, they refuse a request before they look at any account
(`400 No required SSL certificate was sent`). The certificate identifies the app,
not you, and it is the same for every user.

It belongs to XPENG, so it is not in this repository. **Never publish it, and
never put it in an issue.** xpengtoolkit explains
[how to extract it from your own copy of the app](https://github.com/xpengtoolkit/xpengtoolkit/blob/HEAD/custom_components/xpeng/certs/README.md).
You need three files: `ca-chain.crt`, `client-cert-0.pem` and `client-key.pem`.

## First login

1. Put the three files in `certs/`.
2. Create the configuration. Type the password of the second account when asked.

       cp .env.example .env          # then set XPENG_EMAIL and MQTT_URL
       mkdir -p secrets
       read -rs P && printf %s "$P" > secrets/xpeng_password; unset P
       openssl rand -hex 12 > secrets/login_password
       chmod 700 secrets

   On a Linux host the container runs as user 65532, which must be able to read
   `certs/` and `secrets/`.

3. Check the certificate. This uses no account.

       docker compose run --rm --build xpeng-bridge probe

4. Start it, then open http://localhost:8090. Any user name works; the password
   is in `secrets/login_password`.

       docker compose up -d
       docker compose logs -f

The page is plain HTTP and only listens on this machine. If you change the port
in `compose.yaml` to reach it from elsewhere, keep it on a network you trust, and
never open it to the internet.

**Never delete the `data` volume.** It holds the device id, and a new one looks
like a new phone to XPENG. **Never run two copies** with the same account: each
one ends the other's session.

### When the session ends

The program renews its session by itself. If XPENG ends it, the program logs in
again once with the same device id. If XPENG then wants a captcha, it stops:
`Login required` turns on in Home Assistant, and you log in on the page. It
does not try after a session shorter than an hour.

## Asking the car

The cloud alone gives the battery, range, odometer, lock and boot. Position,
speed, charge power, doors, windows and tyres come from the car, which sends them
for about 35 seconds after each request. A request can wake a sleeping car, and
that uses its 12 V battery. `CAR_MQTT` decides what is sent:

| Value | What the program sends |
|---|---|
| `off` (default) | nothing, and it does not listen to the car |
| `listen` | nothing, but it receives what the car sends |
| `query` | passive queries, which the cloud nearly always answers alone |
| `follow` | a full request every 30 s while driving and every 5 min while charging, then one when the car is locked after a drive |

`follow` first needs proof that the car is awake: something the car has just
sent, or a cloud reading that shows it moved or charged. It sends at most 1200
full requests a day, and Home Assistant shows the count. Because it needs that
proof, the first minutes of a drive can be missing.

XPENG's stream can stay open and deliver nothing. When two full requests in a
row get no answer, the program opens a new stream, at most every 10 minutes, and
sends one request to see whether it helped. It never does so for a parked car.

To send one request by hand:

    docker compose exec xpeng-bridge /xpeng-bridge ask        # passive
    docker compose exec xpeng-bridge /xpeng-bridge ask-full   # can wake the car

## Settings

| Variable | Default | |
|---|---|---|
| `XPENG_EMAIL`, `XPENG_PASSWORD` | | second account; without both, exports alone |
| `LOGIN_PASSWORD` | | protects the login page, 12 characters or more |
| `XPENG_VIN` | the only car | needed when the account sees several cars |
| `MQTT_URL`, `MQTT_USER`, `MQTT_PASSWORD` | | home broker; without it, log only |
| `MQTT_DEVICE_ID` | `car` | used in the topics and the unique ids |
| `CAR_MQTT` | `off` | see [Asking the car](#asking-the-car) |
| `POLL_CLOUD` | `5m` | time between two cloud readings |
| `POLL_PARKED`, `POLL_ACTIVE` | `1h`, `1m` | passive queries, with `query` |
| `VM_URL` | | VictoriaMetrics, for the history and the exports |
| `EXPORT_LOCALE` | `fr-FR` | version of XPENG's website used by the automatic exports |
| `LANGUAGE` | `en` | see [Languages](#languages) |
| `CERT_DIR` | `/certs`, else `certs` in the `data` volume | the app's certificate |
| `TZ` | `Europe/Paris` | must be the car's time zone |

Every password also exists as `NAME_FILE`. An empty file counts as no password.

## Languages

`LANGUAGE` sets the language of the entity names, of text states such as
`charging`, and of the pages: `en`, `fr`, `de`, `nl`, `sv`, `da`, `nb` or
`sk`. The pages are only translated into French. The entity ids are in English in
every language, for example `sensor.xpeng_charge_state`. Home Assistant sees a
text state as it is written, so an automation that waits for `charging` must be
changed with the language.

Each language is one file in `internal/i18n`, built into the program. To add one,
copy `en.json` to `<code>.json` and translate the values. A missing text is shown
in English. Many German, Dutch, Swedish, Danish, Norwegian and Slovak names come
from xpengtoolkit. The rest was not checked by native speakers: corrections are
welcome.

## History

With `VM_URL` set, the main values are also written to VictoriaMetrics with the
time they were received, as `xpeng_log_value{param="SOC"}` and so on. **This
includes the car's position**: anyone who can read that database can see where
the car has been.

### Filling the holes with XPENG's export

XPENG gives the owner, under the EU Data Act, what the car recorded in the last 30
days. Ask for it at https://www.xpeng.com/data-act/my-data, then drop the ZIP on
http://localhost:8090/import. That page lists the steps.

The same page can also turn on automatic exports. They are off until you paste the
cookie `wasxid-xp_website_oversea` of a session you opened yourself on XPENG's
website, because its login has a captcha, which this program never answers. The
program then checks that session once a day and, every week, asks for the last 14
days, or 30 after a long pause, waits for the file and adds it. When XPENG ends
the session, it stops and `binary_sensor.xpeng_export_login_required` turns on:
sign in again and paste the new value. `sensor.xpeng_last_export` is the time of
the last import. The session is kept in the `data` volume, in `export.json`, and only
sent to www.xpeng.com. "Turn off" deletes it.

The export has one row per second while the car is awake, and no position. It is
written with the label `source="xpeng_export"`:

- speed, odometer, state of charge, battery voltage, current and temperatures as
  `wican_log_value`, the series of a [WiCAN](https://github.com/meatpiHQ/wican-fw)
  dongle, because they are the same quantities at the same pace. A period in which
  that series already has something is left out.
- charge power, tyres, accelerations, steering wheel, pedals and motor torque as
  `xpeng_log_value`. A minute that has them already is skipped.

XPENG rounds the state of charge to one percent. Between two changes it is worked
out from the battery current. The files are read in memory and not kept:
an import of 30 days takes about 120 MB, so if you limit the container's memory,
leave it 256 MB or more. The rest of the time the program uses about 10 MB. To take
everything back out, call VictoriaMetrics with
`/api/v1/admin/tsdb/delete_series?match[]={source="xpeng_export"}`.

## Privacy

http://localhost:8090/data lists every field read, with its meaning when
known. Before you share anything in an issue, use this command, which hides the
position, the VIN and the account:

    docker compose exec xpeng-bridge /xpeng-bridge fields

The `data` volume holds the session and the last position. Treat it as a secret.

## Development

    go test ./...

The tests use invented values and local servers. They never contact XPENG.

## License

MIT, see `LICENSE`. The code ported from xpengtoolkit keeps its own notice in
`NOTICE`.
