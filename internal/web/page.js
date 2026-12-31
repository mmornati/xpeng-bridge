'use strict';
const texts = JSON.parse(document.getElementById('texts').textContent);
// t gives a text of the page's language, with its {placeholders} filled in.
const t = (key, values = {}) => texts[key].replace(/\{(\w+)\}/g, (_, name) => (document.dir === 'rtl' ? `\u2068${values[name]}\u2069` : values[name])); // a value keeps its own direction
// Thai would count the years from Buddha, and some Arabic use other digits.
const locale = new Intl.Locale(document.documentElement.lang, { calendar: 'gregory', numberingSystem: 'latn' });

// XPENG's captcha vendor. The puzzle is solved by the person, in this browser.
const CAPTCHA_SDK = 'https://cstaticdun.126.net/load.min.js';
const GUARDIAN_SDK = 'https://xp-static-eur.oss-eu-central-1.aliyuncs.com/xp-ucenter/staticResource/yidun.js';
const GUARDIAN_APP = 'YD00907311582806';

// Languages that the vendor calls otherwise, or does not have.
const captchaLang = { nb: 'no', is: 'en' };

const status = document.getElementById('status');
const button = document.getElementById('start');
const blocked = new Set();
document.addEventListener('securitypolicyviolation', e => blocked.add(e.blockedURI.split('?')[0]));
const say = text => { status.textContent = text; };

async function api(path, body) {
  const r = await fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body || {}),
  });
  const answer = await r.json();
  if (!r.ok) throw new Error(answer.error);
  return answer;
}

function load(src) {
  return new Promise((resolve, reject) => {
    if (document.querySelector(`script[src="${src}"]`)) return resolve();
    const s = document.createElement('script');
    s.src = src;
    s.onload = resolve;
    s.onerror = () => { s.remove(); reject(new Error(t('load_failed', { host: new URL(src).host }))); };
    document.head.append(s);
  });
}

function slider(captchaId) {
  document.getElementById('captcha').replaceChildren();
  return new Promise((resolve, reject) => {
    initNECaptcha({
      captchaId, element: '#captcha', mode: 'embed', width: '320px', lang: captchaLang[document.documentElement.lang] || document.documentElement.lang,
      // By default the vendor follows this page's http, which our policy blocks.
      protocol: 'https',
      // A failed try is not final: the widget offers another puzzle.
      onVerify: (err, data) => { if (!err && data && data.validate) resolve(data.validate); },
      onError: err => reject(new Error(t('captcha_error', { error: (err && err.message) || err }))),
    }, undefined, err => reject(new Error(t('captcha_hidden', { error: (err && err.message) || err }))));
  });
}

button.addEventListener('click', async () => {
  button.disabled = true;
  try {
    say(t('contacting'));
    const { captchaId } = await api('/api/start');
    if (captchaId) {
      await load(CAPTCHA_SDK);
      say(t('slide'));
      const validate = await slider(captchaId);
      say(t('checking'));
      await api('/api/slider', { validate });
      await load(GUARDIAN_SDK);
      const guardian = await createNEGuardian({ appId: GUARDIAN_APP, timeout: 20000, protocol: 'https' }).getToken();
      if (!guardian || !guardian.token) throw new Error(t('no_token'));
      say(t('logging_in'));
      await api('/api/finish', { guardian: guardian.token });
    }
    say(t('done'));
  } catch (e) {
    say(e.message + (blocked.size ? ` ${t('blocked', { list: [...blocked].join(', ') })}` : ''));
    button.disabled = false;
  }
  document.getElementById('captcha').replaceChildren();
});

fetch('/api/status').then(r => r.json()).then(s => {
  say(s.connected
    ? t('active_since', { date: new Date(s.since).toLocaleString(locale) })
    : t('no_session'));
  button.textContent = s.connected ? t('log_in_again') : t('log_in');
}).catch(() => say(t('no_answer')));
