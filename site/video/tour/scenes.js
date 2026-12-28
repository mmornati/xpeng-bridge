/* The one-minute tour of xpeng-bridge, drawn on a canvas (see ../engine/engine.js).
 * Each scene is a pure function of t, tied to the sentences of script.json.
 * The car and the drive (drive.js) are invented. */
"use strict";

const GREEN = "#1fd6a0", BLUE = "#4f8cff", NIGHT = "#0a1020", EDGE = "#5b7391", PALE = "#c9d6e8";

/* ---------- the car: 960 x 440 units, wheels on y = 388, facing left ---------- */
const P = s => new Path2D(s);
const CAR = {
  body: P("M46 300C42 246 66 214 122 202L250 180C322 118 400 88 510 86C620 85 702 116 776 176L868 196C912 206 926 240 924 298C923 322 912 332 890 334L72 334C54 334 48 322 46 300Z"),
  glass: P("M284 182C346 132 414 110 494 108L494 184ZM510 108C596 108 662 130 724 176L712 184L510 184Z"),
  shine: P("M60 262C250 236 700 232 916 252"),
  seams: P("M502 186V318M288 188C280 230 284 280 300 318"),
  handles: P("M534 212H580M330 214H376"),
  front: P("M62 226C86 214 110 210 142 210"), rear: P("M866 216C890 218 904 226 912 240"),
};
function car(x, y, k, { spin = 0, lights = 1, dim = 0, alpha = 1, flip = false } = {}) {
  ctx.save();
  ctx.globalAlpha *= alpha;
  ctx.translate(x, y); ctx.scale(flip ? -k : k, k); ctx.translate(-480, -388);
  ctx.fillStyle = "rgba(0,0,0,.4)"; ctx.beginPath(); ctx.ellipse(480, 384, 430, 15, 0, 0, 7); ctx.fill();
  const g = ctx.createLinearGradient(0, 86, 0, 334);
  g.addColorStop(0, "#e9f0f8"); g.addColorStop(0.55, "#a9bbd0"); g.addColorStop(1, "#5c7089");
  ctx.fillStyle = g; ctx.fill(CAR.body);
  ctx.fillStyle = "#13233f"; ctx.fill(CAR.glass);
  ctx.lineCap = "round";
  const stroke = (p, c, w) => { ctx.strokeStyle = c; ctx.lineWidth = w; ctx.stroke(p); };
  stroke(CAR.shine, "rgba(255,255,255,.5)", 4); stroke(CAR.seams, "#4b5f78", 3); stroke(CAR.handles, "#4b5f78", 6);
  stroke(P("M330 326H650"), "#26364d", 16);
  if (dim) { ctx.fillStyle = `rgba(8,14,28,${dim})`; ctx.fill(CAR.body); }
  stroke(CAR.front, lights ? "#fff" : "#6f8299", 9); stroke(CAR.rear, lights ? "#ff5964" : "#7a3540", 9);
  for (const wx of [218, 748]) {
    const c = (r, f) => { ctx.fillStyle = f; ctx.beginPath(); ctx.arc(wx, 318, r, 0, 7); ctx.fill(); };
    c(70, "#18253a"); c(60, "#0a111e"); c(42, dim ? "#54667e" : "#8ea2ba");
    ctx.strokeStyle = "#33455e"; ctx.lineWidth = 10;
    for (let i = 0; i < 5; i++) {
      const a = spin + i * Math.PI / 5, dx = Math.cos(a) * 40, dy = Math.sin(a) * 40;
      ctx.beginPath(); ctx.moveTo(wx - dx, 318 - dy); ctx.lineTo(wx + dx, 318 + dy); ctx.stroke();
    }
    c(10, "#dfe8f2");
  }
  ctx.restore();
}
/* headlight beam in front of a car drawn by car() */
function beam(x, y, k, a) {
  const fx = x - 420 * k, fy = y - 172 * k, g = ctx.createLinearGradient(fx, 0, fx - 420, 0);
  g.addColorStop(0, `rgba(210,230,255,${0.32 * a})`); g.addColorStop(1, "rgba(210,230,255,0)");
  ctx.fillStyle = g; ctx.beginPath(); ctx.moveTo(fx, fy - 4); ctx.lineTo(fx - 420, fy - 34); ctx.lineTo(fx - 420, y + 12); ctx.lineTo(fx, fy + 18); ctx.fill();
}

