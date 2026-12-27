'use strict';
// XPENG's captcha vendor. The puzzle is solved by the person, in this browser.
const CAPTCHA_SDK = 'https://cstaticdun.126.net/load.min.js';
const GUARDIAN_SDK = 'https://xp-static-eur.oss-eu-central-1.aliyuncs.com/xp-ucenter/staticResource/yidun.js';
const GUARDIAN_APP = 'YD00907311582806';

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
    s.onerror = () => { s.remove(); reject(new Error(`Impossible de charger ${new URL(src).host}. Un bloqueur de publicité ou un DNS filtrant peut en être la cause.`)); };
    document.head.append(s);
  });
}

function slider(captchaId) {
  document.getElementById('captcha').replaceChildren();
  return new Promise((resolve, reject) => {
    initNECaptcha({
      captchaId, element: '#captcha', mode: 'embed', width: '320px', lang: 'fr',
      // By default the vendor follows this page's http, which our policy blocks.
      protocol: 'https',
      // A failed try is not final: the widget offers another puzzle.
      onVerify: (err, data) => { if (!err && data && data.validate) resolve(data.validate); },
      onError: err => reject(new Error(`Captcha : ${(err && err.message) || err}`)),
    }, undefined, err => reject(new Error(`Le puzzle ne s’affiche pas : ${(err && err.message) || err}`)));
  });
}

button.addEventListener('click', async () => {
  button.disabled = true;
  try {
    say('Contact de XPENG…');
    const { captchaId } = await api('/api/start');
    if (captchaId) {
      await load(CAPTCHA_SDK);
      say('Fais glisser la pièce du puzzle.');
      const validate = await slider(captchaId);
      say('Vérification du captcha…');
      await api('/api/slider', { validate });
      await load(GUARDIAN_SDK);
      const guardian = await createNEGuardian({ appId: GUARDIAN_APP, timeout: 20000, protocol: 'https' }).getToken();
      if (!guardian || !guardian.token) throw new Error('Le navigateur n’a pas obtenu le second jeton.');
      say('Connexion…');
      await api('/api/finish', { guardian: guardian.token });
    }
    say('Connecté. Tu peux fermer cette page.');
  } catch (e) {
    say(e.message + (blocked.size ? ` (bloqué par la page : ${[...blocked].join(', ')})` : ''));
    button.disabled = false;
  }
  document.getElementById('captcha').replaceChildren();
});

fetch('/api/status').then(r => r.json()).then(s => {
  say(s.connected
    ? `Session active depuis le ${new Date(s.since).toLocaleString('fr-FR')}. Aucune action nécessaire.`
    : 'La session XPENG a expiré ou n’existe pas encore.');
  button.textContent = s.connected ? 'Se reconnecter quand même' : 'Se connecter';
}).catch(() => say('Le conteneur ne répond pas.'));
