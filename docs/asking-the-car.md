# Asking the car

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

## Can it drain the battery?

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

---

[All the documentation](README.md) · [Back to the project](../README.md)