function sky(t) {
  const g = ctx.createLinearGradient(0, 0, W, H);
  g.addColorStop(0, NIGHT); g.addColorStop(1, "#0d2a2b");
  ctx.fillStyle = g; ctx.fillRect(0, 0, W, H);
}
const title = (s, k, size = 52, y = 132) => headline(s, k, y, size);
const fade = (t, a, d = 0.5) => seg(t, a, a + d);

/* ---------- 1. the question ---------- */
const READS = ["87 km/h", "71 %", "2.5 bar", "31 kW", "24 °C", "0.12 g", "88 km/h", "548 V", "12 % pedal", "57 A", "2.7 bar", "-18 kW", "89 km/h", "3.1° wheel"];
function sQuestion(t, d, cues) {
  const road = 566, ask = at(cues, 3, 7), calm = 1 - fade(t, ask - 0.55, 0.5);
  // hills far away, then posts: the nearer, the faster
  for (const [n, h, sp, c] of [[3, 120, 14, "#10203a"], [4, 74, 30, "#142a44"]]) {
    ctx.fillStyle = c; ctx.beginPath(); ctx.moveTo(0, road);
    for (let x = 0; x <= W; x += 20) { const u = (x - t * sp) / W * Math.PI * n; ctx.lineTo(x, road - h * (0.55 + 0.3 * Math.sin(u) + 0.15 * Math.sin(u * 2.3 + 1))); }
    ctx.lineTo(W, road); ctx.fill();
  }
  ctx.fillStyle = "#0b1526"; ctx.fillRect(0, road, W, H - road);
  line([[0, road], [W, road]], "#2a3d5c", 2);
  for (let i = 0; i < 9; i++) { const x = ((i * 180 + t * 420) % 1620) - 160; panel(x, road + 62, 92, 5, { r: 2, fill: "#40587a", stroke: false }); }
  const cx = lerp(1420, 760, outCubic(seg(t, 0, 2.4))), cy = road + 44;
  beam(cx, cy, 0.52, 1);
  car(cx, cy, 0.52, { spin: -t * 9 });
  // what the car writes down, escaping behind it
  const R = rng(7);
  for (let i = 0; i < 46; i++) {
    const born = 0.9 + i * 0.22, lane = (i * 2) % 5, word = READS[Math.floor(R() * READS.length)], life = 3.1, k = (t - born) / life;
    if (k <= 0 || k >= 1) continue;
    const x = cx + 20 + k * 620, y = cy - 196 - lane * 34 - k * 170;
    text(word, x, y, { size: 21, weight: 600, font: MONO, color: i % 3 ? GREEN : PALE, alpha: Math.sin(Math.PI * k) * (0.35 + 0.65 * calm) });
  }
  const words = ["Speed", "Battery", "Tyres", "Pedals"], s1 = at(cues, 1, 3);
  title("One row per second", fade(t, 0.3, 0.7) * calm, 54, 132);
  words.forEach((w, i) => { const k = outBack(fade(t, s1 + i * 0.5, 0.45)); if (k > 0) pill(w, 80 + [0, 122, 264, 390][i], 190, { size: 21, fill: "rgba(31,214,160,.14)", stroke: GREEN, color: "#fff", alpha: clamp(k) * calm }); });
  title("Where is the data?", fade(t, ask, 0.7), 84, 210);
}

