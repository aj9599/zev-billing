// mein-zev.ch portal (no build step). Firebase Auth is loaded from gstatic.
const FB = 'https://www.gstatic.com/firebasejs/10.14.1/';
const $app = document.getElementById('app');
const $modal = document.getElementById('modal-root');
const LOGO = document.getElementById('logo').innerHTML;

const st = { cfg: null, fb: null, user: null, me: null, devices: [], accounts: null, timer: null, pair: null, sel: null };

const esc = (v) => String(v ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
const kw = (v) => (v == null || isNaN(v)) ? '–' : `${(Math.round(v * 10) / 10).toFixed(1)} kW`;
const chf = (v) => 'CHF ' + Number(v || 0).toLocaleString('de-CH', { minimumFractionDigits: 2, maximumFractionDigits: 2 }).replace(/’/g, ' ');
const initial = (s) => (String(s || '?').trim()[0] || '?').toUpperCase();
const roleLabel = (r) => r === 'installer' ? 'Installateur' : 'Besitzer';

function ago(iso) {
  if (!iso) return 'noch nie';
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 60) return 'gerade eben';
  if (s < 3600) return `vor ${Math.round(s / 60)} Min.`;
  const d = new Date(iso);
  const today = new Date();
  const hm = d.toLocaleTimeString('de-CH', { hour: '2-digit', minute: '2-digit' });
  if (d.toDateString() === today.toDateString()) return `heute ${hm}`;
  if (s < 86400 * 2) return `gestern ${hm}`;
  if (s < 86400 * 14) return `vor ${Math.round(s / 86400)} Tagen`;
  return d.toLocaleDateString('de-CH');
}

const ERR = {
  login_required: 'Bitte melden Sie sich an.',
  email_not_verified: 'Bitte bestätigen Sie zuerst Ihre E-Mail-Adresse.',
  account_disabled: 'Dieses Konto ist gesperrt.',
  code_unknown: 'Dieser Code ist unbekannt oder abgelaufen. Erzeugen Sie in der App einen neuen.',
  too_many_requests: 'Zu viele Versuche. Bitte in ein paar Minuten nochmals.',
  tunnel_failed: 'Der Fernzugang konnte bei Cloudflare nicht eingerichtet werden. Bitte später nochmals versuchen.',
  device_owned_by_someone_else: 'Dieses Gerät ist schon mit einem anderen Konto gekoppelt. Bitte den Installateur fragen.',
  bad_address: 'Die Adresse darf nur Kleinbuchstaben, Ziffern und Bindestriche enthalten.',
  address_taken: 'Diese Adresse ist schon vergeben.',
  bad_email: 'Bitte eine gültige E-Mail-Adresse eingeben.',
  account_exists: 'Für diese E-Mail gibt es schon ein Konto.',
  cannot_demote_self: 'Sie können sich nicht selbst die Installateur-Rolle wegnehmen.',
  cannot_delete: 'Dieses Konto kann nicht entfernt werden.',
  no_tunnel: 'Für dieses Gerät ist noch kein Fernzugang eingerichtet.',
  forbidden: 'Dafür fehlen Ihnen die Rechte.',
  installer_only: 'Nur für Installateure.',
  not_found: 'Nicht gefunden.',
};
const errText = (e) => ERR[e?.code] || e?.message || 'Etwas ist schiefgelaufen.';

// ---------------------------------------------------------------- auth
async function token() {
  if (st.cfg.dev_login) {
    const e = localStorage.getItem('devEmail');
    return e ? `dev:${e}:${localStorage.getItem('devName') || ''}` : null;
  }
  return st.user ? st.user.getIdToken() : null;
}

async function api(path, opts = {}) {
  const t = await token();
  const res = await fetch('/api' + path, {
    method: opts.method || 'GET',
    headers: { 'Content-Type': 'application/json', ...(t ? { Authorization: 'Bearer ' + t } : {}) },
    body: opts.body ? JSON.stringify(opts.body) : undefined,
  });
  let data = null;
  try { data = await res.json(); } catch { /* empty */ }
  if (!res.ok) {
    const err = new Error(data?.error || res.statusText);
    err.code = data?.error;
    err.status = res.status;
    throw err;
  }
  return data;
}

async function loadFirebase() {
  const [{ initializeApp }, auth] = await Promise.all([import(FB + 'firebase-app.js'), import(FB + 'firebase-auth.js')]);
  const app = initializeApp(st.cfg.firebase);
  const a = auth.getAuth(app);
  a.languageCode = 'de';
  st.fb = { auth: a, m: auth };
  return new Promise((resolve) => {
    let first = true;
    auth.onAuthStateChanged(a, (u) => {
      st.user = u;
      if (first) { first = false; resolve(); } else { start(); }
    });
  });
}

async function signOut() {
  if (st.cfg.dev_login) { localStorage.removeItem('devEmail'); localStorage.removeItem('devName'); st.me = null; return start(); }
  await st.fb.m.signOut(st.fb.auth);
}

// ---------------------------------------------------------------- router
function go(path) { history.pushState(null, '', path); route(); }
window.addEventListener('popstate', () => route());
document.addEventListener('click', (e) => {
  const a = e.target.closest('a[data-link]');
  if (a && !e.metaKey && !e.ctrlKey) { e.preventDefault(); go(a.getAttribute('href')); }
});

async function start() {
  clearInterval(st.timer);
  const signedIn = st.cfg.dev_login ? !!localStorage.getItem('devEmail') : !!st.user;
  if (!signedIn) { st.me = null; return renderLogin(); }
  try {
    st.me = await api('/me');
  } catch (e) {
    if (e.code === 'email_not_verified') return renderVerify();
    if (e.code === 'login_required') { st.me = null; return renderLogin(errText(e)); }
    return renderFatal(errText(e));
  }
  route();
}

