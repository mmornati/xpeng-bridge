'use strict';
const texts = JSON.parse(document.getElementById('texts').textContent);
const t = (key, values = {}) => texts[key].replace(/\{(\w+)\}/g, (_, name) => (document.dir === 'rtl' ? `\u2068${values[name]}\u2069` : values[name])); // a value keeps its own direction

const form = document.getElementById('setup');
const status = document.getElementById('status');
const certificate = document.getElementById('certificate');
const say = text => { status.textContent = text; };
const modules = [...document.querySelectorAll('[data-module]')];
const on = module => module.querySelector('.switch').checked;

// What a part cannot do without. A saved password need not be typed again.
const needed = ['LOGIN_PASSWORD', 'VM_URL', 'XPENG_EMAIL', 'XPENG_PASSWORD', 'MQTT_URL'].map(name => form.elements[name]);
form.elements.LOGIN_PASSWORD.minLength = 12;

// The first time, the car is most likely in the time zone of this browser.
const zone = form.elements.TZ;
if ('first' in form.dataset && !zone.value && !zone.disabled) {
  zone.value = Intl.DateTimeFormat().resolvedOptions().timeZone || '';
}

function fold() {
  for (const m of modules) m.querySelector('.body').hidden = !on(m);
  for (const e of needed) {
    const module = e.closest('[data-module]');
    e.required = (!module || on(module)) && !(e.type === 'password' && 'set' in e.dataset);
  }
}
for (const m of modules) m.querySelector('.switch').addEventListener('change', fold);
fold();

// What is typed. A password left empty stays as it was saved; a part that is
// turned off forgets everything it had.
async function change() {
  const values = {};
  for (const e of form.querySelectorAll('input[name], select[name]')) {
    if (e.disabled) continue;
    const module = e.closest('[data-module]');
    if (module && !on(module)) values[e.name] = '';
    else if (e.type !== 'password' || e.value) values[e.name] = e.value;
  }
  const files = {};
  if (certificate && on(certificate.closest('[data-module]'))) {
    for (const f of certificate.files) files[f.name] = await f.text();
  }
  return { values, certificate: files };
}

async function post(path) {
  const r = await fetch(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(await change()) });
  const answer = await r.json();
  if (!r.ok) throw new Error(answer.error);
  return answer;
}

for (const button of document.querySelectorAll('[data-test]')) {
  const result = button.parentElement.querySelector('[role=status]');
  button.addEventListener('click', async () => {
    button.disabled = true;
    result.textContent = t('setup_testing');
    try {
      await post(`/api/setup/test/${button.dataset.test}`);
      result.textContent = t('setup_test_ok');
    } catch (e) {
      result.textContent = t('setup_test_failed', { error: e.message });
    }
    button.disabled = false;
  });
}

// The program starts over in the same container, usually within a few seconds.
async function restarted(before) {
  for (let i = 0; i < 40; i++) {
    await new Promise(done => setTimeout(done, 500));
    try {
      const { started } = await (await fetch('/alive')).json();
      if (started !== before) return true;
    } catch { /* not yet */ }
  }
  return false;
}

form.addEventListener('submit', async e => {
  e.preventDefault();
  const button = document.getElementById('save');
  button.disabled = true;
  say(t('setup_saving'));
  try {
    const { started } = await post('/api/setup');
    say(t('setup_restarting'));
    if (await restarted(started)) {
      location.href = '/';
      return;
    }
    say(t('setup_restart_failed'));
  } catch (error) {
    say(t('setup_failed', { error: error.message }));
  }
  button.disabled = false;
});
