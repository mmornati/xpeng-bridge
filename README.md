<p align="center"><img src="docs/images/hero.svg" alt="xpeng-bridge: your XPENG's data, on your own machine" width="100%"></p>

<p align="center">
<a href="https://github.com/mmornati/xpeng-bridge/actions/workflows/ci.yaml"><img src="https://github.com/mmornati/xpeng-bridge/actions/workflows/ci.yaml/badge.svg?branch=main" alt="ci"></a>
<a href="https://github.com/mmornati/xpeng-bridge/releases/latest"><img src="https://img.shields.io/github/v/release/mmornati/xpeng-bridge?color=1fd6a0" alt="latest release"></a>
<a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-1fd6a0" alt="MIT license"></a>
<img src="https://img.shields.io/badge/car-read--only-4f8cff" alt="Read-only">
<a href="#29-languages"><img src="https://img.shields.io/badge/languages-29-4f8cff" alt="29 languages"></a>
<img src="https://img.shields.io/badge/image-amd64%20%7C%20arm64-5b7391" alt="amd64 and arm64">
</p>

<p align="center">
<a href="https://mmornati.github.io/xpeng-bridge/"><b>Website and one-minute tour</b></a> ·
<a href="#install">Install</a> ·
<a href="#choose-your-setup">Choose your setup</a> ·
<a href="#29-languages">29 languages</a> ·
<a href="docs/README.md"><b>Documentation</b></a> ·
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
- **In your language:** the pages and Home Assistant speak [29 languages](#29-languages).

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
| **The live car in Home Assistant** | 2 | yes | Live data, Home Assistant | the entities of the car; [no database needed](docs/home-assistant.md#home-assistant-alone) |
| **The live car, without Home Assistant** | 2 | yes | Live data, History | the main live values in Grafana and CSV, and all of them on a page |
| **Everything** | 2 | yes | all three | the history from both ways in, and the entities |

Start with the first one. The rest is added later on the same page, without losing
anything.

[What each way in gives you](docs/data.md#what-you-get), value by value.

## Install

You need Docker with Compose 2.24 or later. In an empty folder:

    curl -LO https://github.com/mmornati/xpeng-bridge/releases/latest/download/compose.yaml
    docker compose --profile grafana up -d
    docker compose logs xpeng-bridge

1. **Set it up.** Open http://localhost:8090: any user name works, and the password is
   the code that the logs give.
2. **Ask XPENG for your export**, and add the ZIP: http://localhost:8090/import says how.
3. **Look.** Your drives are on http://localhost:3000, user `admin`, password `admin`.
   Choose another password.

The pages only answer on the machine itself: never open them to the internet.
[Install and update](docs/install.md) has the details. No car at hand?
[Try it with an invented one](docs/install.md#try-it-without-a-car).

## 29 languages

<p align="center"><img src="docs/images/languages.svg" alt="The word charging in the 29 languages of the program" width="100%"></p>

The setup page starts in the language of your browser, if it is one of them. The one you
choose there is used by the pages, the names of the entities and their states in Home Assistant.

<details>
<summary>The languages and their codes, for the <code>LANGUAGE</code> setting</summary>

| `en` English | `ar` العربية | `bg` Български | `hr` Hrvatski | `cs` Čeština |
|---|---|---|---|---|
| `da` Dansk | `nl` Nederlands | `et` Eesti | `fi` Suomi | `fr` Français |
| `de` Deutsch | `el` Ελληνικά | `he` עברית | `hu` Magyar | `is` Íslenska |
| `id` Bahasa Indonesia | `it` Italiano | `lv` Latviešu | `lt` Lietuvių | `nb` Norsk bokmål |
| `pl` Polski | `pt` Português | `ro` Română | `sk` Slovenčina | `sl` Slovenščina |
| `es` Español | `sv` Svenska | `th` ไทย | `uk` Українська |  |

</details>

An AI wrote most of these texts, and only French is used every day by the author. Is a word
wrong in yours? [Tell us in this form](https://github.com/mmornati/xpeng-bridge/issues/new?template=translation.yml),
no code needed, or [change it yourself](docs/translations.md).

## Can it drain the battery?

**By default, nothing is ever sent to the car**: the program reads XPENG's servers. If you
choose `follow` for more live data, it asks the car while it drives or charges, and once after you lock it,
but it does not keep a parked car awake all day. The effect on the 12 V battery has not been
measured. [Asking the car](docs/asking-the-car.md) says exactly what is sent and when, with the limits.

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

## Documentation

| | |
|---|---|
| 🚀 [Install and update](docs/install.md) | first start, access from another machine, versions, invented car |
| 📊 [Your data](docs/data.md) | what you get, exports, automatic exports, CSV, the database, privacy |
| 📈 [Grafana](docs/grafana.md) | the three dashboards, with or without your own Grafana |
| 🏠 [Home Assistant](docs/home-assistant.md) | entities, an example dashboard, automations, use without a database |
| 📡 [Live data](docs/live-data.md) | second account, certificate, first login, end of the session |
| 🔋 [Asking the car](docs/asking-the-car.md) | what is sent to the car, and its 12 V battery |
| ⚙️ [Settings](docs/settings.md) | setup page, every variable, language, passwords in files |
| 🌍 [Translations](docs/translations.md) | correct a text, add a language |

The [website](https://mmornati.github.io/xpeng-bridge/) shows the same with a tour and
interactive pages.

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
- **A parked car is left alone.** See [Asking the car](docs/asking-the-car.md).

The container has a read-only file system, no Linux capability and no shell.

## Contributing

Reports from other models, bug reports, translations and code are welcome:
[CONTRIBUTING.md](CONTRIBUTING.md) says how, and what never to post. Report a security problem
privately, see [SECURITY.md](SECURITY.md).

## License

MIT, see `LICENSE`. The code ported from xpengtoolkit keeps its own notice in
`NOTICE`. The image holds these and the licenses of the Go libraries in `/licenses`.
