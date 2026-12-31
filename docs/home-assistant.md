# Home Assistant

The [live data](live-data.md) reaches Home Assistant as entities, over the MQTT broker that it already uses. Nothing to install in Home Assistant. The names come in [your language](settings.md#language).

<img src="images/home-assistant.png" alt="Home Assistant: the car, battery, charge power, tyres, doors and windows" width="100%">

## An example dashboard

[`docs/home-assistant/dashboard.yaml`](home-assistant/dashboard.yaml) is an example for the
live data, made with Home Assistant's own cards: battery, charge, tyres, doors. Its first lines
say how to add it.

## Automations in any language

The entity ids are in English in every language, for example `sensor.xpeng_charge_state`.

Home Assistant sees a text state as it is written, so it changes with the language. An
automation that must work in any language can wait for the attribute `code` of the same
entity instead, which is always `charging`, `scheduled`, `level_2`...

## Home Assistant alone

If Home Assistant's own history is enough, you do not need VictoriaMetrics, and you do
without the exports, the CSV and the dashboards. Turn "History" off on the
setup page, then:

    docker compose stop victoriametrics
    docker compose up -d xpeng-bridge

---

[All the documentation](README.md) · [Back to the project](../README.md)
