<p align="center"><img src="docs/images/hero.svg" alt="xpeng-bridge: your XPENG's data, on your own machine" width="100%"></p>

<p align="center">
<a href="https://github.com/mmornati/xpeng-bridge/actions/workflows/ci.yaml"><img src="https://github.com/mmornati/xpeng-bridge/actions/workflows/ci.yaml/badge.svg?branch=main" alt="ci"></a>
<a href="https://github.com/mmornati/xpeng-bridge/releases/latest"><img src="https://img.shields.io/github/v/release/mmornati/xpeng-bridge?color=1fd6a0" alt="latest release"></a>
<a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-1fd6a0" alt="MIT license"></a>
<img src="https://img.shields.io/badge/car-read--only-4f8cff" alt="Read-only">
<img src="https://img.shields.io/badge/image-amd64%20%7C%20arm64-5b7391" alt="amd64 and arm64">
</p>

<p align="center">
<a href="https://mmornati.github.io/xpeng-bridge/"><b>Website and one-minute tour</b></a> ·
<a href="#install">Install</a> ·
<a href="#try-it-without-a-car">Try it without a car</a> ·
<a href="#choose-your-setup">Choose your setup</a> ·
<a href="#what-data-you-get">What data you get</a> ·
<a href="#live-data">Live data</a> ·
<a href="#thanks-to-xpengtoolkit">Thanks</a>
</p>

Your XPENG records its speed, battery, tyres and pedals every second. This small
program brings that data home: into your own database, your own dashboards and, if
you want, Home Assistant. It is one Go program in one container, and it only reads:
it cannot command the car.

- **For every owner in Europe:** the driving data that XPENG gives you on request, up
  to 30 days at a time. No other account, no certificate.
- **If you want more:** the live state of the car (battery, charge, position, doors,
  tyres, climate, messages...), in the same database and in Home Assistant.

<p align="center"><img src="docs/images/grafana-one-drive.png" alt="Grafana: speed, battery power, battery level and temperature of one drive that ends with a fast charge" width="100%"></p>
<p align="center"><sub>A motorway drive, then a fast charge, in the Grafana dashboards that come with the program. Every screenshot here shows an <a href="docs/demo/make_export.py">invented car</a>.</sub></p>

> **Unofficial.** This project is not affiliated with, endorsed by or supported
> by XPENG. The live data relies on a private API that can change or close at any time, and
> XPENG could restrict an account that uses it. Check the terms that apply to
> you, and use it at your own risk.

## What you see

| Drives | Charging |
|:---:|:---:|
| <img src="docs/images/grafana-drives.png" alt="Dashboard of the drives: distance, consumption, time, top speed, distance per day"> | <img src="docs/images/grafana-charging.png" alt="Dashboard of the charges: energy, time, power, battery level and temperature"> |
| **Car** | **Your export, added in the browser** |
| <img src="docs/images/grafana-car.png" alt="Dashboard of the car: tyre pressures, battery voltage, odometer, accelerations"> | <img src="docs/images/import.png" alt="The import page after a month was added"> |

In the car dashboard, the rear right tyre loses a little every day: a slow leak is easy
to see on a month.

## How it works

<p align="center"><img src="docs/images/flows.svg" alt="The export and the live data meet in xpeng-bridge, which feeds VictoriaMetrics, Grafana, CSV files and Home Assistant" width="100%"></p>

There are two ways in, and each works without the other. The **export** is the past,
second by second, from your main account. The **live data** is the present, from a
second account that you share the car with.

## Choose your setup