function route() {
  if (!st.me) return;
  clearInterval(st.timer);
  closeMenus();
  const p = location.pathname;
  const m = p.match(/^\/open\/([^/]+)$/);
  if (m) return openDevice(decodeURIComponent(m[1]), true);
  if (p === '/benutzer' && st.me.role === 'installer') return renderAccounts();
  if (p === '/koppeln') return renderPair();
  if (p !== '/') history.replaceState(null, '', '/');
  return renderDevices();
}

// ---------------------------------------------------------------- layout
function shell(active, inner) {
  const nav = [['/', 'Anlagen', 'devices']];
  if (st.me.role === 'installer') nav.push(['/benutzer', 'Benutzer &amp; Zugriffe', 'accounts']);
  nav.push(['/koppeln', 'Gerät koppeln', 'pair']);
  $app.innerHTML = `
  <header class="top">
    <a class="brandm" href="/" data-link>${LOGO}mein-zev.ch</a>
    <nav class="nav" id="nav">${nav.map(([h, l, k]) => `<a href="${h}" data-link class="${k === active ? 'on' : ''}">${l}</a>`).join('')}</nav>
    <div class="who">
      ${st.me.role === 'installer' ? '<span class="role">Installateur</span>' : ''}
      <button id="userbtn" aria-haspopup="true" aria-label="Konto"><span class="nm">${esc(st.me.name || st.me.email)}</span><span class="av">${esc(initial(st.me.name || st.me.email))}</span></button>
      <div class="usermenu" id="usermenu"><div class="who-mail">${esc(st.me.email)}</div><button id="logout">Abmelden</button></div>
    </div>
    <button class="ham" id="ham" aria-label="Menü">☰</button>
  </header>
  <main class="main">${inner}</main>`;
  document.getElementById('userbtn').onclick = (e) => { e.stopPropagation(); document.getElementById('usermenu').classList.toggle('open'); };
  document.getElementById('logout').onclick = () => signOut();
  document.getElementById('ham').onclick = () => document.getElementById('nav').classList.toggle('open');
}

function closeMenus() {
  document.querySelectorAll('.usermenu.open').forEach((m) => m.classList.remove('open'));
  document.querySelectorAll('.menu-pop').forEach((m) => m.remove());
}
document.addEventListener('click', (e) => { if (!e.target.closest('.menu-pop,.menu,#userbtn')) closeMenus(); });

function renderFatal(msg) {
  $app.innerHTML = `<div class="center"><div class="card panel" style="max-width:420px"><h3>Das hat nicht geklappt</h3><p class="small">${esc(msg)}</p><button class="btn" onclick="location.reload()">Neu laden</button></div></div>`;
}

// ---------------------------------------------------------------- login
const GOOGLE = '<svg width="18" height="18" viewBox="0 0 48 48" aria-hidden="true"><path fill="#FFC107" d="M43.6 20.5H42V20H24v8h11.3C33.7 32.7 29.2 36 24 36c-6.6 0-12-5.4-12-12s5.4-12 12-12c3.1 0 5.8 1.2 7.9 3.1l5.7-5.7C34 6.1 29.3 4 24 4 12.9 4 4 12.9 4 24s8.9 20 20 20 20-8.9 20-20c0-1.3-.1-2.4-.4-3.5z"/><path fill="#FF3D00" d="m6.3 14.7 6.6 4.8C14.7 15.1 19 12 24 12c3.1 0 5.8 1.2 7.9 3.1l5.7-5.7C34 6.1 29.3 4 24 4 16.3 4 9.7 8.3 6.3 14.7z"/><path fill="#4CAF50" d="M24 44c5.2 0 9.9-2 13.4-5.2l-6.2-5.2C29.2 35.1 26.7 36 24 36c-5.2 0-9.6-3.3-11.3-8l-6.5 5C9.5 39.6 16.2 44 24 44z"/><path fill="#1976D2" d="M43.6 20.5H42V20H24v8h11.3c-.8 2.2-2.2 4.2-4.1 5.6l6.2 5.2C37 39.2 44 34 44 24c0-1.3-.1-2.4-.4-3.5z"/></svg>';

const FBERR = {
  'auth/invalid-credential': 'E-Mail oder Passwort stimmt nicht.',
  'auth/wrong-password': 'E-Mail oder Passwort stimmt nicht.',
  'auth/user-not-found': 'E-Mail oder Passwort stimmt nicht.',
  'auth/invalid-email': 'Bitte eine gültige E-Mail-Adresse eingeben.',
  'auth/email-already-in-use': 'Für diese E-Mail gibt es schon ein Konto. Bitte anmelden.',
  'auth/weak-password': 'Das Passwort braucht mindestens 8 Zeichen.',
  'auth/too-many-requests': 'Zu viele Versuche. Bitte später nochmals.',
  'auth/popup-closed-by-user': 'Anmeldung abgebrochen.',
  'auth/network-request-failed': 'Keine Verbindung. Bitte Internet prüfen.',
};