/* ---------- 2. your right ---------- */
function zip(x, y, k = 1, a = 1) {
  ctx.save(); ctx.globalAlpha *= a; ctx.translate(x, y); ctx.scale(k, k);
  panel(-62, -78, 124, 156, { r: 12, fill: "#e9f0f8", stroke: false, shadow: true });
  ctx.fillStyle = "#9fb3ca"; ctx.beginPath(); ctx.moveTo(26, -78); ctx.lineTo(62, -42); ctx.lineTo(26, -42); ctx.fill();
  for (let i = 0; i < 6; i++) panel(i % 2 ? -36 : -24, -66 + i * 12, 12, 8, { r: 2, fill: "#5c7089", stroke: false });
  text("ZIP", 0, 48, { size: 34, weight: 800, font: SORA, color: "#0d2a2b", align: "center" });
  ctx.restore();
}
function sRight(t, d, cues) {
  title("Ask for it", fade(t, 0.2, 0.7), 60, 140);
  text("The EU Data Act gives owners their car's data.", 80, 186, { size: 23, color: PALE, alpha: fade(t, 0.8) });
  const a = at(cues, 1, 3), fill = outCubic(seg(t, a + 0.2, a + 2.4));
  // thirty days, filled one by one
  for (let i = 0; i < 30; i++) {
    const x = 80 + (i % 6) * 66, y = 262 + Math.floor(i / 6) * 66, on = clamp(fill * 30 - i);
    panel(x, y, 54, 54, { r: 10, fill: "#121c30", stroke: "#2a3d5c", alpha: fade(t, 0.5 + i * 0.02) });
    if (on > 0) panel(x, y, 54, 54, { r: 10, fill: GREEN, stroke: false, alpha: on * 0.9 });
    text(String(i + 1), x + 27, y + 34, { size: 19, weight: 600, align: "center", color: on > 0.5 ? "#06231c" : "#8fa5bf", alpha: fade(t, 0.5 + i * 0.02) });
  }
  arrow(500, 424, 590, 424, fade(t, a + 1.2, 0.6), GREEN);
  // the file: rows pour in, one per second of driving
  const open = outCubic(seg(t, a + 1.4, a + 2.1));
  ctx.save(); ctx.globalAlpha *= open;
  panel(630, 246, 570, 356, { r: 14, fill: "#0e1829", stroke: "#2a3d5c", shadow: true });
  ["time", "km/h", "battery", "volts", "amps"].forEach((h, i) => text(h, 660 + i * 112, 284, { size: 17, weight: 600, color: "#8fa5bf" }));
  line([[650, 300], [1180, 300]], "#2a3d5c", 1);
  ctx.beginPath(); ctx.rect(630, 302, 570, 290); ctx.clip();
  const off = Math.max(0, t - a - 1.6) * 2.4, n0 = Math.floor(off);
  for (let i = 0; i < 11; i++) {
    const n = n0 + i, R = rng(900 + n), y = 334 + (i - (off - n0)) * 30, sp = 64 + n * 0.8 + R();
    [`08:20:${String((12 + n) % 60).padStart(2, "0")}`, sp.toFixed(1), "71", (568 + R() * 3).toFixed(1), (38 + R() * 14).toFixed(1)]
      .forEach((v, j) => text(v, 660 + j * 112, y, { size: 19, font: MONO, color: j ? "#fff" : GREEN }));
  }
  ctx.restore();
  zip(1130, 590, 0.72 * outBack(fade(t, a + 2.2, 0.5)), fade(t, a + 2.2, 0.2));
}

/* ---------- 3. bring it home ---------- */
function cylinder(x, y, w, h, level, a = 1) {
  ctx.save(); ctx.globalAlpha *= a;
  const e = 24, shape = () => { ctx.beginPath(); ctx.ellipse(x + w / 2, y, w / 2, e, 0, Math.PI, 0); ctx.lineTo(x + w, y + h); ctx.ellipse(x + w / 2, y + h, w / 2, e, 0, 0, Math.PI); ctx.closePath(); };
  shape(); ctx.fillStyle = "#16243c"; ctx.fill();
  ctx.save(); shape(); ctx.clip(); const top = y + h + e - (h + e) * level;
  const g = ctx.createLinearGradient(x, 0, x + w, 0); g.addColorStop(0, "#14a57c"); g.addColorStop(0.5, GREEN); g.addColorStop(1, "#0f8463");
  ctx.fillStyle = g; ctx.fillRect(x, top, w, h * 2);
  if (level > 0) { ctx.fillStyle = "#7df0cd"; ctx.beginPath(); ctx.ellipse(x + w / 2, top, w / 2, e * 0.8, 0, 0, 7); ctx.fill(); }
  ctx.restore();
  ctx.strokeStyle = PALE; ctx.lineWidth = 3; shape(); ctx.stroke();
  ctx.beginPath(); ctx.ellipse(x + w / 2, y, w / 2, e, 0, 0, Math.PI); ctx.stroke();
  ctx.restore();
}
function sHome(t, d, cues) {
  title("Bring it home", fade(t, 0.2, 0.7), 60, 140);
  const b = at(cues, 1, 3.6), k = outCubic(seg(t, 0.2, 1.3));
  // the house
  const roof = partial([[330, 330], [745, 196], [1160, 330]], k);
  ctx.fillStyle = `rgba(18,28,48,${0.85 * k})`; ctx.beginPath(); ctx.moveTo(350, 324); ctx.lineTo(745, 196); ctx.lineTo(1140, 324); ctx.lineTo(1140, 620); ctx.lineTo(350, 620); ctx.fill();
  line(roof, PALE, 7); line(partial([[350, 330], [350, 620], [1140, 620], [1140, 330]], k), EDGE, 3);
  // the ZIP flies in
  const f = inOut(seg(t, 0.9, 2.1));
  if (f < 1) zip(lerp(-90, 500, f), 440 - Math.sin(f * Math.PI) * 150, lerp(1, 0.35, f));
  const pop = 1 + 0.06 * Math.sin(Math.PI * seg(t, 2.0, 2.5));
  ctx.save(); ctx.translate(560, 460); ctx.scale(pop, pop); ctx.globalAlpha *= fade(t, 0.7);
  panel(-150, -78, 300, 156, { r: 16, fill: "#17243d", stroke: GREEN, lw: 3, shadow: true });
  text("xpeng-bridge", 0, -6, { size: 31, weight: 700, font: SORA, align: "center" });
  text("reads, never commands", 0, 30, { size: 19, color: PALE, align: "center" });
  ctx.restore();
  line([[714, 460], [880, 460]], "#2a3d5c", 4, fade(t, 1.6));
  if (t > 2.2) packets(714, 460, 880, 460, t, { n: 6, period: 1.1, color: GREEN, r: 6 });
  cylinder(890, 372, 180, 170, 0.86 * inOut(seg(t, 2.3, b + 2.2)), fade(t, 1.2));
  text("your database", 980, 602, { size: 20, weight: 600, align: "center", alpha: fade(t, 1.6) });
  ["One container", "Your own machine", "No cloud of ours"].forEach((s, i) => pill(s, 80, 400 + i * 56, { size: 19, fill: "#121c30", stroke: EDGE, color: "#fff", alpha: fade(t, b + 0.2 + i * 0.5) }));
}

