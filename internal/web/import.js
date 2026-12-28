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
    say(t(answer.points ? 'import_done' : 'import_nothing', {
      from: day(answer.from), to: day(answer.to), added: answer.added, known: answer.known,
      points: answer.points.toLocaleString(document.documentElement.lang),
    }));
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