function renderLogin(msg = '', mode = 'in') {
  const dev = st.cfg.dev_login;
  $app.innerHTML = `
  <div class="login">
    <section class="lbrand">
      <div class="brandm">${LOGO}<span>mein-zev.ch<small>Fernzugriff für Ihre ZEV-Anlage</small></span></div>
      <div class="claim">
        <h2>Ihre Anlage. Von überall.</h2>
        <p>Ein Login für alle Ihre ZEV-Abrechnungen. Die Daten bleiben auf Ihrem Gerät im Haus, das Portal öffnet nur den sicheren Weg dorthin.</p>
        <ul class="feat">
          <li><span class="fi">⌂</span><span><b>Alle Anlagen auf einen Blick</b>Status, Solar und Verbrauch jeder Liegenschaft</span></li>
          <li><span class="fi">🔒</span><span><b>Sicher verschlüsselt</b>Kein offener Port im Haus, Zugang nur mit Konto</span></li>
          <li><span class="fi">⇄</span><span><b>Lokal geht immer</b>Im Haus funktioniert die App auch ohne Portal</span></li>
        </ul>
      </div>
      <div class="small foot" style="color:#8fc6cf">© ${new Date().getFullYear()} mein-zev.ch</div>
    </section>
    <section class="lform"><div class="box">
      <h1 style="margin-bottom:6px">${mode === 'up' ? 'Konto erstellen' : 'Willkommen'}</h1>
      <p class="sub" style="margin-bottom:20px">${mode === 'up' ? 'Mit Google oder Ihrer E-Mail-Adresse.' : 'Melden Sie sich an, um Ihre Anlagen zu öffnen.'}</p>
      ${dev ? '' : `<div class="tabs" role="tablist"><button data-mode="in" class="${mode === 'in' ? 'on' : ''}">Anmelden</button><button data-mode="up" class="${mode === 'up' ? 'on' : ''}">Konto erstellen</button></div>`}
      <div id="msg">${msg ? `<div class="err">${esc(msg)}</div>` : ''}</div>
      ${dev ? '<div class="hint" style="margin:0 0 18px"><b>Testmodus:</b> Anmeldung nur mit E-Mail, ohne Passwort.</div>' : `<button class="gbtn" id="google">${GOOGLE}Weiter mit Google</button><div class="or">oder mit E-Mail</div>`}
      <form id="f" novalidate>
        ${mode === 'up' || dev ? '<label for="name">Name</label><input class="inp" id="name" autocomplete="name">' : ''}
        <label for="email">E-Mail</label><input class="inp" id="email" type="email" autocomplete="email" required>
        ${dev ? '' : `<label for="pw">Passwort</label><input class="inp" id="pw" type="password" autocomplete="${mode === 'up' ? 'new-password' : 'current-password'}" required minlength="8">`}
        ${mode === 'in' && !dev ? '<div style="display:flex;justify-content:flex-end;margin:-6px 0 18px"><button type="button" class="linkbtn" id="forgot">Passwort vergessen?</button></div>' : ''}
        <button class="btn lg" type="submit">${mode === 'up' ? 'Konto erstellen' : 'Anmelden'}</button>
      </form>
      <div class="hint"><b>Im Haus?</b> Sie brauchen kein Portal. Öffnen Sie die App direkt über ihre lokale Adresse im Heimnetz, mit Ihrem bisherigen Login.</div>
    </div></section>
  </div>`;
  const show = (t, ok) => { document.getElementById('msg').innerHTML = `<div class="${ok ? 'okmsg' : 'err'}">${esc(t)}</div>`; };
  $app.querySelectorAll('[data-mode]').forEach((b) => (b.onclick = () => renderLogin('', b.dataset.mode)));
  const g = document.getElementById('google');
  if (g) g.onclick = async () => {
    try {
      const p = new st.fb.m.GoogleAuthProvider();
      p.setCustomParameters({ prompt: 'select_account' });
      await st.fb.m.signInWithPopup(st.fb.auth, p);
    } catch (e) {
      if (e.code === 'auth/popup-blocked' || e.code === 'auth/operation-not-supported-in-this-environment') {
        return st.fb.m.signInWithRedirect(st.fb.auth, new st.fb.m.GoogleAuthProvider());
      }
      show(FBERR[e.code] || e.message);
    }
  };
  const forgot = document.getElementById('forgot');
  if (forgot) forgot.onclick = async () => {
    const email = document.getElementById('email').value.trim();
    if (!email) return show('Bitte zuerst Ihre E-Mail-Adresse eingeben.');
    try { await st.fb.m.sendPasswordResetEmail(st.fb.auth, email); } catch { /* do not reveal whether the account exists */ }
    show('Falls es ein Konto gibt, ist eine E-Mail zum Zurücksetzen unterwegs.', true);
  };
  document.getElementById('f').onsubmit = async (e) => {
    e.preventDefault();
    const email = document.getElementById('email').value.trim();
    const name = document.getElementById('name')?.value.trim() || '';
    if (dev) {
      if (!email) return show('Bitte E-Mail eingeben.');
      localStorage.setItem('devEmail', email); localStorage.setItem('devName', name);
      return start();
    }
    const pw = document.getElementById('pw').value;
    const btn = e.submitter; btn.disabled = true;
    try {
      if (mode === 'up') {
        if (pw.length < 8) { btn.disabled = false; return show(FBERR['auth/weak-password']); }
        const cred = await st.fb.m.createUserWithEmailAndPassword(st.fb.auth, email, pw);
        if (name) await st.fb.m.updateProfile(cred.user, { displayName: name });
        await st.fb.m.sendEmailVerification(cred.user, { url: location.origin + '/' });
      } else {
        await st.fb.m.signInWithEmailAndPassword(st.fb.auth, email, pw);
      }
    } catch (err) {
      btn.disabled = false;
      show(FBERR[err.code] || err.message);
    }
  };
}