| I want | XPENG accounts | App's certificate | Turn on | You get |
|---|:---:|:---:|---|---|
| **The history only** | 1, yours | no | History | Grafana and CSV, second by second |
| **The history, and a reminder in Home Assistant** | 1, yours | no | History, Home Assistant | the same, plus the date of the last automatic export and a sensor that says when it needs a new login |
| **The live car in Home Assistant** | 2 | yes | Live data, Home Assistant | the entities of the car; [no database needed](#home-assistant-alone) |
| **The live car, without Home Assistant** | 2 | yes | Live data, History | the main live values in Grafana and CSV, and all of them on a page |
| **Everything** | 2 | yes | all three | the history from both ways in, and the entities |

Start with the first one. The rest is added later on the same page, without losing
anything.

## What data you get

| | Export | Live data |
|---|:---:|:---:|
| How often | every second, while the car is awake | cloud every 5 min; from the car itself, [only if you allow it](#asking-the-car) |
| The past | up to 30 days per export | from the day you turn it on |
| Speed, odometer, battery level | ✅ | ✅ |
| Tyre pressures, charge power | ✅ | ✅ |
| Battery voltage, current and temperatures | ✅ | voltage and current while charging |
| Accelerations, steering wheel, pedals, motor torque | ✅ | |
| **Position** | | ✅ |
| Range, charge limit, time left, cable | | ✅ |
| Doors, windows, bonnet, boot, lock | | ✅ |
| Climate, cabin temperature, heated seats and wheel | | ✅ |
| Sentinel mode, messages of the app, picture of the car | | ✅ |
| Software version and update waiting | | ✅ |

The live data reaches Home Assistant as entities. The database keeps its main values:
battery, range, odometer, speed, position, charge, cabin temperature and tyres.

## Install

You need Docker with Compose 2.24 or later. In an empty folder:

    curl -LO https://github.com/mmornati/xpeng-bridge/releases/latest/download/compose.yaml
    docker compose --profile grafana up -d
    docker compose logs xpeng-bridge

This starts the program, [VictoriaMetrics](https://docs.victoriametrics.com/), which is
the database that keeps the history, and [Grafana](#grafana) with the dashboards. Leave
`--profile grafana` out if you do not want it.

1. **Set it up.** The logs give a code. Open http://localhost:8090: any user name works,
   and the code is the password. Choose a password, keep "History" on, and
   save. The program starts again by itself.
2. **Ask XPENG for your export.** http://localhost:8090/import says how.
3. **Add it.** Choose the ZIP on that page and press "Add to the history".
4. **Look.** Open http://localhost:3000 with the user `admin` and the password `admin`,
   and choose another password.

<details>
<summary>What the setup page looks like</summary>
<p align="center"><img src="docs/images/setup.png" alt="The setup page, with a switch for each part and a Test button" width="560"></p>
</details>

The pages only answer on the machine itself. To open them from another one, put
`PAGE_ADDRESS=` and your server's LAN address in a file named `.env`, on a network
you trust, and never open them to the internet.

### Update

    docker compose --profile grafana pull
    docker compose --profile grafana up -d

The [releases](https://github.com/mmornati/xpeng-bridge/releases) say what changed. The
image `ghcr.io/mmornati/xpeng-bridge` has these tags:

| Tag | What it is |
|---|---|
| `latest` | the last release, used by `compose.yaml` |
| `X.Y.Z`, `X.Y` | one release, or the last one of its series |
| `edge` | the `main` branch, not released yet |

`docker compose exec xpeng-bridge /xpeng-bridge version` says which one runs.

### Try it without a car

This writes the export of an invented car, the one of the screenshots:

    curl -LO https://raw.githubusercontent.com/mmornati/xpeng-bridge/main/docs/demo/make_export.py
    python3 make_export.py demo-export.zip

Add it like a real one. Its data has the same label as a real export, so use a separate
installation, or take it out before you add yours: see [History](#history).

## Does it work with my car?

| | State |
|---|---|
| European G6, exports and live data | checked on one car, with real drives, charges and exports |
| Other models | nothing in the code is made for the G6 alone, but none has been tried |
| Setup page, exports | tried in a browser with invented exports |
| First XPENG login right after the setup page | not tried yet with a real account; the login itself is |
| Sentinel mode "on", new login by itself | not seen for real yet |

**You drive another model?** Choose your export on the import page and press "Check the
compatibility". It adds nothing and works without a database. It writes a report to paste
in an [issue](https://github.com/mmornati/xpeng-bridge/issues/new?template=compatibility.yml), without VIN, date,
position, mileage or speed. The issue is public: read the report before you post it.

## Using your data

Everything is in VictoriaMetrics, on your machine:

- **CSV**: http://localhost:8090/import downloads any period.
- **Grafana**: the dashboards are ready, see below.
- **Its own page**: http://localhost:8428/vmui draws a query such as
  `wican_log_value{param="SOC"}`.
- **Home Assistant** gets the live data. It cannot receive the past, because it dates an
  MQTT value when it arrives: that is why the history has its own database. See
  [History](#history) for the names.

### Grafana

Three dashboards come with the program: drives (distance, speed, consumption,
battery), charging, and car (tyres, voltage, odometer, accelerations). None shows the
position. Consumption, battery voltage and battery temperatures come from the exports
or a WiCAN dongle: live data alone does not have them.

**Without a Grafana:** this starts one, with the database and the dashboards in place:

    docker compose --profile grafana up -d

Open http://localhost:3000 with the user `admin` and the password `admin`, and
choose another password. Only then, to open it from another machine, put
`GRAFANA_ADDRESS=` and your server's LAN address in `.env`. Run the same command after
an update: it also updates the dashboards. To change one, save a copy.

**With your own Grafana**, for example the Home Assistant add-on: add a Prometheus
data source with the address of VictoriaMetrics, import the three `.json` files of
[`grafana/dashboards`](grafana/dashboards), and choose that source at the top of each.
If that Grafana is not on the same machine, put `DATABASE_ADDRESS=` and your server's
LAN address in `.env`, then use `http://<that address>:8428`. The database has no
password, and with live data it holds the car's position: do this only on a network you
trust.

### A dashboard for Home Assistant

[`docs/home-assistant/dashboard.yaml`](docs/home-assistant/dashboard.yaml) is an example for the
live data, made with Home Assistant's own cards: battery, charge, tyres, doors. Its first lines
say how to add it.

<img src="docs/images/home-assistant.png" alt="Home Assistant: the car, battery, charge power, tyres, doors and windows" width="100%">

### Home Assistant alone

If Home Assistant's own history is enough, you do not need VictoriaMetrics, and you do
without the exports, the CSV and the dashboards. Turn "History" off on the
setup page, then:

    docker compose stop victoriametrics
    docker compose up -d xpeng-bridge

## Setup page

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

## Live data

It needs:

- For Home Assistant, the MQTT broker that it uses.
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

### First login

1. On the [setup page](#setup-page), turn on "Live data", choose the three files and
   press "Test". This uses no account.
2. Type the email and the password of the second account, and save.
3. On http://localhost:8090, log in. XPENG usually asks for a captcha, which you
   solve there.

**Never delete the `data` volume.** It holds the device id, and a new one looks
like a new phone to XPENG. **Never run two copies** with the same account: each
one ends the other's session.

### When the session ends

The program renews its session by itself. If XPENG ends it, the program logs in
again once with the same device id. If XPENG then wants a captcha, it stops:
`Login required` turns on in Home Assistant, and you log in on the page. It
does not try after a session shorter than an hour.

## Asking the car

**By default, nothing is ever sent to the car.** The program reads XPENG's servers,
which keep the last state they know, however often it reads them. With `follow`, it
also talks to the car, but it does not poll a parked one (see
[below](#can-it-drain-the-battery)).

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

`CAR_HEARTBEAT=on`, on trial and off by default, adds a passive query every 30 s
while the car charges, to receive its values between two full requests. It needs
`follow` and the same proof.

XPENG's stream can stay open and deliver nothing. When two full requests in a
row get no answer, the program opens a new stream, at most every 10 minutes, and
sends one request to see whether it helped. It never does so for a parked car.

### Can it drain the battery?

What the program sends, situation by situation:

| The car is | `off` (default), `listen` | `follow` |
|---|---|---|
| Driving | nothing | a full request every 30 s: the car is already awake |
| Charging | nothing | a full request every 5 min, and the heartbeat if it is on: the car is already awake |
| Just locked after a drive | nothing | one full request, at most 3 minutes after the lock |
| Parked, not charging | nothing | nothing, with the two limits below |

- **The end of a drive or charge can go unseen.** Requests then stop by themselves: at
  most 10 minutes after the last sign of a drive, 15 after the last sign of a charge, or
  30 when only the cloud showed the charge. They become rarer when the car does not answer.
- **A wrong sign is possible**: a battery level that goes up on a parked car looks like a
  charge. The car's first answer that it is not charging stops the requests.

So the program does not keep a parked car awake all day. The effect on the 12 V battery
has not been measured, though, and a parked car also uses it by itself, with sentinel mode
for example. If you want no risk from this program at all, keep `off` or `listen`. `query`
does send passive queries to a parked car, every hour by default.

To send one request by hand:

    docker compose exec xpeng-bridge /xpeng-bridge ask        # passive
    docker compose exec xpeng-bridge /xpeng-bridge ask-full   # can wake the car

## Settings

The setup page is enough for most uses. Everything can also be set with variables, in
a file named `.env` beside `compose.yaml` (see `.env.example`). They win over the page.

| Variable | Default | |
|---|---|---|
| `XPENG_EMAIL`, `XPENG_PASSWORD` | | second account; without both, exports alone |
| `LOGIN_PASSWORD` | | protects the login page, 12 characters or more |
| `XPENG_VIN` | the only car | needed when the account sees several cars |
| `MQTT_URL`, `MQTT_USER`, `MQTT_PASSWORD` | | home broker; without it, log only |
| `MQTT_DEVICE_ID` | `car` | used in the topics and the unique ids |
| `CAR_MQTT` | `off` | see [Asking the car](#asking-the-car) |
| `CAR_HEARTBEAT` | `off` | on trial, with `follow`: see [Asking the car](#asking-the-car) |
| `POLL_CLOUD` | `5m` | time between two cloud readings; they send nothing to the car |
| `POLL_PARKED`, `POLL_ACTIVE` | `1h`, `1m` | passive queries, with `query` |
| `VM_URL` | | VictoriaMetrics, for the history and the exports: `http://victoriametrics:8428` with this `compose.yaml` |
| `EXPORT_LOCALE` | `fr-FR` | version of XPENG's website used by the automatic exports |
| `LANGUAGE` | `en` | see [Languages](#languages) |
| `CERT_DIR` | `/certs`, else `certs` in the `data` volume | the app's certificate |
| `TZ` | `Europe/Paris` | must be the car's time zone |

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

## Languages

`LANGUAGE` sets the language of the entity names, of text states such as `charging`,
and of the pages: `ar`, `bg`, `cs`, `da`, `de`, `el`, `en`, `es`, `et`, `fi`, `fr`, `he`, `hr`, `hu`,
`id`, `is`, `it`, `lt`, `lv`, `nb`, `nl`, `pl`, `pt`, `ro`, `sk`, `sl`, `sv`, `th` or `uk`.
The entity ids are in English in every language, for example `sensor.xpeng_charge_state`.

Home Assistant sees a text state as it is written, so it changes with the language. An
automation that must work in any language can wait for the attribute `code` of the same
entity instead, which is always `charging`, `scheduled`, `level_2`...

Each language is one file in `internal/i18n`, built into the program. A missing text is
shown in English. Many German, Dutch, Swedish, Danish, Norwegian and Slovak names come
from xpengtoolkit. An AI wrote most of the rest and no native speaker checked it. To
correct a text, [fill in this form](https://github.com/mmornati/xpeng-bridge/issues/new?template=translation.yml),
or see [docs/translations.md](docs/translations.md) to change the file or add a language.

## History

With `VM_URL` set, the main values are also written to VictoriaMetrics with the
time they were received, as `xpeng_log_value{param="SOC"}` and so on. **This
includes the car's position**: anyone who can read that database can see where
the car has been.

### Filling the holes with XPENG's export

XPENG gives the owner, under the EU Data Act, what the car recorded in the last 30
days. Ask for it at https://www.xpeng.com/data-act/my-data, choose the ZIP on
http://localhost:8090/import and press "Add to the history". That page lists the steps.

The same page can also turn on automatic exports. They are off until you paste the
`Cookie` line of a session you opened yourself on XPENG's website, because its
login has a captcha, which this program never answers. The program then checks
that session once a day and, every week, asks for the last 14 days, or 30 after a
long pause, waits for the file and adds it. When XPENG ends the session, it stops
and `binary_sensor.xpeng_export_login_required` turns on: sign in again and paste
the new line. `sensor.xpeng_last_export` is the time of the last import. The
session is kept in the `data` volume, in `export.json`, and only sent to
www.xpeng.com. "Turn off" deletes it.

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

The `history` volume holds the database. `compose.yaml` keeps it for 100 years:
VictoriaMetrics alone would drop what is older than a month.

## Privacy

http://localhost:8090/data lists every field read, with its meaning when
known. Before you share anything in an issue, use this command, which hides the
position, the VIN and the account:

    docker compose exec xpeng-bridge /xpeng-bridge fields

The `data` volume holds the session and the last position. Treat it as a secret.

## Thanks to xpengtoolkit

**This project exists because of
[xpengtoolkit](https://github.com/xpengtoolkit/xpengtoolkit).** Its authors worked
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

## Contributing

Reports from other models, bug reports, translations and code are welcome:
[CONTRIBUTING.md](CONTRIBUTING.md) says how, and what never to post. Report a security problem
privately, see [SECURITY.md](SECURITY.md).

## Development

    go test ./...
    docker compose -f compose.yaml -f compose.build.yaml up -d --build

The tests use invented values and local servers. They never contact XPENG.

To publish a release, open Actions > release > Run workflow and type the new version,
such as `1.2.3`. It tests `main`, publishes the image for amd64 and arm64, then creates the
tag and the release, with the merged pull requests as notes.

## License

MIT, see `LICENSE`. The code ported from xpengtoolkit keeps its own notice in
`NOTICE`. The image holds these and the licenses of the Go libraries in `/licenses`.
