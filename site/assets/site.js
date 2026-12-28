// Copy buttons and tabs, on every page.
for (const b of document.querySelectorAll(".copy")) b.addEventListener("click", async () => {
  try { await navigator.clipboard.writeText(b.parentElement.querySelector("pre").innerText.trim()); b.textContent = "Copied"; }
  catch { b.textContent = "Select and copy"; }
  setTimeout(() => { b.textContent = "Copy"; }, 1800);
});
for (const list of document.querySelectorAll("[role=tablist]")) {
  const tabs = [...list.querySelectorAll("[role=tab]")];
  const show = t => tabs.forEach(o => { const on = o === t; o.setAttribute("aria-selected", on); o.tabIndex = on ? 0 : -1; document.getElementById(o.getAttribute("aria-controls")).hidden = !on; });
  tabs.forEach((t, i) => {
    t.addEventListener("click", () => show(t));
    t.addEventListener("keydown", e => { const to = { ArrowRight: 1, ArrowLeft: -1 }[e.key]; if (to) { const n = tabs[(i + to + tabs.length) % tabs.length]; n.focus(); show(n); } });
  });
}
// On a phone the menu scrolls sideways: show where you are.
{ const nav = document.querySelector(".top nav"), here = nav.querySelector("[aria-current]"); if (here) nav.scrollLeft = here.offsetLeft - (nav.clientWidth - here.clientWidth) / 2; }