function renderVerify() {
  $app.innerHTML = `<div class="center"><div class="card panel" style="max-width:440px;padding:28px">
    <div style="display:flex;gap:10px;align-items:center;margin-bottom:12px">${LOGO}<b>mein-zev.ch</b></div>
    <h3 style="font-size:20px">Bitte E-Mail bestätigen</h3>
    <p class="small">Wir haben einen Link an <b>${esc(st.user?.email)}</b> geschickt. Klicken Sie darauf und kommen Sie dann hierher zurück.</p>
    <div id="msg"></div>
    <div style="display:flex;gap:8px;flex-wrap:wrap;margin-top:14px">
      <button class="btn" id="done">Ich habe bestätigt</button>
      <button class="btn ghost" id="again">Link nochmals senden</button>
      <button class="btn ghost" id="out">Abmelden</button>
    </div></div></div>`;
  document.getElementById('done').onclick = async () => { await st.user.reload(); await st.user.getIdToken(true); start(); };
  document.getElementById('again').onclick = async () => {
    try { await st.fb.m.sendEmailVerification(st.user, { url: location.origin + '/' }); document.getElementById('msg').innerHTML = '<div class="okmsg">Link ist unterwegs.</div>'; }
    catch (e) { document.getElementById('msg').innerHTML = `<div class="err">${esc(FBERR[e.code] || e.message)}</div>`; }
  };
  document.getElementById('out').onclick = () => signOut();
}

// ---------------------------------------------------------------- devices
async function renderDevices() {
  shell('devices', '<div class="small">Laden…</div>');
  await refreshDevices();
  st.timer = setInterval(() => { if (!document.querySelector('.menu-pop') && !$modal.innerHTML) refreshDevices(true); }, 30000);
}

async function refreshDevices(quiet) {
  try { st.devices = await api('/devices'); } catch (e) { if (!quiet) shell('devices', `<div class="err">${esc(errText(e))}</div>`); return; }
  if (location.pathname !== '/') return;
  const q = (document.getElementById('q')?.value || '').toLowerCase();
  drawDevices(q);
}

function drawDevices(q = '') {
  const ds = st.devices;
  const online = ds.filter((d) => d.online);
  const sum = (k) => online.reduce((a, d) => a + (Number(d.status?.[k]) || 0), 0);
  const open = ds.reduce((a, d) => a + (Number(d.status?.open_invoices) || 0), 0);
  const openAmt = ds.reduce((a, d) => a + (Number(d.status?.open_amount) || 0), 0);
  const offline = ds.filter((d) => !d.online);
  const list = ds.filter((d) => !q || (d.name + ' ' + d.hostname + ' ' + (d.owner?.name || '') + ' ' + (d.owner?.email || '')).toLowerCase().includes(q));
  const versions = [...new Set(ds.map((d) => d.version).filter(Boolean))];
  const newest = versions.sort((a, b) => b.localeCompare(a, undefined, { numeric: true }))[0];
  const outdated = ds.filter((d) => d.version && newest && d.version !== newest).length;

  shell('devices', `
    <h1>Meine Anlagen</h1>
    <p class="sub">${ds.length === 1 ? '1 Gerät' : `${ds.length} Geräte`} · aktualisiert ${new Date().toLocaleTimeString('de-CH', { hour: '2-digit', minute: '2-digit' })}</p>
    ${ds.length ? `<div class="stats">
      <div class="card stat"><div class="k">Online</div><div class="v" style="color:${offline.length ? 'var(--ink)' : 'var(--ok)'}">${online.length} von ${ds.length}</div><div class="s">${offline.length ? `${offline.length} offline` : 'Alle Geräte erreichbar'}</div></div>
      <div class="card stat"><div class="k">Solar jetzt${ds.length > 1 ? ' (alle)' : ''}</div><div class="v">${kw(sum('solar_kw'))}</div><div class="s">Verbrauch ${kw(sum('consumption_kw'))}</div></div>
      <div class="card stat"><div class="k">Offene Rechnungen</div><div class="v">${open}</div><div class="s">${open ? chf(openAmt) + ' ausstehend' : 'Alles bezahlt'}</div></div>
      <div class="card stat"><div class="k">Versionen</div><div class="v">${esc(newest || '–')}</div><div class="s">${outdated ? `${outdated} Gerät${outdated > 1 ? 'e' : ''} älter` : 'Alle gleich'}</div></div>
    </div>` : ''}
    <div class="bar"><h2>Geräte</h2><div style="display:flex;gap:10px;flex-wrap:wrap">${ds.length > 3 ? `<input class="search" id="q" placeholder="Anlage suchen…" value="${esc(q)}">` : ''}<a class="btn" href="/koppeln" data-link>＋ Gerät koppeln</a></div></div>
    <div class="grid">
      ${list.map(tile).join('')}
      ${!q ? `<a class="add" href="/koppeln" data-link><span class="plus">＋</span><b style="color:var(--ink)">${ds.length ? 'Weiteres Gerät koppeln' : 'Erstes Gerät koppeln'}</b><span class="small">Code aus der App eingeben<br>(Einstellungen › Fernzugriff)</span></a>` : ''}
    </div>`);
  const qi = document.getElementById('q');
  if (qi) { qi.oninput = () => drawDevices(qi.value.toLowerCase()); if (q) { qi.focus(); qi.setSelectionRange(q.length, q.length); } }
  $app.querySelectorAll('[data-open]').forEach((b) => (b.onclick = () => openDevice(b.dataset.open)));
  $app.querySelectorAll('[data-menu]').forEach((b) => (b.onclick = (e) => { e.stopPropagation(); deviceMenu(b); }));
  $app.querySelectorAll('[data-help]').forEach((b) => (b.onclick = () => offlineHelp(st.devices.find((d) => d.id === b.dataset.help))));
}

