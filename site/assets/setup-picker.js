// "Which setup is yours?": two questions, the five setups of the README.
{
  const SETUPS = {
    "past-no": ["The history only", "1, yours", "not needed", "Exports and history", "Every drive and charge, second by second, in Grafana and CSV."],
    "past-yes": ["The history, and a reminder in Home Assistant", "1, yours", "not needed", "Exports and history, Home Assistant", "Every drive and charge in Grafana and CSV. Home Assistant gets the date of the last automatic export and says when it needs a new login."],
    "live-yes": ["The live car in Home Assistant", "2", "needed", "Live data, Home Assistant", "The entities of the car. No database to run."],
    "live-no": ["The live car, without Home Assistant", "2", "needed", "Live data, Exports and history", "The main live values in Grafana and CSV, and all of them on a page."],
    "both-yes": ["Everything", "2", "needed", "Exports and history, Live data, Home Assistant", "The history from both ways in, and the entities."],
    "both-no": ["The history and the live car", "2", "needed", "Exports and history, Live data", "The history from both ways in, in Grafana and CSV. Every live value on a page."],
  };
  const now = { want: "past", ha: "no" }, put = (id, s) => { document.getElementById(id).textContent = s; };
  const show = () => {
    const s = SETUPS[now.want + "-" + now.ha];
    ["s-name", "s-accounts", "s-cert", "s-parts", "s-get"].forEach((id, i) => put(id, s[i]));
    for (const b of document.querySelectorAll(".pick button")) b.setAttribute("aria-pressed", now[b.dataset.q] === b.dataset.v);
  };
  for (const b of document.querySelectorAll(".pick button")) b.addEventListener("click", () => { now[b.dataset.q] = b.dataset.v; show(); });
  show();
}
