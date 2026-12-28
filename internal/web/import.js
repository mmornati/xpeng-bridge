'use strict';
const texts = JSON.parse(document.getElementById('texts').textContent);
const t = (key, values = {}) => texts[key].replace(/\{(\w+)\}/g, (_, name) => (document.dir === 'rtl' ? `\u2068${values[name]}\u2069` : values[name])); // a value keeps its own direction
// Thai would count the years from Buddha, and some Arabic use other digits.
const locale = new Intl.Locale(document.documentElement.lang, { calendar: 'gregory', numberingSystem: 'latn' });
const by = id => document.getElementById(id);

const input = by('files');
const drop = by('drop');
const buttons = [by('add'), by('check')].filter(Boolean); // no "add" without a database
const say = lines => { by('status').textContent = [].concat(lines).join('\n'); };

async function send(path, running, failed) {
  if (!input.files.length) {
    say(t('import_choose'));
    return null;
  }
  const form = new FormData();
  for (const f of input.files) form.append('file', f, f.name);
  const before = buttons.map(b => b.disabled);
  for (const e of [input, ...buttons]) e.disabled = true;
  say(t(running));
  try {
    const r = await fetch(path, { method: 'POST', body: form });
    const answer = await r.json();
    if (!r.ok) throw new Error(answer.error);
    return answer;
  } catch (e) {
    say(t(failed, { error: e.message }));
    return null;
  } finally {
    input.disabled = false;
    buttons.forEach((b, i) => { b.disabled = before[i]; });
  }
}

by('add')?.addEventListener('click', async () => {
  const answer = await send('/api/import', 'import_running', 'import_failed');
  if (!answer) return;
  const day = s => new Date(s).toLocaleDateString(locale);
  const lines = [t(answer.points ? 'import_done' : 'import_nothing', {
    from: day(answer.from), to: day(answer.to), added: answer.added, known: answer.known,
    points: answer.points.toLocaleString(locale),
  })];
  if (answer.missing) lines.push(t('import_missing', { list: answer.missing.join(', ') }));
  if (answer.unusable) lines.push(t('import_unusable', { list: answer.unusable.join(', ') }));
  if (answer.skipped) lines.push(t('import_skipped', answer));
  if (lines.length > 1) lines.push(t('import_advise'));
  say(lines);
  by('add').disabled = true; // until other files are chosen: the database shows what it got a little later
});

// Why an import would refuse the files, as the check names it.
const refusals = { time: 'check_time', number: 'check_number', file: 'check_file', odometer: 'check_odometer' };

let found = '';
const about = { Car: by('car'), Software: by('software'), Country: by('country') };

function write() {
  // One line each, and nothing that Markdown or GitHub would turn into something else
  const clean = e => e.value.replace(/[`<>@#|[\]\s]+/g, ' ').trim() || '?';
  by('report').value = Object.entries(about).map(([name, e]) => `- ${name}: ${clean(e)}\n`).join('') + found;
  const title = `Compatibility: ${clean(about.Car)}`;
  by('issue').href = `https://github.com/mmornati/xpeng-bridge/issues/new?template=compatibility.yml&title=${encodeURIComponent(title)}`;
}
for (const e of Object.values(about)) e.addEventListener('input', write);

by('check').addEventListener('click', async () => {
  const answer = await send('/api/check', 'check_running', 'check_failed');
  if (!answer) return;
  const lines = answer.refused.length ? [t('check_refused'), ...answer.refused.map(why => t(refusals[why]))] : [];
  lines.push(t(!answer.working ? 'check_none' : answer.refused.length ? 'check_found' : answer.working === answer.total ? 'check_all' : 'check_part', answer));
  if (answer.skipped && !answer.refused.includes('time')) lines.push(t('check_skipped', answer));
  if (answer.working && answer.missing.length) lines.push(t('check_missing', { list: answer.missing.join(', ') }));
  if (answer.unusable.length) lines.push(t('check_unusable', { list: answer.unusable.join(', ') }));
  say(lines);
  found = answer.report;
  write();
  by('copy-status').textContent = '';
  by('result').hidden = false;
});

by('copy').addEventListener('click', () => {
  // The clipboard API needs HTTPS, which this page does not have on a home network
  by('report').select();
  by('copy-status').textContent = t(document.execCommand('copy') ? 'check_copied' : 'check_copy_failed');
});

// A file dropped beside the frame would otherwise replace the page.
for (const type of ['dragover', 'drop']) document.addEventListener(type, e => e.preventDefault());
drop.addEventListener('dragover', () => drop.classList.add('over'));
drop.addEventListener('dragleave', () => drop.classList.remove('over'));
drop.addEventListener('drop', e => {
  drop.classList.remove('over');
  if (!input.disabled && e.dataTransfer.files.length) input.files = e.dataTransfer.files;
});
// The report is about the files it was made from.
for (const [e, type] of [[input, 'change'], [drop, 'drop']]) {
  e.addEventListener(type, () => {
    if (input.disabled) return;
    say('');
    by('result').hidden = true;
    for (const b of buttons) b.disabled = false;
  });
}