function tile(d) {
  const s = d.status || {};
  const owner = d.owner ? (d.owner.id === st.me.id ? 'Eigene Anlage' : `Besitzer: ${esc(d.owner.name || d.owner.email)}`) : 'Ohne Besitzer';
  const facts = [];
  if (s.apartments) facts.push(`${s.apartments} Mieter`);
  if (s.meters) facts.push(`${s.meters} Zähler`);
  if (s.chargers) facts.push(`${s.chargers} Ladestation${s.chargers > 1 ? 'en' : ''}`);
  const grid = Number(s.grid_kw);
  let warn = '';
  if (!d.has_tunnel) warn = 'Fernzugang noch nicht eingerichtet';
  else if (d.online && s.tunnel_state && s.tunnel_state !== 'running') warn = 'Tunnel auf dem Gerät nicht aktiv';
  else if (d.online && s.open_invoices) warn = '';
  return `<article class="card dev ${d.online ? '' : 'off'}">
    ${d.can_manage ? `<button class="menu" data-menu="${esc(d.id)}" aria-label="Mehr">⋯</button>` : ''}
    <div class="hd"><div><h3>${esc(d.name)}</h3><div class="loc">${owner}${facts.length ? ' · ' + esc(facts[0]) : ''}</div></div>
      ${d.online ? '<span class="pill ok"><span class="dot"></span>Online</span>' : d.last_seen ? '<span class="pill bad"><span class="dot"></span>Offline</span>' : '<span class="pill grey">Wartet</span>'}</div>
    <div class="flow">
      <div><div class="k">☀ Solar</div><div class="v">${d.online && s.live_ok ? kw(s.solar_kw) : '–'}</div></div>
      <div><div class="k">⌂ Verbrauch</div><div class="v">${d.online && s.live_ok ? kw(s.consumption_kw) : '–'}</div></div>
      <div><div class="k">⇅ Netz</div><div class="v" style="${d.online && s.live_ok && grid < 0 ? 'color:var(--ok)' : ''}">${d.online && s.live_ok ? kw(grid) : '–'}</div></div>
    </div>
    ${warn ? `<div class="warnline">${esc(warn)}</div>` : `<div class="meta">${d.online ? '' : `<span>Letzter Kontakt ${esc(ago(d.last_seen))}</span>`}${d.version ? `<span>v${esc(d.version.replace(/^v/, ''))}</span>` : ''}${facts.slice(1).map((f) => `<span>${esc(f)}</span>`).join('')}${s.open_invoices ? `<span>${s.open_invoices} offene Rechnung${s.open_invoices > 1 ? 'en' : ''}</span>` : ''}</div>`}
    <div class="act">${d.online || !d.last_seen ? `<button class="btn" data-open="${esc(d.id)}" ${d.has_tunnel ? '' : 'disabled'}>App öffnen ↗</button>` : `<button class="btn ghost" data-help="${esc(d.id)}">Was kann ich tun?</button>`}</div>
  </article>`;
}

function deviceMenu(btn) {
  closeMenus();
  const d = st.devices.find((x) => x.id === btn.dataset.menu);
  const pop = document.createElement('div');
  pop.className = 'menu-pop';
  pop.innerHTML = `<button data-a="open">App öffnen</button><button data-a="rename">Umbenennen</button>${st.me.role === 'installer' ? '<button data-a="owner">Besitzer ändern</button>' : ''}<button data-a="unpair" class="red">Entkoppeln</button>`;
  btn.parentElement.appendChild(pop);
  pop.onclick = (e) => {
    const a = e.target.dataset.a; if (!a) return;
    closeMenus();
    if (a === 'open') openDevice(d.id);
    if (a === 'rename') promptModal('Anlage umbenennen', 'Name', d.name, async (v) => { await api(`/devices/${d.id}`, { method: 'PATCH', body: { name: v } }); refreshDevices(); });
    if (a === 'owner') promptModal('Besitzer ändern', 'E-Mail des Besitzers', d.owner?.email || '', async (v) => { await api(`/devices/${d.id}`, { method: 'PATCH', body: { owner_email: v } }); refreshDevices(); }, 'Hat die Person noch kein Konto, wird sie eingeladen: Sie registriert sich mit dieser E-Mail auf mein-zev.ch.');
    if (a === 'unpair') confirmModal('Gerät entkoppeln?', `«${d.name}» ist danach nicht mehr über mein-zev.ch erreichbar, die Adresse ${d.hostname} wird gelöscht. Im Haus läuft die App normal weiter.`, 'Entkoppeln', async () => { await api(`/devices/${d.id}`, { method: 'DELETE' }); refreshDevices(); });
  };
}

function offlineHelp(d) {
  modal(`<h3>«${esc(d.name)}» ist offline</h3>
    <p class="small">Letzter Kontakt: ${esc(ago(d.last_seen))}. Das Portal hört seither nichts mehr vom Gerät.</p>
    <ol class="small" style="padding-left:18px;margin:10px 0 16px">
      <li>Hat das Gerät Strom? Die Lampen am Raspberry Pi sollten leuchten.</li>
      <li>Hat das Haus Internet? Router kurz prüfen.</li>
      <li>Im Haus die App über die lokale Adresse öffnen und unter Einstellungen › Fernzugriff den Status ansehen.</li>
      <li>Hilft nichts: Pi kurz vom Strom nehmen und wieder einstecken.</li>
    </ol>
    <div class="row"><button class="btn" data-close>Schliessen</button></div>`);
}

async function openDevice(id, viaLink) {
  if (viaLink) shell('devices', '<div class="center" style="min-height:50vh"><div class="small">Anlage wird geöffnet…</div></div>');
  const win = viaLink ? null : window.open('', '_blank');
  try {
    const { url } = await api(`/devices/${encodeURIComponent(id)}/open`, { method: 'POST' });
    if (win) { win.opener = null; win.location.href = url; } else location.replace(url);
  } catch (e) {
    if (win) win.close();
    if (viaLink) { history.replaceState(null, '', '/'); await renderDevices(); }
    modal(`<h3>Öffnen nicht möglich</h3><p class="small">${esc(errText(e))}</p><div class="row"><button class="btn" data-close>OK</button></div>`);
  }
}

