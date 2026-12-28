'use strict';
const texts = JSON.parse(document.getElementById('texts').textContent);
const t = (key, values = {}) => texts[key].replace(/\{(\w+)\}/g, (_, name) => values[name]);

const input = document.getElementById('files');
const drop = document.getElementById('drop');
const status = document.getElementById('status');
const say = text => { status.textContent = text; };

async function send(files) {
  if (!files.length || input.disabled) return;
  const form = new FormData();
  for (const f of files) form.append('file', f, f.name);
  input.disabled = true;
  say(t('import_running'));
  try {
    const r = await fetch('/api/import', { method: 'POST', body: form });
    const answer = await r.json();
    if (!r.ok) throw new Error(answer.error);
    const day = s => new Date(s).toLocaleDateString(document.documentElement.lang);
    const done = t(answer.points ? 'import_done' : 'import_nothing', {
      from: day(answer.from), to: day(answer.to), added: answer.added, known: answer.known,
      points: answer.points.toLocaleString(document.documentElement.lang),
    });
    say(answer.missing ? `${done}\n${t('import_missing', { list: answer.missing.join(', ') })}` : done);
  } catch (e) {
    say(t('import_failed', { error: e.message }));
  }
  input.disabled = false;
  input.value = '';
}

input.addEventListener('change', () => send(input.files));
// A file dropped beside the frame would otherwise replace the page.
for (const type of ['dragover', 'drop']) document.addEventListener(type, e => e.preventDefault());
drop.addEventListener('dragover', () => drop.classList.add('over'));
drop.addEventListener('dragleave', () => drop.classList.remove('over'));
drop.addEventListener('drop', e => { drop.classList.remove('over'); send(e.dataTransfer.files); });

// The last 30 days, unless the person chooses others.
const from = document.getElementById('from');
const to = document.getElementById('to');
const isoDay = d => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
to.value = isoDay(new Date());
from.value = isoDay(new Date(Date.now() - 30 * 86400e3));

document.getElementById('download').addEventListener('submit', async e => {
  e.preventDefault();
  const result = document.getElementById('download-status');
  const address = `/api/download?from=${from.value}&to=${to.value}`;
  // Only the start of the answer: the file itself goes straight to the disk.
  const stop = new AbortController();
  try {
    const r = await fetch(address, { signal: stop.signal });
    if (!r.ok) throw new Error((await r.text()).trim());
    result.textContent = '';
    location.href = address;
  } catch (error) {
    result.textContent = error.message;
  }
  stop.abort();
});

const form = document.getElementById('auto');
const cookie = document.getElementById('cookie');
const off = document.getElementById('auto-off');
const sayAuto = text => { document.getElementById('auto-status').textContent = text; };

function showAuto(s) {
  const when = d => new Date(d).toLocaleString(document.documentElement.lang, { dateStyle: 'medium', timeStyle: 'short' });
  const known = d => !d.startsWith('0001'); // the zero time in Go
  const lines = [];
  if (!s.on) lines.push(t('auto_state_off'));
  else if (s.signedOut) lines.push(t('auto_state_signed_out'));
  else if (s.waiting) lines.push(t('auto_state_waiting'));
  else if (known(s.nextAt) && new Date(s.nextAt) > new Date()) lines.push(t('auto_state_next', { next: when(s.nextAt) }));
  else lines.push(t('auto_state_soon'));
  if (known(s.importedAt)) lines.push(t('auto_state_last', { last: when(s.importedAt), points: s.points.toLocaleString(document.documentElement.lang) }));
  if (s.error && !s.signedOut) lines.push(t('auto_state_error', { error: s.error }));
  sayAuto(lines.join('\n'));
  off.hidden = !s.on;
}

async function auto(path, body) {
  for (const b of form.elements) b.disabled = true;
  try {
    const r = await fetch(path, body && { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    const answer = await r.json();
    if (!r.ok) throw new Error(answer.error);
    cookie.value = '';
    showAuto(answer);
  } catch (e) {
    sayAuto(t('auto_failed', { error: e.message }));
  }
  for (const b of form.elements) b.disabled = false;
}

form.addEventListener('submit', e => { e.preventDefault(); auto('/api/export', { cookie: cookie.value }); });
off.addEventListener('click', () => auto('/api/export/off', {}));
auto('/api/export');
