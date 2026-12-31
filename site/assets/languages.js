// The car's card in each language, with the texts of the program itself: pages.yaml copies
// internal/i18n to site/i18n.
{
  const card = document.getElementById("car-card"), buttons = [...document.querySelectorAll(".langs button")];
  let last;
  const show = async code => {
    last = code;
    let t;
    try { const r = await fetch(`i18n/${code}.json`); if (!r.ok) return; t = await r.json(); } catch { return; }
    if (last !== code) return; // another one was chosen meanwhile
    for (const e of card.querySelectorAll("[data-t]")) { const [part, ...key] = e.dataset.t.split("."); e.textContent = t[part][key.join(".")]; }
    document.getElementById("card-name").textContent = t.name;
    card.lang = code; card.dir = t.page.dir;
    for (const b of buttons) b.setAttribute("aria-pressed", b.dataset.lang === code);
  };
  for (const b of buttons) b.addEventListener("click", () => show(b.dataset.lang));
  const mine = navigator.languages.map(l => l.slice(0, 2).replace("no", "nb")).find(l => buttons.some(b => b.dataset.lang === l));
  show(mine || "en");
}