// ---------------------------------------------------------------- modals
function modal(html) {
  $modal.innerHTML = `<div class="modal-bg"><div class="modal" role="dialog" aria-modal="true">${html}</div></div>`;
  const bg = $modal.firstElementChild;
  bg.onclick = (e) => { if (e.target === bg || e.target.closest('[data-close]')) $modal.innerHTML = ''; };
  const f = bg.querySelector('input,button'); if (f) f.focus();
  return bg;
}
document.addEventListener('keydown', (e) => { if (e.key === 'Escape') { $modal.innerHTML = ''; closeMenus(); } });

function promptModal(title, label, value, onOk, hint = '') {
  const bg = modal(`<h3>${esc(title)}</h3>${hint ? `<p class="small">${esc(hint)}</p>` : ''}<div id="mmsg"></div><form id="mf"><label for="mv">${esc(label)}</label><input class="inp" id="mv" value="${esc(value)}"><div class="row"><button type="button" class="btn ghost" data-close>Abbrechen</button><button class="btn">Speichern</button></div></form>`);
  bg.querySelector('#mv').select();
  bg.querySelector('#mf').onsubmit = async (e) => {
    e.preventDefault();
    try { await onOk(bg.querySelector('#mv').value.trim()); $modal.innerHTML = ''; }
    catch (err) { bg.querySelector('#mmsg').innerHTML = `<div class="err">${esc(errText(err))}</div>`; }
  };
}

function confirmModal(title, text, okLabel, onOk) {
  const bg = modal(`<h3>${esc(title)}</h3><p class="small">${esc(text)}</p><div id="mmsg"></div><div class="row"><button class="btn ghost" data-close>Abbrechen</button><button class="btn danger" id="ok">${esc(okLabel)}</button></div>`);
  bg.querySelector('#ok').onclick = async () => {
    try { await onOk(); $modal.innerHTML = ''; }
    catch (err) { bg.querySelector('#mmsg').innerHTML = `<div class="err">${esc(errText(err))}</div>`; }
  };
}

// ---------------------------------------------------------------- pairing
function slugify(s) {
  return String(s || '').toLowerCase().replace(/ä/g, 'ae').replace(/ö/g, 'oe').replace(/ü/g, 'ue').replace(/ß/g, 'ss')
    .normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 40).replace(/-+$/, '');
}

