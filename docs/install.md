# Install and update

From an empty folder to your first drive. The [website](https://mmornati.github.io/xpeng-bridge/start.html) shows the same steps with pictures.

## Install

You need Docker with Compose 2.24 or later. In an empty folder:

    curl -LO https://github.com/mmornati/xpeng-bridge/releases/latest/download/compose.yaml
    docker compose --profile grafana up -d
    docker compose logs xpeng-bridge

This starts the program, [VictoriaMetrics](https://docs.victoriametrics.com/), which is
the database that keeps the history, and [Grafana](grafana.md) with the dashboards. Leave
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
<p align="center"><img src="images/setup.png" alt="The setup page, with a switch for each part and a Test button" width="560"></p>
</details>

## Open the pages from another machine

The pages only answer on the machine itself. To open them from another one, put
`PAGE_ADDRESS=` and your server's LAN address in a file named `.env`, on a network
you trust, and never open them to the internet.

## Update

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

## Try it without a car

This writes the export of an invented car, the one of the screenshots:

    curl -LO https://raw.githubusercontent.com/mmornati/xpeng-bridge/main/docs/demo/make_export.py
    python3 make_export.py demo-export.zip

Add it like a real one. Its data has the same label as a real export, so use a separate
installation, or take it out before you add yours: see [History](data.md#the-database).

---

[All the documentation](README.md) · [Back to the project](../README.md)
