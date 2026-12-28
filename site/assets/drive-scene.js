// The first screen: the speed of one invented drive as a landscape, with the car on it.
// The pointer, a finger or the slider moves the car. Without them it drives by itself.
{
  const D = window.DRIVE, N = D.speed.length;
  const box = document.getElementById("scene"), cv = box.querySelector("canvas"), g = cv.getContext("2d");
  const slider = document.getElementById("moment"), out = id => document.getElementById(id);
  const still = matchMedia("(prefers-reduced-motion:reduce)").matches;
  const GREEN = "#1fd6a0", BLUE = "#4f8cff", SUN = "#ffd166";
  // The landscape follows the speed without its shortest jolts, so that a car can roll on it.
  const smooth = (v, r) => v.map((_, i) => { let s = 0, n = 0; for (let j = Math.max(0, i - r); j <= Math.min(N - 1, i + r); j++) { s += v[j]; n++; } return s / n; });
  const land = smooth(smooth(D.speed, 7), 5);
  const draw = D.power.map(p => Math.abs(p));
  const at = (v, p) => { const i = Math.max(0, Math.min(N - 1.001, p)), k = Math.floor(i); return v[k] + (v[k + 1] - v[k]) * (i - k); };
  const P = s => new Path2D(s);
  const body = P("M46 300C42 246 66 214 122 202L250 180C322 118 400 88 510 86C620 85 702 116 776 176L868 196C912 206 926 240 924 298C923 322 912 332 890 334L72 334C54 334 48 322 46 300Z");
  const glass = P("M284 182C346 132 414 110 494 108L494 184ZM510 108C596 108 662 130 724 176L712 184L510 184Z");
  let W = 0, H = 0, pos = N * 0.12, held = false, seen = true, last = 0;

  const x = i => i / (N - 1) * W;
  const y = i => H * 0.7 - at(land, i) / 135 * H * 0.36;

  function car(px, py, slope, k, wheel) {
    g.save(); g.translate(px, py); g.rotate(slope); g.scale(-k, k); g.translate(-480, -388);
    const beam = g.createLinearGradient(40, 0, -560, 0);
    beam.addColorStop(0, "rgba(215,232,255,.42)"); beam.addColorStop(1, "rgba(215,232,255,0)");
    g.fillStyle = beam; g.beginPath(); g.moveTo(62, 208); g.lineTo(-560, 120); g.lineTo(-560, 380); g.lineTo(62, 236); g.fill();
    const paint = g.createLinearGradient(0, 86, 0, 334);
    paint.addColorStop(0, "#f2f6fb"); paint.addColorStop(.55, "#b3c4d7"); paint.addColorStop(1, "#5c7089");
    g.fillStyle = paint; g.fill(body); g.fillStyle = "#13233f"; g.fill(glass);
    g.lineCap = "round"; g.lineWidth = 12; g.strokeStyle = "#fff"; g.stroke(P("M62 226C86 214 110 210 142 210"));
    g.strokeStyle = "#ff5964"; g.stroke(P("M866 216C890 218 904 226 912 240"));
    for (const wx of [218, 748]) {
      const disc = (r, c) => { g.fillStyle = c; g.beginPath(); g.arc(wx, 318, r, 0, 7); g.fill(); };
      disc(70, "#101b2e"); disc(42, "#8ea2ba"); g.strokeStyle = "#33455e"; g.lineWidth = 11;
      for (let i = 0; i < 5; i++) { const a = wheel + i * Math.PI / 5; g.beginPath(); g.moveTo(wx - 40 * Math.cos(a), 318 - 40 * Math.sin(a)); g.lineTo(wx + 40 * Math.cos(a), 318 + 40 * Math.sin(a)); g.stroke(); }
    }
    g.restore();
  }

  function paint() {
    if (!W) return;
    g.clearRect(0, 0, W, H);
    const step = Math.max(1, W / N / 2), shape = (f, base) => { g.beginPath(); g.moveTo(0, base); for (let px = 0; px <= W; px += step) g.lineTo(px, f(px / W * (N - 1))); g.lineTo(W, base); };
    // two ranges behind: the same drive, flatter and shifted
    for (const [shift, tall, c] of [[190, .5, "#0f2036"], [70, .72, "#112a40"]]) {
      g.fillStyle = c; shape(i => H * .62 - at(land, (i * .8 + shift) % (N - 1)) / 135 * H * .46 * tall, H); g.fill();
    }
    const ground = g.createLinearGradient(0, H * .2, 0, H);
    ground.addColorStop(0, "#12785f"); ground.addColorStop(.5, "#0c3f3c"); ground.addColorStop(1, "#081020");
    g.fillStyle = ground; shape(y, H); g.fill();
    g.strokeStyle = GREEN; g.lineWidth = 3; g.beginPath(); for (let px = 0; px <= W; px += step) { const i = px / W * (N - 1); px ? g.lineTo(px, y(i)) : g.moveTo(px, y(i)); } g.stroke();
    // power, under the ground: used in blue, charged in yellow
    const low = H - 14, bar = Math.max(1.5, W / N * .7);
    for (let px = 0; px < W; px += bar * 1.4) {
      const i = Math.round(px / W * (N - 1)), h = draw[i] / 200 * H * .24;
      g.fillStyle = D.power[i] < -40 ? SUN : BLUE; g.globalAlpha = i <= pos ? .95 : .32; g.fillRect(px, low - h, bar, h);
    }
    g.globalAlpha = 1;
    const k = Math.max(.13, Math.min(.2, W / 6400)), px = Math.max(500 * k, Math.min(W - 500 * k, x(pos))), i = px / W * (N - 1), d = 260 * k / W * (N - 1);
    g.strokeStyle = "rgba(255,255,255,.55)"; g.lineWidth = 1.5; g.setLineDash([3, 6]); g.beginPath(); g.moveTo(px, y(i) + 6); g.lineTo(px, low); g.stroke(); g.setLineDash([]);
    car(px, (y(i - d) + y(i + d)) / 2 + 2, Math.atan2(y(i + d) - y(i - d), x(2 * d)), k, -pos * 3);
    g.font = "600 14.5px Inter, sans-serif"; g.fillStyle = "#c9d6e8"; g.textAlign = "left"; g.fillText("Power", 14, low - H * .1);
    if (D.power[Math.round(i)] < -40) { g.fillStyle = SUN; g.textAlign = "right"; g.fillText("Fast charge", px - 430 * k, y(i) - 60 * k); }
  }

  function tell() {
    const i = Math.round(Math.min(N - 1, pos)), kw = D.power[i], min = Math.round(i * D.step / 60);
    out("r-time").textContent = Math.floor(min / 60) + " h " + String(min % 60).padStart(2, "0");
    out("r-speed").textContent = D.speed[i]; out("r-soc").textContent = Math.round(D.soc[i]);
    out("r-power").textContent = Math.abs(kw); out("r-power-is").textContent = kw < -40 ? "Charging" : kw < 0 ? "Recovered" : "Power";
    if (!held) slider.value = i;
    slider.setAttribute("aria-valuetext", `${min} minutes, ${D.speed[i]} km/h, ${kw} kW, battery ${Math.round(D.soc[i])} %`);
  }
  function go(p) { pos = Math.max(0, Math.min(N - 1, p)); tell(); paint(); }
  function frame(now) {
    if (seen && !held && !still) { pos += Math.min(.05, (now - last) / 1000) * 11; if (pos > N - 1) pos = 0; tell(); paint(); }
    last = now; requestAnimationFrame(frame);
  }
  const follow = e => { held = true; const r = box.getBoundingClientRect(); go((e.clientX - r.left) / r.width * (N - 1)); slider.value = pos; };
  box.addEventListener("pointermove", follow); box.addEventListener("pointerdown", follow);
  box.addEventListener("pointerleave", () => { held = false; });
  slider.max = N - 1; slider.addEventListener("input", () => { held = true; go(+slider.value); });
  slider.addEventListener("blur", () => { held = false; });
  new ResizeObserver(() => { const r = devicePixelRatio || 1; W = box.clientWidth; H = box.clientHeight; cv.width = W * r; cv.height = H * r; g.setTransform(r, 0, 0, r, 0, 0); paint(); }).observe(box);
  new IntersectionObserver(e => { seen = e[0].isIntersecting; }).observe(box);
  tell(); requestAnimationFrame(frame);
}