function renderPair(step = 1, msg = '') {
  const p = st.pair || {};
  const inst = st.me.role === 'installer';
  let left = '';
  if (step === 1) {
    left = `<div class="steps"><div class="on"></div><div></div><div></div></div>
      <div class="stepno">SCHRITT 1 VON 3</div><h3 style="font-size:20px;margin:4px 0 6px">Code eingeben</h3>
      <p class="small" style="margin:0 0 16px">Den Code zeigt die App auf dem Pi unter <b>Einstellungen › Fernzugriff</b> nach «Mit mein-zev.ch koppeln». Er gilt 10 Minuten.</p>
      ${msg ? `<div class="err">${esc(msg)}</div>` : ''}
      <form id="pf"><label for="code">Kopplungscode</label><input class="inp codeinp" id="code" maxlength="8" placeholder="K7Q-4M2" autocomplete="off" autocapitalize="characters" spellcheck="false" value="${esc(p.code || '')}">
      <button class="btn lg">Weiter</button></form>`;
  } else if (step === 2) {
    const dv = p.found.device;
    const ex = p.found.existing;
    left = `<div class="steps"><div class="on"></div><div class="on"></div><div></div></div>
      <div class="stepno">SCHRITT 2 VON 3</div><h3 style="font-size:20px;margin:4px 0 12px">Gerät bestätigen</h3>
      <div class="found"><span class="pi">▣</span><div><b>Gerät gefunden${dv.name ? ': ' + esc(dv.name) : ''}</b><div class="small">${[dv.version && 'Version ' + dv.version, dv.buildings && `${dv.buildings} Gebäude`, dv.apartments && `${dv.apartments} Mieter`, dv.hostname].filter(Boolean).map(esc).join(' · ')}</div></div></div>
      ${msg ? `<div class="err">${esc(msg)}</div>` : ''}
      ${ex ? `<div class="hint" style="margin:0 0 16px">Dieses Gerät war schon als <b>${esc(ex.name)}</b> gekoppelt. ${ex.can_manage ? 'Es wird wieder verbunden, Name und Adresse bleiben.' : 'Es gehört einem anderen Konto. Bitte den Installateur fragen.'}</div>` : ''}
      <form id="cf">
        ${ex ? '' : `<label for="nm">Name im Portal</label><input class="inp" id="nm" value="${esc(p.name ?? dv.name ?? '')}" required>
        <label for="sl">Adresse</label><div class="field-suffix"><input class="inp" id="sl" value="${esc(p.slug ?? slugify(dv.name || dv.hostname))}" autocapitalize="off" spellcheck="false"><span>.${esc(st.cfg.base_domain)}</span></div>
        ${inst ? `<label for="ow">Besitzer:in (E-Mail)</label><input class="inp" id="ow" type="email" placeholder="leer lassen = Sie selbst" value="${esc(p.owner || '')}">` : ''}`}
        <button class="btn lg" ${ex && !ex.can_manage ? 'disabled' : ''}>${ex ? 'Wieder verbinden' : 'Koppeln und Fernzugriff einrichten'}</button>
      </form>
      <div style="margin-top:12px"><button class="linkbtn" id="back">Anderen Code eingeben</button></div>`;
  } else {
    const d = p.device;
    left = `<div class="steps"><div class="on"></div><div class="on"></div><div class="on"></div></div>
      <div class="stepno">SCHRITT 3 VON 3</div><h3 style="font-size:20px;margin:4px 0 6px">Gekoppelt</h3>
      <div class="okmsg"><b>${esc(d.name)}</b> ist jetzt mit Ihrem Konto verbunden.</div>
      <p class="small">Der Pi holt sich die Zugangsdaten in den nächsten Sekunden und startet den Fernzugang. Nach etwa einer Minute ist er unter <b>${esc(d.hostname)}</b> erreichbar und erscheint in der Übersicht als «Online».</p>
      ${d.has_tunnel ? '' : '<div class="warnline" style="margin-bottom:12px">Cloudflare ist im Portal noch nicht eingerichtet, darum gibt es noch keine Adresse. Status und Werte erscheinen trotzdem.</div>'}
      <a class="btn lg" href="/" data-link>Zu meinen Anlagen</a>`;
  }
  shell('pair', `<h1>Gerät koppeln</h1><p class="sub">Verbinden Sie einen ZEV-Pi mit Ihrem Konto. Dauert etwa eine Minute.</p>
    <div class="pair"><div class="card panel" style="padding:26px">${left}</div>
    <div>
      <div class="card explain"><b>So finden Sie den Code</b>
        <ol><li>Im Haus die ZEV-App öffnen (lokale Adresse).</li><li>Einstellungen › Fernzugriff › «Mit mein-zev.ch koppeln».</li><li>Den angezeigten Code hier eingeben.</li></ol>
        <div class="mock-code" aria-hidden="true">K7Q-4M2</div><div class="small" style="text-align:center">Beispiel</div>
      </div>
      <div class="card explain" style="margin-top:16px"><b>Was beim Koppeln passiert</b>
        <ol><li>Das Portal richtet eine eigene, verschlüsselte Adresse für den Pi ein.</li><li>Der Pi verbindet sich von innen nach aussen. Im Router muss nichts geöffnet werden.</li><li>Von aussen kommt nur rein, wer hier angemeldet ist und das Gerät öffnen darf.</li><li>Im Haus funktioniert die App weiter wie bisher, auch ohne Internet.</li></ol>
      </div>
    </div></div>`);
  const pf = document.getElementById('pf');
  if (pf) {
    const ci = document.getElementById('code'); ci.focus();
    ci.oninput = () => { let v = ci.value.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 6); ci.value = v.length > 3 ? v.slice(0, 3) + '-' + v.slice(3) : v; };
    pf.onsubmit = async (e) => {
      e.preventDefault();
      const code = ci.value.trim();
      if (code.replace('-', '').length !== 6) return renderPair(1, 'Der Code hat 6 Zeichen, z. B. K7Q-4M2.');
      try { st.pair = { code, found: await api('/pair/lookup', { method: 'POST', body: { code } }) }; renderPair(2); }
      catch (err) { st.pair = { code }; renderPair(1, errText(err)); }
    };
  }
  const cf = document.getElementById('cf');
  if (cf) {
    const nm = document.getElementById('nm'), sl = document.getElementById('sl');
    let touched = false;
    if (nm && sl) { nm.oninput = () => { if (!touched) sl.value = slugify(nm.value); }; sl.oninput = () => { touched = true; }; }
    document.getElementById('back').onclick = () => { st.pair = null; renderPair(1); };
    cf.onsubmit = async (e) => {
      e.preventDefault();
      const btn = e.submitter; btn.disabled = true; btn.textContent = 'Wird eingerichtet…';
      Object.assign(st.pair, { name: nm?.value.trim(), slug: sl?.value.trim(), owner: document.getElementById('ow')?.value.trim() });
      try {
        const d = await api('/pair/claim', { method: 'POST', body: { code: st.pair.code, name: st.pair.name || '', slug: st.pair.slug || '', owner_email: st.pair.owner || '' } });
        st.pair = { device: d };
        renderPair(3);
      } catch (err) { renderPair(2, errText(err)); }
    };
  }
}

// ---------------------------------------------------------------- accounts
async function renderAccounts() {
  shell('accounts', '<div class="small">Laden…</div>');
  try {
    [st.accounts, st.devices] = await Promise.all([api('/accounts'), api('/devices')]);
  } catch (e) { return shell('accounts', `<div class="err">${esc(errText(e))}</div>`); }
  if (!st.sel || (st.sel !== 'new' && !st.accounts.find((a) => a.id === st.sel))) st.sel = st.accounts.find((a) => a.id !== st.me.id)?.id || st.me.id;
  drawAccounts();
}

