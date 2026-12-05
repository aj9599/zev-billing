import { useEffect, useState } from 'react';
import { api } from '../api/client';
import { useTranslation } from '../i18n';
import Logo from './Logo';
import ThemeToggle from './ThemeToggle';

interface LoginProps {
  onLogin: () => void;
}

// Brand colours, taken from the logo.
const PETROL = '#0a4c5a';
const ICE = '#92dee4';
const SUN = '#f2b632';

export default function Login({ onLogin }: LoginProps) {
  const { t, language, setLanguage } = useTranslation();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  // Fresh install without an admin account: show the first-time setup instead.
  const [setupMode, setSetupMode] = useState(false);
  const [confirm, setConfirm] = useState('');

  useEffect(() => {
    let alive = true;
    api.setupNeeded().then(needed => {
      if (alive && needed) {
        setSetupMode(true);
        setUsername(u => u || 'admin');
      }
    });
    return () => { alive = false; };
  }, []);

  const handleSetup = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (password.length < 8) { setError(t('firstSetup.tooShort')); return; }
    if (password !== confirm) { setError(t('firstSetup.mismatch')); return; }
    setLoading(true);
    try {
      await api.setup(username.trim(), password);
      onLogin();
    } catch (err) {
      if ((err as { status?: number }).status === 409) {
        // Someone else finished the setup in the meantime: sign in normally.
        setSetupMode(false);
        setPassword('');
        setConfirm('');
        setError(t('firstSetup.alreadyDone'));
      } else {
        setError(t('firstSetup.failed'));
      }
    } finally {
      setLoading(false);
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      await api.login(username, password);
      onLogin();
    } catch (err) {
      setError(t('login.invalidCredentials'));
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="login-wrap">
      {/* Brand panel */}
      <section className="login-brand">
        <div className="login-mark">
          <Logo size={44} onDark />
          <span>{t('login.title')}</span>
        </div>

        <svg className="login-scene" viewBox="0 0 520 300" role="img" aria-label={t('login.sceneLabel')}>
          <circle cx="430" cy="58" r="46" fill={SUN} opacity=".15" />
          <circle cx="430" cy="58" r="30" fill={SUN} />
          <path d="M90 130 L250 44 L410 130 Z" fill="#0b3f4b" />
          <g fill="#1f8ea3" stroke={ICE} strokeWidth="1.5">
            <path d="M128 118 L186 86 L214 86 L156 118 Z" />
            <path d="M166 118 L224 86 L252 86 L194 118 Z" />
            <path d="M262 86 L290 86 L348 118 L320 118 Z" />
            <path d="M300 86 L328 86 L386 118 L358 118 Z" />
          </g>
          <rect x="110" y="130" width="280" height="150" fill="#e8f6f8" />
          <rect x="110" y="130" width="280" height="8" fill="#cde9ee" />
          <g fill={PETROL} opacity=".85">
            <rect x="135" y="158" width="44" height="34" rx="3" />
            <rect x="228" y="158" width="44" height="34" rx="3" />
            <rect x="321" y="158" width="44" height="34" rx="3" />
            <rect x="135" y="214" width="44" height="34" rx="3" />
            <rect x="321" y="214" width="44" height="34" rx="3" />
          </g>
          <g fill={SUN}>
            <rect x="139" y="162" width="16" height="12" rx="2" />
            <rect x="232" y="162" width="16" height="12" rx="2" />
            <rect x="345" y="218" width="16" height="12" rx="2" />
          </g>
          <rect x="232" y="222" width="36" height="58" rx="3" fill={PETROL} />
          <path className="login-flow" d="M250 92 V150 M250 150 H157 M250 150 H343" stroke={SUN} strokeWidth="3" fill="none" opacity=".9" />
          <rect x="400" y="236" width="46" height="44" rx="6" fill="#0b3f4b" />
          <path d="M418 248 l-6 12 h8 l-4 12 l12 -16 h-8 l4 -8z" fill={ICE} />
          <path className="login-flow" d="M390 258 H400" stroke={ICE} strokeWidth="3" />
          <path d="M0 280 H520" stroke="#2a7f90" strokeWidth="2" />
        </svg>

        <div className="login-claim">
          <h2>{t('login.claimTitle')}</h2>
          <p>{t('login.claimText')}</p>
        </div>
        <div className="login-foot">{t('login.poweredBy')}</div>
      </section>

      {/* Form */}
      <section className="login-form">
        <div className="login-lang" role="group" aria-label="Language">
          {(['de', 'en'] as const).map(l => (
            <button key={l} type="button" aria-pressed={language === l} onClick={() => setLanguage(l)}>
              {l.toUpperCase()}
            </button>
          ))}
          <ThemeToggle size={32} />
        </div>

        {setupMode ? (
        <form className="login-box" onSubmit={handleSetup} autoComplete="on">
          <h1>{t('firstSetup.title')}</h1>
          <p className="login-sub">{t('firstSetup.intro')}</p>

          {error && <div className="login-err" role="alert">{error}</div>}

          <label htmlFor="setup-username">{t('login.username')}</label>
          <div className="login-field">
            <input
              id="setup-username"
              name="username"
              type="text"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              required
              maxLength={64}
              autoComplete="username"
              autoCapitalize="off"
              autoCorrect="off"
              spellCheck={false}
            />
          </div>

          <label htmlFor="setup-password">{t('firstSetup.password')}</label>
          <div className="login-field login-pw">
            <input
              id="setup-password"
              name="new-password"
              type={showPassword ? 'text' : 'password'}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
              minLength={8}
              autoComplete="new-password"
              placeholder={t('firstSetup.passwordHint')}
            />
            <button type="button" onClick={() => setShowPassword(s => !s)} aria-controls="setup-password">
              {showPassword ? t('login.hidePassword') : t('login.showPassword')}
            </button>
          </div>

          <label htmlFor="setup-confirm">{t('firstSetup.confirm')}</label>
          <div className="login-field">
            <input
              id="setup-confirm"
              name="confirm-password"
              type={showPassword ? 'text' : 'password'}
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              required
              autoComplete="new-password"
            />
          </div>

          <button className="login-btn" type="submit" disabled={loading}>
            {loading ? t('firstSetup.saving') : t('firstSetup.submit')}
          </button>

          <p className="login-portal">{t('firstSetup.note')}</p>
        </form>
        ) : (
        <form className="login-box" onSubmit={handleSubmit} autoComplete="on">
          <h1>{t('login.signIn')}</h1>
          <p className="login-sub">{t('login.welcome')}</p>

          {error && <div className="login-err" role="alert">{error}</div>}

          <label htmlFor="username">{t('login.username')}</label>
          <div className="login-field">
            <input
              id="username"
              name="username"
              type="text"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              required
              autoComplete="username"
              autoCapitalize="off"
              autoCorrect="off"
              spellCheck={false}
              placeholder={t('login.enterUsername')}
            />
          </div>

          <label htmlFor="password">{t('login.password')}</label>
          <div className="login-field login-pw">
            <input
              id="password"
              name="password"
              type={showPassword ? 'text' : 'password'}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              required
              autoComplete="current-password"
              placeholder={t('login.enterPassword')}
            />
            <button type="button" onClick={() => setShowPassword(s => !s)} aria-controls="password">
              {showPassword ? t('login.hidePassword') : t('login.showPassword')}
            </button>
          </div>

          <button className="login-btn" type="submit" disabled={loading}>
            {loading ? t('login.signingIn') : t('login.signIn')}
          </button>

          {api.isRemoteSession() && (
            <a className="login-btn" href="/__mein-zev/login" style={{ display: 'flex', alignItems: 'center', justifyContent: 'center', textDecoration: 'none', marginTop: 10, background: 'transparent', color: 'var(--brand)', border: '1.5px solid var(--gray-200)' }}>
              {t('login.viaPortal')}
            </a>
          )}

          <p className="login-portal">{t('login.tenantHint')}</p>
        </form>
        )}
      </section>

      <style>{`
        .login-wrap { min-height: 100vh; display: grid; grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr); background: var(--surface); color: var(--ink); }
        .login-brand { background: radial-gradient(120% 90% at 20% 0%, #11697d 0%, ${PETROL} 55%, #073a45 100%); color: #fff;
          padding: 48px clamp(28px, 5vw, 72px); display: flex; flex-direction: column; justify-content: space-between; gap: 24px; overflow: hidden; }
        .login-mark { display: flex; align-items: center; gap: 12px; font-weight: 700; font-size: 18px; }
        .login-scene { width: 100%; max-width: 520px; }
        .login-claim h2 { font-size: clamp(28px, 3vw, 40px); line-height: 1.12; margin: 0 0 12px; max-width: 16ch; text-wrap: balance; }
        .login-claim p { margin: 0; color: #bfe9ee; max-width: 38ch; font-size: 16px; line-height: 1.5; }
        .login-foot { font-size: 13px; color: #8fc6cf; }
        .login-form { position: relative; display: flex; align-items: center; justify-content: center; padding: 40px 24px; }
        .login-box { width: 100%; max-width: 360px; }
        .login-box h1 { font-size: 28px; line-height: 1.15; margin: 0 0 6px; }
        .login-sub { color: var(--ink-2); margin: 0 0 28px; }
        .login-box label { display: block; font-size: 14px; font-weight: 600; margin: 0 0 6px; }
        .login-field { position: relative; margin-bottom: 18px; }
        .login-field input { width: 100%; font: inherit; font-size: 16px; padding: 12px 14px; border: 1.5px solid var(--line); border-radius: 10px;
          background: var(--surface); color: var(--ink); outline: none; min-height: 48px; -webkit-appearance: none; appearance: none; }
        .login-pw input { padding-right: 96px; }
        .login-field input:focus { border-color: var(--brand); box-shadow: 0 0 0 4px rgba(13, 96, 115, 0.12); }
        .login-pw button { position: absolute; right: 6px; top: 6px; height: 36px; min-height: 36px; border: 0; background: none; color: var(--ink-2);
          font-size: 13px; font-weight: 600; padding: 0 10px; border-radius: 8px; cursor: pointer; }
        .login-btn { width: 100%; min-height: 50px; border: 0; border-radius: 10px; background: ${PETROL}; color: #fff; font-size: 16px; font-weight: 700;
          cursor: pointer; transition: background 0.15s; margin-top: 4px; }
        .login-btn:hover:not(:disabled) { background: var(--brand); }
        .login-btn:disabled { background: #6b8f97; cursor: not-allowed; }
        .login-btn:focus-visible, .login-pw button:focus-visible, .login-lang button:focus-visible { outline: 3px solid ${ICE}; outline-offset: 2px; }
        .login-err { margin: 0 0 16px; padding: 10px 12px; border-radius: 10px; background: var(--red-50); color: var(--red-800); font-size: 14px; border: 1px solid var(--red-200); }
        .login-portal { margin: 22px 0 0; padding-top: 18px; border-top: 1px solid var(--line); font-size: 14px; color: var(--ink-2); line-height: 1.5; }
        .login-lang { position: absolute; top: 20px; right: 24px; display: flex; gap: 4px; align-items: center; }
        .login-lang .theme-toggle { margin-left: 4px; }
        .login-lang button { border: 1px solid var(--line); background: var(--surface); border-radius: 8px; font-size: 12px; font-weight: 600; padding: 6px 10px;
          min-height: 32px; color: var(--ink-2); cursor: pointer; }
        .login-lang button[aria-pressed="true"] { color: var(--brand); border-color: var(--brand); }
        @keyframes loginFlow { to { stroke-dashoffset: -24; } }
        .login-flow { stroke-dasharray: 6 6; animation: loginFlow 1.6s linear infinite; }
        @media (prefers-reduced-motion: reduce) { .login-flow { animation: none; } }
        @media (max-width: 820px) {
          .login-wrap { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto 1fr; }
          .login-brand { padding: 20px 22px; }
          .login-scene, .login-claim, .login-foot { display: none; }
          .login-form { padding: 32px 20px; align-items: flex-start; }
          .login-lang { top: 14px; right: 16px; }
        }
      `}</style>
    </div>
  );
}