/* ---------- 4. see it ---------- */
const D = window.DRIVE, N = D.speed.length;
function sSee(t, d, cues) {
  title("A drive becomes a picture", fade(t, 0.2, 0.7), 52, 124);
  const b = at(cues, 1, 3), k = inOut(seg(t, 0.7, d - 1.6)), n = Math.max(2, Math.floor(k * N));
  const X = i => 80 + i / (N - 1) * 1120, i = n - 1;
  const grid = (y, h, name, c, a) => { line([[80, y], [1200, y]], "#2a3d5c", 1, a); text(name, 80, y - h - 10, { size: 19, weight: 600, color: c, alpha: a }); };
  const plot = (v, y, h, lo, hi, c) => {
    const pts = []; for (let j = 0; j < n; j++) pts.push([X(j), y - (v[j] - lo) / (hi - lo) * h]);
    const base = y - (0 - lo) / (hi - lo) * h, g = ctx.createLinearGradient(0, y - h, 0, y);
    g.addColorStop(0, c + "66"); g.addColorStop(1, c + "08"); ctx.fillStyle = g;
    ctx.beginPath(); ctx.moveTo(pts[0][0], base); pts.forEach(p => ctx.lineTo(...p)); ctx.lineTo(pts[n - 1][0], base); ctx.fill();
    line(pts, c, 3); dot(...pts[n - 1], 7, "#fff");
  };
  const a = fade(t, 0.4);
  grid(350, 140, "Speed", GREEN, a); plot(D.speed, 350, 140, 0, 135, GREEN);
  grid(590, 170, "Power", BLUE, a); line([[80, 545], [1200, 545]], "#40587a", 1, a, [4, 6]);
  // charging counts upwards, in its own colour: energy going in
  const C0 = D.charge, up = D.power.map((p, j) => j >= C0 - 2 && p < 0 ? -p : p);
  plot(up, 590, 170, -70, 200, BLUE);
  if (n > C0) { ctx.save(); ctx.beginPath(); ctx.rect(X(C0 - 1), 400, 400, 200); ctx.clip(); plot(up, 590, 170, -70, 200, "#ffd166"); ctx.restore(); }
  const big = (v, u, x, c) => { text(v, x, 656, { size: 42, weight: 700, font: SORA, color: c, alpha: a }); text(u, x + measure(v, 42, 700, SORA) + 10, 656, { size: 20, color: PALE, alpha: a }); };
  big(String(D.speed[i]), "km/h", 80, GREEN); big(String(up[i]), n > C0 ? "kW, charging" : "kW", 330, n > C0 ? "#ffd166" : BLUE); big(Math.round(D.soc[i]) + "", "% battery", 660, "#fff");
  text("invented car", 1200, 656, { size: 17, color: "#8fa5bf", align: "right", alpha: a });
  if (n > C0 + 8) text("fast charge", X(C0) - 14, 440, { size: 20, weight: 600, color: "#ffd166", align: "right", alpha: fade(k * N, C0 + 8, 20) });
}