function drawAccounts(msg = '') {
  const devName = Object.fromEntries(st.devices.map((d) => [d.id, d.name]));
  const ownerOf = Object.fromEntries(st.devices.map((d) => [d.id, d.owner?.id]));
  const rows = st.accounts.map((a) => `<tr data-id="${a.id}" class="${st.sel === a.id ? 'sel' : ''}">
    <td><div class="uc"><span class="av" style="${a.pending ? 'background:#eef2f3;color:var(--ink2)' : ''}">${a.pending ? '?' : esc(initial(a.name || a.email))}</span><span>${esc(a.name || a.email)}<small>${a.pending ? 'Einladung offen' : esc(a.name ? a.email : '')}</small></span></div></td>
    <td><span class="pill ${a.role === 'installer' ? 'warn' : 'grey'}">${roleLabel(a.role)}</span></td>
    <td><div class="chips">${a.role === 'installer' ? '<span class="chip all">Alle Anlagen</span>' : a.device_ids.length ? a.device_ids.map((id) => `<span class="chip">${esc(devName[id] || id)}</span>`).join('') : '<span class="small">keine</span>'}</div></td>
    <td class="small">${a.pending ? '–' : esc(a.id === st.me.id ? 'jetzt' : ago(a.last_seen))}</td></tr>`).join('');

  const isNew = st.sel === 'new';
  const a = isNew ? { role: 'owner', device_ids: [], email: '', name: '' } : st.accounts.find((x) => x.id === st.sel);
  const self = a.id === st.me.id;
  const role = st.editRole || a.role;
  const devChecks = st.devices.length ? st.devices.map((d) => {
    const owns = ownerOf[d.id] === a.id && !isNew;
    const on = owns || a.device_ids.includes(d.id);
    return `<label class="chk ${on ? 'on' : ''} ${owns ? 'disabled' : ''}"><input type="checkbox" value="${esc(d.id)}" ${on ? 'checked' : ''} ${owns || role === 'installer' ? 'disabled' : ''}>${esc(d.name)}<span class="r">${owns ? 'Besitzer' : esc(d.owner?.name || d.owner?.email || '')}</span></label>`;
  }).join('') : '<p class="small">Noch keine Geräte gekoppelt.</p>';

  shell('accounts', `
    <div class="bar" style="margin-bottom:22px"><div><h1>Benutzer &amp; Zugriffe</h1><p class="sub" style="margin:0">Wer darf welche Anlage aus der Ferne öffnen.</p></div><button class="btn" id="invite">＋ Person einladen</button></div>
    <div class="two">
      <div class="card tablewrap"><table><thead><tr><th>Person</th><th>Rolle</th><th>Anlagen</th><th>Zuletzt</th></tr></thead><tbody>${rows}</tbody></table></div>
      <div class="card panel">
        <h3>${isNew ? 'Person einladen' : esc(a.name || a.email) + (self ? ' (Sie)' : '')}</h3>
        <p class="small" style="margin:0 0 14px">${isNew ? 'Die Person registriert sich danach auf mein-zev.ch mit genau dieser E-Mail-Adresse (oder mit Google).' : a.pending ? 'Einladung offen: Die Person hat sich noch nicht registriert.' : esc(a.email) + ' · seit ' + new Date(a.created_at).toLocaleDateString('de-CH')}</p>
        ${msg}
        <form id="af">
          ${isNew ? '<label for="ae">E-Mail</label><input class="inp" id="ae" type="email" required>' : ''}
          <label for="an">Name</label><input class="inp" id="an" value="${esc(a.name)}">
          <label>Rolle</label>
          <div class="seg" role="radiogroup"><button type="button" data-role="installer" class="${role === 'installer' ? 'on' : ''}" ${self ? 'disabled' : ''}>Installateur</button><button type="button" data-role="owner" class="${role === 'owner' ? 'on' : ''}" ${self ? 'disabled' : ''}>Besitzer</button></div>
          <label>Darf diese Anlagen öffnen</label>
          ${role === 'installer' ? '<p class="small" style="margin:0 0 12px">Installateure sehen und öffnen alle Anlagen.</p>' : devChecks}
          <p class="small" style="margin:10px 0 16px">In der Anlage ist die Person dann als Administrator angemeldet, wie mit einem lokalen Login.</p>
          <div style="display:flex;gap:8px"><button class="btn" style="flex:1">${isNew ? 'Einladen' : 'Speichern'}</button>${!isNew && !self ? '<button type="button" class="btn danger" id="del">Zugang entziehen</button>' : ''}</div>
        </form>
      </div>
    </div>`);
  $app.querySelectorAll('tbody tr').forEach((tr) => (tr.onclick = () => { st.sel = Number(tr.dataset.id); st.editRole = null; drawAccounts(); }));
  document.getElementById('invite').onclick = () => { st.sel = 'new'; st.editRole = null; drawAccounts(); document.getElementById('ae').focus(); };
  $app.querySelectorAll('[data-role]').forEach((b) => (b.onclick = () => { st.editRole = b.dataset.role; keepForm(); }));
  $app.querySelectorAll('.chk input').forEach((c) => (c.onchange = () => c.closest('.chk').classList.toggle('on', c.checked)));
  const del = document.getElementById('del');
  if (del) del.onclick = () => confirmModal('Zugang entziehen?', `${a.name || a.email} kann danach keine Anlage mehr über mein-zev.ch öffnen. Eigene Geräte bleiben ohne Besitzer bestehen.`, 'Entziehen', async () => {
    await api(`/accounts/${a.id}`, { method: 'DELETE' }); st.sel = null; await renderAccounts();
  });
  document.getElementById('af').onsubmit = async (e) => {
    e.preventDefault();
    const body = { name: document.getElementById('an').value.trim(), role, device_ids: [...$app.querySelectorAll('.chk input:checked:not(:disabled)')].map((c) => c.value) };
    try {
      if (isNew) {
        body.email = document.getElementById('ae').value.trim();
        const acc = await api('/accounts', { method: 'POST', body });
        st.sel = acc.id;
      } else {
        await api(`/accounts/${a.id}`, { method: 'PUT', body });
      }
      st.editRole = null;
      st.accounts = await api('/accounts');
      drawAccounts(`<div class="okmsg">${isNew ? 'Eingeladen. Sagen Sie der Person, dass sie sich auf mein-zev.ch registrieren soll.' : 'Gespeichert.'}</div>`);
    } catch (err) { drawAccounts(`<div class="err">${esc(errText(err))}</div>`); }
  };

  function keepForm() {
    const keep = { an: document.getElementById('an')?.value, ae: document.getElementById('ae')?.value };
    drawAccounts();
    if (keep.an != null) document.getElementById('an').value = keep.an;
    if (keep.ae != null && document.getElementById('ae')) document.getElementById('ae').value = keep.ae;
  }
}

// ---------------------------------------------------------------- boot
(async function boot() {
  try {
    st.cfg = await (await fetch('/api/config')).json();
    if (!st.cfg.dev_login) await loadFirebase();
    await start();
  } catch (e) {
    renderFatal('Das Portal konnte nicht geladen werden. ' + (e.message || ''));
  }
})();
