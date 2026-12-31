# Your data

What each way in gives, how to add an export, and where everything is kept.

## What you get

| | Export | Live data |
|---|:---:|:---:|
| How often | every second, while the car is awake | cloud every 5 min; from the car itself, [only if you allow it](asking-the-car.md) |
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

## Use it

Everything is in VictoriaMetrics, on your machine:

- **CSV**: http://localhost:8090/import downloads any period.
- **Grafana**: [three dashboards](grafana.md) are ready.
- **Its own page**: http://localhost:8428/vmui draws a query such as
  `wican_log_value{param="SOC"}`.
- **[Home Assistant](home-assistant.md)** gets the live data. It cannot receive the past, because it dates an
  MQTT value when it arrives: that is why the history has its own database. See
  [the database](#the-database) for the names.

## Add an export

XPENG gives the owner, under the EU Data Act, what the car recorded in the last 30
days. Ask for it at https://www.xpeng.com/data-act/my-data, choose the ZIP on
http://localhost:8090/import and press "Add to the history". That page lists the steps.

### Exports that come by themselves

The same page can also turn on automatic exports. They are off until you paste the
`Cookie` line of a session you opened yourself on XPENG's website, because its
login has a captcha, which this program never answers. The program then checks
that session once a day and, every week, asks for the last 14 days, or 30 after a
long pause, waits for the file and adds it. When XPENG ends the session, it stops
and `binary_sensor.xpeng_export_login_required` turns on: sign in again and paste
the new line. `sensor.xpeng_last_export` is the time of the last import. The
session is kept in the `data` volume, in `export.json`, and only sent to
www.xpeng.com. "Turn off" deletes it.

## The database

With `VM_URL` set, the main values are also written to VictoriaMetrics with the
time they were received, as `xpeng_log_value{param="SOC"}` and so on. **This
includes the car's position**: anyone who can read that database can see where
the car has been.

The `history` volume holds the database. `compose.yaml` keeps it for 100 years:
VictoriaMetrics alone would drop what is older than a month.

### What an export writes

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

---

[All the documentation](README.md) · [Back to the project](../README.md)
