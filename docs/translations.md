# Translating xpeng-bridge

Each language is one file, `internal/i18n/<code>.json`, built into the program. `en.json` is
the reference. You can correct a text on GitHub's website, without installing anything: open
the file, press the pencil and propose the change.

## The file

| Section | What it is | Needed |
|---|---|---|
| `name` | the language, in the language itself | yes |
| `fields`, `entities` | names shown in Home Assistant and on the data page | yes |
| `values` | states, such as "charging" | yes |
| `notes` | remarks on the data page | English when missing |
| `page` | the pages: login, settings, exports, and the errors you can solve | English when missing |

To add a language, copy `en.json` to `<code>.json` and translate the values, not the keys.
The code is the one Home Assistant uses: `it`, `el`, `pt`. In `page`, `lang` is the same code
and `dir` is `ltr`, or `rtl` for a language written from right to left. Then run:

    go test ./internal/i18n ./internal/bridge
    go test -v ./internal/i18n | grep "in English"    # what is still to translate

## Rules

- Keep `{placeholders}`, addresses, commands, file names and names in capitals (`VM_URL`) as they are.
- Keep XPENG, Home Assistant, VictoriaMetrics, MQTT, VIN, WLTP and ZIP as they are.
- Names are short: Home Assistant shows them in a narrow column. Use its own words when it has them.
- A number never goes before the word it counts, because many languages then change the word:
  "Points written: {points}", not "{points} points written".
- Translate every warning completely: what can wake the car, what must not be shared, what is
  sent to XPENG. Add nothing that English does not say.
- `door_*` is said of a door, `lid_*` of the bonnet or the trunk, `charge_*` and `schedule_*` of a
  charge, `cable_*` of the cable: let each agree with its word.
- **Changing a text in `values` changes a state in Home Assistant**, and can stop someone's
  automation. Do it only to correct a mistake, and say so in the pull request.

## XPENG's own words

XPENG publishes [its manuals](https://www.xpeng.com/user-manual) in several languages. These
are the words of the L03's manual. They are a help, not a rule: some manuals were translated by
a machine, and the Portuguese one is Brazilian. Take words from them, never sentences.

| Code | Charge limit | Battery preheating | Seat heating | Scheduled charging |
|---|---|---|---|---|
| en | Charging Limit | Battery Preheating | Seat heating | Scheduled Charging |
| fr | Limite de charge | Préchauffage de la batterie | Chauffage du siège | Charge programmée |
| de | Ladegrenze | Batterievorwärmung | Sitzheizung | Geplanter Ladevorgang |
| nl | Laadlimiet | Voorverwarming van de accu | Stoelverwarming | Gepland opladen |
| es | Límite de carga | Precalentamiento de la batería | Calefacción del asiento | Carga programada |
| pl | Wartość graniczna ładowania | Podgrzewanie zestawu akumulatorów | Podgrzewanie foteli | Ładowanie zaplanowane |
| ro | Limită de încărcare | Preîncălzirea bateriei | Încălzirea scaunului | Încărcare programată |
| pt-BR | Limite de carregamento | Pré-aquecimento da bateria | Aquecimento do assento | Carregamento programado |
| ar | حد الشحن | التسخين المسبق للبطارية | تدفئة المقعد | الشحن المجدول |
| da | Opladningsgrænse | Forvarmning af batteri | Sædevarme | Planlagt opladning |
| sv | Laddningsgräns | Förvärmning av batteri | Sätesvärme | Schemalagd laddning |
| nb | Ladegrense | Forvarming av batteri | Setevarme | Planlagt lading |

XPENG calls its sentinel mode XGUARD in all of them.