/* ---------- 5. go live ---------- */
function phone(x, y, a) {
  panel(x, y, 104, 190, { r: 18, fill: "#17243d", stroke: PALE, lw: 3, alpha: a });
  panel(x + 34, y + 12, 36, 6, { r: 3, fill: EDGE, stroke: false, alpha: a });
  dot(x + 52, y + 78, 20, BLUE, a); ctx.save(); ctx.globalAlpha *= a; ctx.fillStyle = BLUE; ctx.beginPath(); ctx.ellipse(x + 52, y + 132, 34, 24, 0, Math.PI, 0); ctx.fill(); ctx.restore();
}
function sLive(t, d, cues) {
  title("Go live", fade(t, 0.2, 0.7), 60, 140);
  const b = at(cues, 1, 2), h = lerp(b, d, 0.52);
  car(270, 620, 0.44, { alpha: fade(t, 0.3), lights: 1 });
  text("your car", 270, 662, { size: 20, weight: 600, align: "center", alpha: fade(t, 0.4) });
  const wire = (p, k, c) => { line(p, "#2a3d5c", 4, fade(t, b)); line(partial(p, k), c, 4); if (k >= 1) for (let i = 1; i < p.length; i++) packets(...p[i - 1], ...p[i], t, { n: 4, period: 1.2, color: "#fff", r: 4 }); };
  wire([[210, 470], [210, 330], [360, 330]], seg(t, b, b + 0.7), BLUE);
  phone(368, 234, fade(t, b + 0.3)); text("second account", 420, 212, { size: 20, weight: 600, align: "center", alpha: fade(t, b + 0.4) });
  wire([[476, 330], [560, 330]], seg(t, b + 0.9, b + 1.4), BLUE);
  panel(566, 262, 230, 136, { r: 16, fill: "#17243d", stroke: BLUE, lw: 3, alpha: fade(t, b + 0.5), shadow: true });
  text("xpeng-bridge", 681, 338, { size: 25, weight: 700, font: SORA, align: "center", alpha: fade(t, b + 0.5) });
  wire([[798, 330], [858, 330]], seg(t, h - 0.5, h), BLUE);
  // Home Assistant lights up
  const a = fade(t, h - 0.3, 0.6);
  panel(866, 160, 334, 460, { r: 18, fill: "#101a2c", stroke: "#40587a", alpha: a, shadow: true });
  text("Home Assistant", 890, 202, { size: 24, weight: 700, font: SORA, alpha: a });
  [["Battery", "64 %"], ["Charging", "148 kW"], ["Time left", "9 min"], ["Doors", "closed"], ["Cabin", "20.5 °C"], ["Tyres", "2.5 bar"]].forEach(([n, v], i) => {
    const k = outBack(fade(t, h + 0.1 + i * 0.16, 0.45)), y = 224 + i * 63; if (k <= 0) return;
    panel(886, y, 294, 53, { r: 11, fill: "#1a2a45", stroke: false, alpha: clamp(k) });
    dot(912, y + 27, 7, i === 1 ? "#ffd166" : BLUE, clamp(k));
    text(n, 932, y + 34, { size: 20, color: PALE, alpha: clamp(k) }); text(v, 1164, y + 34, { size: 21, weight: 700, align: "right", alpha: clamp(k) });
  });
  text("invented values", 1200, 646, { size: 17, color: "#8fa5bf", align: "right", alpha: a });
}

