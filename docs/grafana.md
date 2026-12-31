# Grafana

<p align="center"><img src="images/grafana-one-drive.png" alt="Grafana: speed, battery power, battery level and temperature of one drive that ends with a fast charge" width="100%"></p>

Three dashboards come with the program: drives (distance, speed, consumption,
battery), charging, and car (tyres, voltage, odometer, accelerations). None shows the
position. Consumption, battery voltage and battery temperatures come from the exports
or a WiCAN dongle: live data alone does not have them.

## Without a Grafana

This starts one, with the database and the dashboards in place:

    docker compose --profile grafana up -d

Open http://localhost:3000 with the user `admin` and the password `admin`, and
choose another password. Only then, to open it from another machine, put
`GRAFANA_ADDRESS=` and your server's LAN address in `.env`. Run the same command after
an update: it also updates the dashboards. To change one, save a copy.

## With your own Grafana

For example the Home Assistant add-on. Add a Prometheus
data source with the address of VictoriaMetrics, import the three `.json` files of
[`grafana/dashboards`](../grafana/dashboards), and choose that source at the top of each.
If that Grafana is not on the same machine, put `DATABASE_ADDRESS=` and your server's
LAN address in `.env`, then use `http://<that address>:8428`. The database has no
password, and with live data it holds the car's position: do this only on a network you
trust.

---

[All the documentation](README.md) · [Back to the project](../README.md)
