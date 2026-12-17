import { BrowserRouter, Routes, Route, Navigate } from 'react-router-dom';
import { useState, useEffect, lazy, Suspense } from 'react';
import { I18nProvider } from './i18n';
import { api } from './api/client';
import Layout from './components/Layout';
import ToastContainer from './components/ToastContainer';

// Page components are code-split so the initial bundle stays small; each route
// loads its own chunk on demand behind the <Suspense> fallback below.
const Login = lazy(() => import('./components/Login'));
const Dashboard = lazy(() => import('./components/Dashboard'));
const Users = lazy(() => import('./components/Users'));
const Buildings = lazy(() => import('./components/Buildings'));
const AnnualReport = lazy(() => import('./components/AnnualReport'));
const Meters = lazy(() => import('./components/Meters'));
const Chargers = lazy(() => import('./components/Chargers'));
const Devices = lazy(() => import('./components/Devices'));
const Billing = lazy(() => import('./components/Billing'));
const AutoBilling = lazy(() => import('./components/AutoBilling'));
const PricingSettings = lazy(() => import('./components/PricingSettings'));
const Settings = lazy(() => import('./components/Settings'));
const EmailSettings = lazy(() => import('./components/EmailSettings'));
const PushSettings = lazy(() => import('./components/PushSettings'));
const Connections = lazy(() => import('./components/Connections'));
const AdminLogs = lazy(() => import('./components/AdminLogs'));
const CSVUpload = lazy(() => import('./components/CSVUpload'));
const License = lazy(() => import('./components/License'));
const TenantPortal = lazy(() => import('./components/TenantPortal'));
const ForcePasswordChange = lazy(() => import('./components/ForcePasswordChange'));

// Lightweight fallback shown while a route chunk is being fetched.
function RouteFallback() {
  return (
    <div style={{
      display: 'flex',
      alignItems: 'center',
      justifyContent: 'center',
      minHeight: '60vh',
      color: '#6c757d',
      fontSize: '15px'
    }}>
      Loading…
    </div>
  );
}

function App() {
  const [isAuthenticated, setIsAuthenticated] = useState<boolean>(
    !!localStorage.getItem('token')
  );
  // True when the logged-in account is still on the default password.
  const [mustChangePassword, setMustChangePassword] = useState<boolean>(
    () => localStorage.getItem('must_change_password') === '1'
  );

  useEffect(() => {
    const token = localStorage.getItem('token');
    setIsAuthenticated(!!token);
  }, []);

  // Stay signed in: ask the browser not to evict this app's storage (where the
  // login lives), renew the login on start and whenever the app comes back to
  // the foreground (phones suspend installed apps instead of closing them).
  useEffect(() => {
    if (window.location.pathname.startsWith('/portal')) return;
    navigator.storage?.persist?.().catch(() => { /* not supported */ });
    if (!isAuthenticated) return;
    api.keepSessionAlive();
    const onVisible = () => { if (document.visibilityState === 'visible') api.keepSessionAlive(); };
    document.addEventListener('visibilitychange', onVisible);
    return () => document.removeEventListener('visibilitychange', onVisible);
  }, [isAuthenticated]);

  // Came in through mein-zev.ch before but the login is gone (expired or
  // cleared by the phone): sign in again through the portal, no typing needed
  // while the portal account is still signed in. An explicit logout clears
  // the marker cookie, so this does not undo it.
  const remoteReentry = !isAuthenticated && !window.location.pathname.startsWith('/portal') && api.isRemoteSession();
  useEffect(() => {
    if (remoteReentry) window.location.replace('/__mein-zev/login');
  }, [remoteReentry]);

  // Tenant self-service portal lives entirely outside the admin auth gate; it
  // manages its own access token ('portal_token').
  if (window.location.pathname.startsWith('/portal')) {
    return (
      <I18nProvider>
        <BrowserRouter>
          <Suspense fallback={<RouteFallback />}>
            <Routes>
              <Route path="/portal" element={<TenantPortal />} />
              <Route path="*" element={<Navigate to="/portal" replace />} />
            </Routes>
          </Suspense>
        </BrowserRouter>
      </I18nProvider>
    );
  }

  if (!isAuthenticated) {
    return (
      <I18nProvider>
        <BrowserRouter>
          <Suspense fallback={<RouteFallback />}>
            <Routes>
              <Route path="/login" element={<Login onLogin={() => { setIsAuthenticated(true); setMustChangePassword(localStorage.getItem('must_change_password') === '1'); }} />} />
              <Route path="*" element={<Navigate to="/login" replace />} />
            </Routes>
          </Suspense>
        </BrowserRouter>
      </I18nProvider>
    );
  }

  // Gate the whole app behind a forced password change while the default
  // credentials are still in use.
  if (mustChangePassword) {
    return (
      <I18nProvider>
        <Suspense fallback={<RouteFallback />}>
          <ForcePasswordChange
            onDone={() => setMustChangePassword(false)}
            onLogout={() => { api.logout(); setMustChangePassword(false); setIsAuthenticated(false); }}
          />
        </Suspense>
      </I18nProvider>
    );
  }

  return (
    <I18nProvider>
      <ToastContainer />
      <BrowserRouter>
        <Suspense fallback={<RouteFallback />}>
          <Routes>
            <Route path="/" element={<Layout onLogout={() => setIsAuthenticated(false)} />}>
              <Route index element={<Dashboard />} />
              <Route path="users" element={<Users />} />
              <Route path="buildings" element={<Buildings />} />
              <Route path="annual-report" element={<AnnualReport />} />
              <Route path="meters" element={<Meters />} />
              <Route path="chargers" element={<Chargers />} />
              <Route path="devices" element={<Devices />} />
              <Route path="billing" element={<Billing />} />
              <Route path="auto-billing" element={<AutoBilling />} />
              <Route path="pricing" element={<PricingSettings />} />
              <Route path="settings" element={<Settings />} />
              <Route path="connections" element={<Connections />} />
              <Route path="email-settings" element={<EmailSettings />} />
              <Route path="push" element={<PushSettings />} />
              <Route path="license" element={<License />} />
              <Route path="logs" element={<AdminLogs />} />
              <Route path="csv-upload" element={<CSVUpload />} />
            </Route>
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </Suspense>
      </BrowserRouter>
    </I18nProvider>
  );
}

export default App;