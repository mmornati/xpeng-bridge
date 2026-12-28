// What each way in gives. Names as in internal/export/read.go, internal/bridge/history.go and entities.go.
{
  const W = "wican", X = "xpeng"; // the two series: wican_log_value and xpeng_log_value
  // name, unit, export series, live series, name in the database, entity in Home Assistant
  const DATA = [
    ["Driving"],
    ["Speed", "km/h", W, X, "SPEED", "sensor.xpeng_speed"],
    ["Odometer", "km", W, X, "ODOMETER", "sensor.xpeng_odometer"],
    ["Range", "km", 0, X, "RANGE", "sensor.xpeng_range"],
    ["Position", "degrees", 0, X, "LATITUDE, LONGITUDE", "device_tracker.xpeng_location"],
    ["Acceleration, forward", "g", X, 0, "ACCEL_LONG", ""],
    ["Acceleration, sideways", "g", X, 0, "ACCEL_LAT", ""],
    ["Steering wheel", "degrees", X, 0, "STEERING", ""],
    ["Accelerator pedal", "%", X, 0, "PEDAL", ""],
    ["Brake", "0 or 1", X, 0, "BRAKE", ""],
    ["Motor torque", "Nm", X, 0, "MOTOR_TORQUE", ""],
    ["Battery and charge"],
    ["Battery level", "%", W, X, "SOC", "sensor.xpeng_soc"],
    ["Battery voltage", "V", W, 0, "HV_V", ""],
    ["Battery current", "A", W, 0, "HV_A", ""],
    ["Battery temperature, warmest", "°C", W, 0, "HV_T_MAX", ""],
    ["Battery temperature, coldest", "°C", W, 0, "HV_T_MIN", ""],
    ["Charge power", "kW", X, X, "CHARGE_POWER", "sensor.xpeng_charge_power"],
    ["Charge voltage and current", "V, A", 0, 1, "", "sensor.xpeng_charge_voltage, sensor.xpeng_charge_current"],
    ["Energy of the charge", "kWh", 0, X, "CHARGE_ENERGY", ""],
    ["Last charge, energy and end", "kWh, time", 0, X, "LAST_CHARGE_ENERGY, LAST_CHARGE_END", ""],
    ["Charge state", "", 0, 1, "", "sensor.xpeng_charge_state"],
    ["Charge limit", "%", 0, 1, "", "sensor.xpeng_charge_limit"],
    ["Charge current limit", "A", 0, 1, "", "sensor.xpeng_charge_current_limit"],
    ["Battery preheating", "", 0, 1, "", "binary_sensor.xpeng_battery_preheating"],
    ["Gear", "", 0, 1, "", "sensor.xpeng_gear"],
    ["Last data from the car", "", 0, 1, "", "sensor.xpeng_car_seen"],
    ["Charge time left", "min", 0, 1, "", "sensor.xpeng_charge_time_left"],
    ["Cable", "", 0, 1, "", "binary_sensor.xpeng_plugged"],
    ["The car"],
    ["Tyre pressures", "kPa", X, X, "TYRE_FL, TYRE_FR, TYRE_RL, TYRE_RR", "sensor.xpeng_tyre_fl, _fr, _rl, _rr"],
    ["Cabin temperature", "°C", 0, X, "CABIN_TEMP", "sensor.xpeng_cabin_temp"],
    ["Climate and target temperature", "°C", 0, 1, "", "binary_sensor.xpeng_climate, sensor.xpeng_target_temp"],
    ["Heated seats and steering wheel", "level", 0, 1, "", "sensor.xpeng_seat_heat_driver, _passenger, _rl, _rr, sensor.xpeng_wheel_heat"],
    ["Lock", "", 0, 1, "", "binary_sensor.xpeng_unlocked"],
    ["Doors, bonnet, boot", "", 0, 1, "", "binary_sensor.xpeng_door_fl, _fr, _rl, _rr, binary_sensor.xpeng_bonnet, binary_sensor.xpeng_trunk"],
    ["Windows", "", 0, 1, "", "binary_sensor.xpeng_window_fl, _fr, _rl, _rr"],
    ["Sentinel mode", "", 0, 1, "", "binary_sensor.xpeng_sentinel"],
    ["Software version, update waiting", "", 0, 1, "", "update.xpeng_software"],
    ["Messages of the app", "", 0, 1, "", "sensor.xpeng_message"],
    ["Picture of the car", "", 0, 1, "", "image.xpeng_picture"],
  ];
  const body = document.getElementById("rows"), search = document.getElementById("find"), count = document.getElementById("count");
  const LABEL = ["", "Unit", "Export", "Live data", "In the database", "In Home Assistant"];
  const cell = (i, text, cls, code) => {
    const td = document.createElement("td"); td.dataset.l = LABEL[i]; if (cls) td.className = cls;
    for (const [n, part] of (text ? text.split(", ") : []).entries()) { if (n) td.append(", "); if (code) { const c = document.createElement("code"); c.textContent = part; td.append(c); } else td.append(part); }
    return td;
  };
  let source = "all";
  function show() {
    const q = search.value.trim().toLowerCase(); let group = null, n = 0; body.replaceChildren();
    for (const r of DATA) {
      if (r.length === 1) { group = r[0]; continue; }
      if (source === "export" && !r[2] || source === "live" && !r[3] || q && !r.join(" ").toLowerCase().includes(q)) continue;
      if (group) { const tr = document.createElement("tr"); tr.className = "group"; const td = document.createElement("td"); td.colSpan = 6; td.textContent = group; tr.append(td); body.append(tr); group = null; }
      const tr = document.createElement("tr"); n++;
      tr.append(cell(0, r[0]), cell(1, r[1]), cell(2, r[2] ? "every second" : "no", r[2] ? "yes" : "no"), cell(3, r[3] ? "yes" : "no", r[3] ? "live" : "no"), cell(4, r[4], "", true), cell(5, r[5], "", true));
      body.append(tr);
    }
    count.textContent = n ? n + (n === 1 ? " line" : " lines") : "Nothing has that name.";
    for (const b of document.querySelectorAll("[data-source]")) b.setAttribute("aria-pressed", b.dataset.source === source);
  }
  for (const b of document.querySelectorAll("[data-source]")) b.addEventListener("click", () => { source = b.dataset.source; show(); });
  search.addEventListener("input", show); show();
}
