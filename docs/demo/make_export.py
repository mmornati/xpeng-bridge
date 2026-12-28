#!/usr/bin/env python3
"""Write an invented XPENG export: 30 days of a car that does not exist.

    python3 docs/demo/make_export.py demo-export.zip

Drop the file on http://localhost:8090/import to try the program and its
dashboards without a car. Every number is made up; the screenshots of the README
come from it.
"""
import csv
import io
import math
import random
import sys
import time
import zipfile

CAPACITY = 87.5 * 3600  # kJ
MASS = 2200
COLUMNS = [
    "vin", "timer", "esp_vehspd", "cdcu_totalodometer", "ldcu_bms_soc_disp",
    "bms_battcurr", "bms_battvolt", "bms_batttempmax_gb", "bms_batttempmin_gb",
    "ldcu_chrgpwr", "esp_vehlongaccel", "esp_vehlateralaccel", "eps_steeringangle",
    "ldcu_accpedalsig", "ldcu_brkpedalst", "ipur_acttorq",
    "ldcu_tpmsprfl", "ldcu_tpmsprfr", "ldcu_tpmsprrl", "ldcu_tpmsprrr",
]
# Speed to hold in km/h, for how many seconds.
CITY = [(50, 45), (0, 20), (48, 70), (30, 40), (0, 15), (52, 60)]
ROAD = [(80, 150), (88, 200), (50, 40), (84, 180), (70, 60)]
MOTORWAY = [(105, 120), (120, 420), (108, 90), (122, 500), (110, 100)]


class Car:
    def __init__(self):
        self.km, self.soc, self.heat, self.rows, self.leak = 12480.0, 82.0, 9.0, [], 0.0

    def row(self, at, speed=0.0, kw=0.0, charge=0.0, along=0.0, side=0.0, wheel=0.0):
        volts = 528 + self.soc * 0.62 - kw * 0.12
        self.soc = min(100.0, max(3.0, self.soc - kw / CAPACITY * 100))
        self.heat += (abs(kw) * 0.00005) - (self.heat - 9) * 0.00006
        warm = min(speed, 110) * 0.11
        tyres = [252 + warm, 253 + warm, 268 + warm, 268 - self.leak + warm]
        self.rows.append([
            "DEMO", at, round(speed, 1), int(self.km), round(self.soc),
            round(kw * 1000 / volts, 1), round(volts, 1), round(self.heat + 1.5), round(self.heat),
            round(charge, 1), round(along / 9.81, 3), round(side, 3), round(wheel, 1),
            round(max(0, kw) / 2.1, 1), int(along < -1.9), round(kw * 9550 / max(600, speed * 78)),
            *(round(t) for t in tyres),
        ])

    def drive(self, at, parts):
        speed, bend = 0.0, 0.0
        for target, seconds in [*parts, (0, 25)]:
            target *= random.uniform(0.94, 1.04)
            for _ in range(int(seconds * random.uniform(0.8, 1.2))):
                gap = (target + 2.5 * math.sin(at / 19) * (target > 0) - speed) / 3.6
                along = max(-2.3, min(1.9 - speed / 110, gap * 0.35)) * random.uniform(0.85, 1.1)
                before, speed = speed, max(0.0, speed + along * 3.6)
                ms = (speed + before) / 7.2
                force = MASS * along + 0.0105 * MASS * 9.81 + 0.32 * ms * ms * 1.22
                kw = force * ms / 1000
                kw = kw / 0.89 if kw > 0 else max(-130.0, kw * 0.8)
                bend = bend * 0.93 + random.gauss(0, 0.012) * (speed > 5)
                self.km += ms / 1000
                self.row(at, speed, kw + 0.9, along=along, side=bend * min(1, speed / 60),
                         wheel=bend * 9000 / max(25, speed))
                at += 1
        return at

    def charge(self, at, until, fast=False):
        while self.soc < until:
            # A fast charge slows down as the battery fills.
            kw = min(215, 60 + 9 * self.soc, 215 - max(0, self.soc - 45) * 3.6) if fast else 7.2
            self.row(at, kw=-kw * 0.94, charge=kw)
            at += 1
        return at


def main():
    random.seed(6)
    car = Car()
    today = int(time.time()) // 86400 * 86400
    for day in range(30, 0, -1):
        start = today - day * 86400
        car.leak += 1.1
        car.heat = 8 + 3 * math.sin(day / 4)
        weekend = time.gmtime(start).tm_wday >= 5
        if weekend and day % 7 in (1, 2) and time.gmtime(start).tm_wday == 5:  # a long trip, with a fast charge
            at = car.drive(start + 8 * 3600 + 1200, CITY + ROAD + MOTORWAY * 3 + ROAD)
            if car.soc < 60:
                at = car.charge(at + 240, 80, fast=True)
            car.drive(at + 5 * 3600, ROAD + MOTORWAY * 3 + ROAD + CITY)
        elif weekend:
            car.drive(start + 10 * 3600 + random.randint(0, 5000), CITY * 2 + ROAD)
        else:
            car.drive(start + 7 * 3600 + random.randint(0, 1500), CITY + ROAD * 2 + CITY)
            car.drive(start + 17 * 3600 + random.randint(0, 2500), CITY + ROAD * 2 + CITY * 2)
        if car.soc < 45:
            car.charge(start + 21 * 3600, 80)

    text = io.StringIO()
    out = csv.writer(text)
    out.writerow(COLUMNS)
    out.writerows(car.rows)
    with zipfile.ZipFile(sys.argv[1], "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr("demo_drive_and_power.csv", text.getvalue())
    print(f"{len(car.rows):,} rows, {car.km - 12480:,.0f} km, battery at {car.soc:.0f} %")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    main()
