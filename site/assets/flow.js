// The data flows: three switches, one drawing. Wide and narrow screens each have their layout.
{
  const G = "#1fd6a0", B = "#4f8cff", svg = document.getElementById("flow");
  const NODES = {
    export: ["XPENG's website", ["Your main account.", "The export: up to 30 days,", "one row per second."], G],
    live: ["XPENG's servers", ["A second account, and the", "certificate of the app.", "The state of the car, now."], B],
    bridge: ["xpeng-bridge", ["One container. It reads,", "it never commands."], "#fff"],
    db: ["VictoriaMetrics", ["The history,", "kept for good."], "#5b7391"],
    grafana: ["Grafana", ["Three dashboards."], G],
    csv: ["CSV", ["Any period."], G],
    ha: ["Home Assistant", ["Entities over MQTT."], B],
  };
  const WIDE = { size: [1160, 520], at: { export: [0, 30, 280, 160], live: [0, 320, 280, 160], bridge: [440, 170, 280, 150], ha: [880, 20, 280, 100], db: [440, 400, 280, 116], grafana: [880, 290, 280, 96], csv: [880, 420, 280, 96] },
    paths: { export: "M282 110H360V215H434", live: "M282 400H360V275H434", ha: "M722 215H800V70H874", db: "M580 322V394", grafana: "M722 458H800V338H874", csv: "M722 458H874" } };
  const NARROW = { size: [360, 800], at: { export: [0, 0, 172, 190], live: [188, 0, 172, 190], bridge: [50, 262, 260, 124], db: [0, 470, 180, 100], ha: [194, 470, 166, 100], grafana: [0, 670, 172, 104], csv: [188, 670, 172, 104] },
    paths: { export: "M86 192V226H140V256", live: "M274 192V226H220V256", db: "M110 388V464", ha: "M284 388V464", grafana: "M80 572V664", csv: "M150 572V626H270V664" } };
  const SHORT = { export: ["Your main account.", "The export: up to", "30 days, one row", "per second."], live: ["A second account,", "and the app's", "certificate. The", "car, now."], ha: ["Entities", "over MQTT."], bridge: NODES.bridge[1], db: NODES.db[1], grafana: ["Three", "dashboards."], csv: ["Any period."] };
  const on = id => document.getElementById(id).checked;

  // What each choice means, in words. The key is exports, live, Home Assistant.
  const SAY = {
    "000": ["Nothing is on", "Turn on at least the history or the live data.", ""],
    "100": ["The history only", "Your main account is enough: no second account, no certificate. You add the export, by hand or every week, and look at it in Grafana.", "1 account"],
    "101": ["The history, and a reminder", "Home Assistant cannot receive the past. It gets the date of the last automatic export and a sensor that says when it needs a new login. The history stays in Grafana and CSV.", "1 account"],
    "010": ["The live car, on a page", "Without the database and Home Assistant, the live values are only shown on the page of the program. Turn on one of the two to use them.", "2 accounts, certificate"],
    "011": ["The live car in Home Assistant", "The entities of the car, and Home Assistant's own history. VictoriaMetrics can be left out. Turn on the history to keep the main live values there too.", "2 accounts, certificate"],
    "110": ["The history and the live car", "The main live values join the exports in the database. All the live values are on the page of the program.", "2 accounts, certificate"],
    "111": ["Everything", "The past, second by second, and the present, in the database. The car's state in Home Assistant, for your automations.", "2 accounts, certificate"],
  };
  function draw() {
    const e = on("f-export"), l = on("f-live"), h = on("f-ha"), L = svg.parentElement.clientWidth < 760 ? NARROW : WIDE, thin = L === NARROW;
    const lit = { export: e, live: l, bridge: e || l, db: e, grafana: e, csv: e, ha: h && (e || l) };
    const hue = { export: G, live: B, ha: l ? B : G, db: G, grafana: G, csv: G };
    let s = "";
    for (const [k, d] of Object.entries(L.paths)) {
      const o = lit[k] ? 1 : .18;
      s += `<path d="${d}" fill="none" stroke="${hue[k]}" stroke-width="3" opacity="${lit[k] ? .4 : .15}"/>`;
      if (lit[k]) s += `<path class="run" d="${d}" fill="none" stroke="${hue[k]}" stroke-width="7" opacity="${o}"/>`;
      if (lit[k] && ["db", "grafana", "csv"].includes(k) && l) s += `<path class="run" d="${d}" fill="none" stroke="${B}" stroke-width="7" style="animation-delay:-.5s"/>`;
    }
    for (const [k, [x, y, w, hh]] of Object.entries(L.at)) {
      const [name, lines, c] = NODES[k], fs = thin ? 14.5 : 17, tx = x + (thin ? 13 : 20);
      s += `<g opacity="${lit[k] ? 1 : .3}"><rect x="${x + 1.5}" y="${y + 1.5}" width="${w - 3}" height="${hh - 3}" rx="14" fill="${k === "bridge" ? "#17243d" : "#121c30"}" stroke="${lit[k] ? c : "#2a3d5c"}" stroke-width="${k === "bridge" ? 3 : 2}"/>`
        + `<text x="${tx}" y="${y + (thin ? 33 : 40)}" font-family="Sora,sans-serif" font-size="${thin ? 16.5 : 22}" font-weight="700" fill="#fff">${name}</text>`
        + (thin ? SHORT[k] : lines).map((t, i) => `<text x="${tx}" y="${y + (thin ? 60 : 72) + i * (thin ? 21 : 25)}" font-size="${fs}" fill="#c9d6e8">${t}</text>`).join("") + "</g>";
    }
    svg.setAttribute("viewBox", `0 0 ${L.size.join(" ")}`);
    svg.innerHTML = s;
    const [title, text, need] = SAY[[e, l, h].map(Number).join("")];
    document.getElementById("say-title").textContent = title; document.getElementById("say-text").textContent = text;
    document.getElementById("say-need").textContent = need ? "Needs " + need + "." : "";
    svg.setAttribute("aria-label", title + ". " + text);
  }
  for (const i of document.querySelectorAll(".switches input")) i.addEventListener("change", draw);
  let width = 0;
  new ResizeObserver(([r]) => { if (r.contentRect.width !== width) { width = r.contentRect.width; draw(); } }).observe(svg.parentElement);
}
