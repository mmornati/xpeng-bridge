# Contributing

Thank you for helping. The most useful thing today needs no code: only a European G6 has
been tried, so **[tell us how it works with your car](https://github.com/mmornati/xpeng-bridge/issues/new?template=compatibility.yml)**.

Other good ways to help: a [bug report](https://github.com/mmornati/xpeng-bridge/issues/new?template=bug_report.yml),
a corrected [translation](docs/translations.md), a clearer sentence in the documentation, or code.

## Never in an issue or a pull request

Everything here is public, and an edit leaves the old text readable. Leave out:

- the VIN, the position of the car, your email, passwords, tokens and cookies;
- the app's client certificate and its key, even a part of them;
- a real export from XPENG, or data that comes from one.

`docker compose exec xpeng-bridge /xpeng-bridge fields` lists the fields without the
position, the VIN and the account. Still read it, the logs and your screenshots
before you post them. For a security problem, see [SECURITY.md](SECURITY.md).

## What this project does not do

Please open an issue before a large change. These will not be accepted, because the
program is [made to do less](README.md#why-a-separate-program):

- a command that controls the car, or a switch that would allow one;
- anything that answers a captcha for the user;
- XPENG's certificate, or a link to a copy of it;
- something that wakes or polls a parked car by default.

[xpengtoolkit](https://github.com/xpengtoolkit/xpengtoolkit) is a complete integration that
can also control the car.

## Code

You need the Go version of `go.mod`. No car, account or certificate is needed: the tests use
invented values and local servers.

    gofmt -l .        # prints nothing when all is well
    go vet ./...
    go test -race ./...

To run your version with the database and the dashboards, then
[add an invented car](docs/install.md#try-it-without-a-car):

    docker compose -f compose.yaml -f compose.build.yaml --profile grafana up -d --build

| Folder | What is in it |
|---|---|
| `cmd/xpeng-bridge` | the program, its settings and commands |
| `internal/xpeng` | XPENG's private API, ported from xpengtoolkit |
| `internal/bridge` | live data: readings, requests to the car, MQTT entities, history |
| `internal/export`, `internal/portal` | reading an export, and the automatic exports |
| `internal/web`, `internal/i18n` | the pages, and the texts in every language |
| `grafana`, `docs`, `site` | dashboards, images and examples, website |

## Releases

For the maintainer: open Actions > release > Run workflow and type the new version, such as
`1.2.3`. It tests `main`, publishes the image for amd64 and arm64, then creates the tag and the
release, with the merged pull requests as notes.

## Pull requests

- One subject per pull request, from a branch of your fork to `main`.
- Say why, and what you tried. "Tests only, no real car" is a fine answer when it is true.
- Add a test for a change of behaviour, with invented values.
- Update the [documentation](docs/README.md) when a setting or a behaviour changes, and `.env.example` for a variable.
- Code copied or ported from another project needs a compatible license and its notice in `NOTICE`.

Your contribution is published under the [MIT License](LICENSE) of the project. Everyone here
follows the [code of conduct](CODE_OF_CONDUCT.md).