/* ---------- 6. read only ---------- */
function sSafe(t, d, cues) {
  const b = at(cues, 1, 2.4), R = rng(3);
  for (let i = 0; i < 60; i++) dot(R() * W, R() * 400, 1 + R() * 1.3, "#fff", 0.25 + 0.35 * (0.5 + 0.5 * Math.sin(t * 1.5 + i)));
  ctx.fillStyle = "#dfe8f2"; ctx.beginPath(); ctx.arc(1080, 130, 46, 0.75, 4.35); ctx.arc(1104, 116, 45, 3.95, 1.2, true); ctx.fill();
  title("It only reads", fade(t, 0.2, 0.7), 72, 160);
  ctx.fillStyle = "#0b1526"; ctx.fillRect(0, 588, W, H); line([[0, 588], [W, 588]], "#2a3d5c", 2);
  car(860, 626, 0.62, { lights: 0, dim: 0.45, alpha: fade(t, 0.2) });
  // a padlock that closes on "only"
  const k = outBack(fade(t, 0.5, 0.6)), x = 210, y = 400, s = 1;
  ctx.save(); ctx.globalAlpha *= clamp(k); ctx.translate(x, y); ctx.scale(s, s);
  ctx.strokeStyle = PALE; ctx.lineWidth = 18; ctx.lineCap = "round";
  const up = lerp(34, 0, outCubic(seg(t, 1.0, 1.35)));
  ctx.beginPath(); ctx.moveTo(-44, 0); ctx.lineTo(-44, -44 - up); ctx.arc(0, -44 - up, 44, Math.PI, 0); ctx.lineTo(44, up ? -44 - up + 20 : 0); ctx.stroke();
  panel(-76, -10, 152, 122, { r: 18, fill: GREEN, stroke: false }); dot(0, 40, 14, "#06231c"); panel(-6, 44, 12, 34, { r: 5, fill: "#06231c", stroke: false });
  ctx.restore();
  ["Unlock", "Start", "Climate"].forEach((w, i) => {
    const a = fade(t, b + i * 0.25), y = 330 + i * 62; pill(w, 340, y, { size: 22, fill: "#121c30", stroke: EDGE, color: "#8fa5bf", alpha: a });
    line(partial([[330, y + 1], [396 + measure(w, 22, 600), y + 1]], seg(t, b + 0.5 + i * 0.25, b + 0.9 + i * 0.25)), "#ff5964", 4);
  });
  // the parked car sleeps
  const z = lerp(b, d, 0.45);
  for (let i = 0; i < 3; i++) { const p = ((t - z) / 2.6 + i / 3) % 1; if (t > z) text("z", 960 + p * 90 + Math.sin(p * 6) * 8, 380 - p * 130, { size: 24 + p * 26, weight: 700, font: SORA, color: BLUE, alpha: Math.sin(Math.PI * p) * fade(t, z) }); }
}

/* ---------- 7. thanks ---------- */
function sThanks(t, d, cues) {
  const b = at(cues, 1, 3), up = inOut(seg(t, b - 0.3, b + 0.5));
  const v = D.speed, pts = v.filter((_, i) => i % 4 === 0).map((s, i, a) => [i / (a.length - 1) * W, 690 - s * 0.95]);
  line(partial(pts, outCubic(seg(t, 0.2, 3))), GREEN, 3, 0.45);
  text("Built on the work of", 640, lerp(270, 150, up), { size: 26, color: PALE, align: "center", alpha: fade(t, 0.2) });
  text("xpengtoolkit", 640, lerp(360, 226, up), { size: lerp(92, 66, up), weight: 800, font: SORA, align: "center", alpha: fade(t, 0.4, 0.7) });
  text("github.com/xpengtoolkit/xpengtoolkit", 640, lerp(414, 266, up), { size: 21, font: MONO, color: GREEN, align: "center", alpha: fade(t, 0.9) });
  const a = fade(t, b + 0.3, 0.6);
  panel(290, 330, 700, 150, { r: 20, fill: "#17243d", stroke: GREEN, lw: 3, alpha: a, shadow: true });
  text("xpeng-bridge", 640, 396, { size: 42, weight: 800, font: SORA, align: "center", alpha: a });
  text("github.com/mmornati/xpeng-bridge", 640, 444, { size: 24, font: MONO, color: GREEN, align: "center", alpha: a });
  text("Open source, MIT. Unofficial: not affiliated with XPENG. Voice: elevenlabs.io", 640, 528, { size: 20, color: PALE, align: "center", alpha: fade(t, b + 0.9) });
}

VIDEO.create({
  title: { en: "Your XPENG's data, at home (voice: elevenlabs.io)" },
  kicker: { en: "xpeng-bridge in one minute" },
  langs: ["en"],
  theme: { bg: NIGHT, bg2: "#0d2a2b", panel: "#121c30", panel2: "#17243d", line: "#2a3d5c", ink: "#ffffff", soft: PALE, faint: "#8fa5bf", accent: GREEN, accent2: BLUE, good: GREEN },
  background: sky,
  poster: "see",
  scenes: { question: sQuestion, right: sRight, home: sHome, see: sSee, live: sLive, safe: sSafe, thanks: sThanks },
});
