import { Outlet, Link, useLocation } from 'react-router-dom';
import { useState, useEffect, useCallback } from 'react';
import { LayoutDashboard, Users, Building, Car, FileText, Settings as SettingsIcon, LogOut, Activity, DollarSign, Menu, X, Calendar, Zap, ChevronDown, ChevronRight, Lock, Database, Mail, Power, KeyRound, BarChart3, Plug, Bell } from 'lucide-react';
import { api } from '../api/client';
import type { LicenseStatus } from '../types';
import { useTranslation } from '../i18n';
import { pollWhileVisible } from '../utils/polling';
import Logo from './Logo';
import ThemeToggle from './ThemeToggle';

interface LayoutProps {
  onLogout: () => void;
}

export default function Layout({ onLogout }: LayoutProps) {
  const location = useLocation();
  const { t, language, setLanguage } = useTranslation();
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  // Seed from the cached tier so the badge shows INSTANTLY on reload, before the
  // network call returns. Then refresh in the background.
  const [license, setLicense] = useState<LicenseStatus | null>(() => {
    try { const c = localStorage.getItem('license_cache'); return c ? JSON.parse(c) as LicenseStatus : null; } catch { return null; }
  });

  const refreshLicense = useCallback(() => {
    api.getLicense().then(s => {
      setLicense(s);
      try { localStorage.setItem('license_cache', JSON.stringify(s)); } catch { /* ignore */ }
    }).catch(() => { /* keep cached value */ });
  }, []);

  // Refresh on mount, on navigation, on a "license-changed" event, on focus, and
  // periodically — so the badge is always present and current.
  useEffect(() => {
    refreshLicense();
    window.addEventListener('license-changed', refreshLicense);
    window.addEventListener('focus', refreshLicense);
    const stopPolling = pollWhileVisible(refreshLicense, 60000);
    return () => {
      window.removeEventListener('license-changed', refreshLicense);
      window.removeEventListener('focus', refreshLicense);
      stopPolling();
    };
  }, [refreshLicense]);

  useEffect(() => { refreshLicense(); }, [location.pathname, refreshLicense]);

  const tierBadge = (() => {
    if (!license) return null;
    const map: Record<string, { label: string; bg: string }> = {
      pro: { label: t('license.tierPro'), bg: '#10b981' },
      custom: { label: t('license.tierCustom'), bg: '#8b5cf6' },
      trial: { label: t('license.tierTrial'), bg: '#f59e0b' },
      free: { label: t('license.tierFree'), bg: '#6b7280' },
    };
    const m = map[license.tier] || map.free;
    const extra = license.tier === 'trial' && license.trial_days_left
      ? ` · ${license.trial_days_left}d` : '';
    return { ...m, label: m.label + extra };
  })();

  // Installed app version for the sidebar footer, e.g. "Version 2.0.0 (Build 1049)".
  const [appVersion, setAppVersion] = useState<string | null>(null);
  useEffect(() => {
    api.getVersion()
      .then(v => { if (v && v.version && v.version !== '0.0.0') setAppVersion(v.label); })
      .catch(() => { /* older backend without /system/version */ });
  }, []);

  const handleLogout = () => {
    const remote = api.isRemoteSession();
    api.logout();
    if (remote) {
      // Also end the mein-zev.ch session and go back to the portal.
      window.location.href = '/__mein-zev/logout';
      return;
    }
    onLogout();
  };

  const navItems = [
    { path: '/', icon: LayoutDashboard, label: t('nav.dashboard') },
    { path: '/buildings', icon: Building, label: t('nav.buildings') },
    { path: '/annual-report', icon: BarChart3, label: t('nav.annualReport') },
    { path: '/users', icon: Users, label: t('nav.users') },
    { path: '/meters', icon: Zap, label: t('nav.meters') },
    { path: '/chargers', icon: Car, label: t('nav.chargers') },
    { path: '/devices', icon: Power, label: t('nav.devices') },
    { path: '/pricing', icon: DollarSign, label: t('nav.pricing') },
    { path: '/billing', icon: FileText, label: t('nav.billing') },
    { path: '/auto-billing', icon: Calendar, label: t('nav.autoBilling') },
  ];

  const settingsNavItems = [
    { path: '/logs', icon: Activity, label: t('nav.logs') },
    { path: '/csv-upload', icon: Database, label: t('nav.csvUpload') },
    { path: '/connections', icon: Plug, label: t('nav.connections') },
    { path: '/email-settings', icon: Mail, label: t('nav.emailSettings') },
    { path: '/push', icon: Bell, label: t('nav.push') },
    { path: '/license', icon: KeyRound, label: t('nav.license') },
    { path: '/settings', icon: Lock, label: t('nav.passwordChange') },
  ];

  const closeMobileMenu = () => setMobileMenuOpen(false);

  return (
    <div className="app-container" style={{ display: 'flex', minHeight: '100vh', position: 'relative' }}>
      {/* Mobile Header */}
      <div className="mobile-header" style={{
        display: 'none',
        position: 'fixed',
        top: 0,
        left: 0,
        right: 0,
        height: '60px',
        backgroundColor: '#08343e',
        color: 'white',
        alignItems: 'center',
        justifyContent: 'space-between',
        padding: '0 20px',
        zIndex: 990, // below dialogs (zIndex 1000+)
        boxShadow: '0 2px 4px rgba(0,0,0,0.1)'
      }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
          <Logo size={50} onDark />
          <h1 style={{ fontSize: '20px', fontWeight: 'bold', margin: 0 }}>{t('login.title')}</h1>
          {tierBadge && (
            <Link
              to="/license"
              onClick={closeMobileMenu}
              style={{
                display: 'inline-flex', alignItems: 'center', justifyContent: 'center',
                padding: '3px 9px', borderRadius: '999px', fontSize: '10px', fontWeight: 700,
                lineHeight: 1, letterSpacing: '0.4px', textTransform: 'uppercase',
                background: tierBadge.bg, color: '#fff', textDecoration: 'none', whiteSpace: 'nowrap',
              }}
            >
              {tierBadge.label}
            </Link>
          )}
        </div>
        <button
          onClick={() => setMobileMenuOpen(!mobileMenuOpen)}
          style={{
            background: 'none',
            border: 'none',
            color: 'white',
            cursor: 'pointer',
            padding: '8px',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center'
          }}
          aria-label={mobileMenuOpen ? 'Close menu' : 'Open menu'}
        >
          {mobileMenuOpen ? <X size={24} /> : <Menu size={24} />}
        </button>
      </div>

      {/* Overlay for mobile menu */}
      {mobileMenuOpen && (
        <div
          className="mobile-overlay"
          onClick={closeMobileMenu}
          style={{
            display: 'none',
            position: 'fixed',
            top: 0,
            left: 0,
            right: 0,
            bottom: 0,
            backgroundColor: 'rgba(0,0,0,0.5)',
            zIndex: 970
          }}
        />
      )}

      {/* Sidebar */}
      <aside className={`sidebar ${mobileMenuOpen ? 'mobile-open' : ''}`} style={{
        position: 'fixed',
        left: 0,
        top: 0,
        bottom: 0,
        width: '250px',
        backgroundColor: '#08343e',
        color: 'white',
        padding: '20px',
        display: 'flex',
        flexDirection: 'column',
        overflowY: 'auto',
        zIndex: 980,
        transition: 'transform 0.3s ease',
        WebkitOverflowScrolling: 'touch'
      }}>
        <div className="desktop-only" style={{ 
          display: 'flex', 
          alignItems: 'center', 
          gap: '12px', 
          marginBottom: '30px' 
        }}>
          <Logo size={60} onDark />
          <div>
            <h1 style={{ fontSize: '19px', fontWeight: 700, margin: 0, lineHeight: 1.2 }}>
              {t('login.title')}
            </h1>
            {tierBadge && (
              <Link
                to="/license"
                onClick={closeMobileMenu}
                title={t('nav.license')}
                style={{
                  display: 'inline-block', marginTop: '6px', padding: '2px 10px',
                  borderRadius: '999px', fontSize: '11px', fontWeight: 700,
                  letterSpacing: '0.4px', textTransform: 'uppercase',
                  background: tierBadge.bg, color: '#fff', textDecoration: 'none',
                }}
              >
                {tierBadge.label}
              </Link>
            )}
          </div>
        </div>

        <nav style={{ flex: 1, overflowY: 'auto', overflowX: 'hidden', marginBottom: '12px' }}>
          {navItems.map(item => {
            const Icon = item.icon;
            const isActive = location.pathname === item.path;
            
            return (
              <Link
                key={item.path}
                to={item.path}
                onClick={closeMobileMenu}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: '12px',
                  padding: '12px 16px',
                  marginBottom: '4px',
                  borderRadius: '8px',
                  backgroundColor: isActive ? '#11586a' : 'transparent',
                  color: 'white',
                  textDecoration: 'none',
                  transition: 'background-color 0.2s'
                }}
                onMouseEnter={(e) => {
                  if (!isActive) e.currentTarget.style.backgroundColor = '#0d4552';
                }}
                onMouseLeave={(e) => {
                  if (!isActive) e.currentTarget.style.backgroundColor = 'transparent';
                }}
              >
                <Icon size={20} />
                <span>{item.label}</span>
              </Link>
            );
          })}

          {/* Settings Dropdown */}
          <div style={{ marginTop: '4px' }}>
            <button
              onClick={() => setSettingsOpen(!settingsOpen)}
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                width: '100%',
                gap: '12px',
                padding: '12px 16px',
                marginBottom: '4px',
                borderRadius: '8px',
                backgroundColor: settingsOpen || ['/logs', '/csv-upload', '/connections', '/email-settings', '/push', '/license', '/settings'].includes(location.pathname) ? '#11586a' : 'transparent',
                color: 'white',
                border: 'none',
                textDecoration: 'none',
                transition: 'background-color 0.2s',
                cursor: 'pointer',
                fontSize: '14px'
              }}
              onMouseEnter={(e) => {
                if (!settingsOpen && !['/logs', '/csv-upload', '/connections', '/email-settings', '/push', '/license', '/settings'].includes(location.pathname)) {
                  e.currentTarget.style.backgroundColor = '#0d4552';
                }
              }}
              onMouseLeave={(e) => {
                if (!settingsOpen && !['/logs', '/csv-upload', '/connections', '/email-settings', '/push', '/license', '/settings'].includes(location.pathname)) {
                  e.currentTarget.style.backgroundColor = 'transparent';
                }
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
                <SettingsIcon size={20} />
                <span>{t('nav.settings')}</span>
              </div>
              {settingsOpen ? <ChevronDown size={16} /> : <ChevronRight size={16} />}
            </button>

            {/* Settings Submenu */}
            {settingsOpen && (
              <div style={{ paddingLeft: '16px', marginBottom: '8px' }}>
                {settingsNavItems.map(item => {
                  const Icon = item.icon;
                  const isActive = location.pathname === item.path;
                  
                  return (
                    <Link
                      key={item.path}
                      to={item.path}
                      onClick={closeMobileMenu}
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        gap: '12px',
                        padding: '10px 16px',
                        marginBottom: '2px',
                        borderRadius: '8px',
                        backgroundColor: isActive ? '#1a6a7d' : 'transparent',
                        color: '#fff',
                        textDecoration: 'none',
                        transition: 'background-color 0.2s',
                        fontSize: '13px'
                      }}
                      onMouseEnter={(e) => {
                        if (!isActive) e.currentTarget.style.backgroundColor = '#11586a';
                      }}
                      onMouseLeave={(e) => {
                        if (!isActive) e.currentTarget.style.backgroundColor = 'transparent';
                      }}
                    >
                      <Icon size={18} />
                      <span>{item.label}</span>
                    </Link>
                  );
                })}
              </div>
            )}
          </div>
        </nav>

        {/* Language switcher and theme toggle */}
        <div style={{ display: 'flex', gap: '8px', marginBottom: '12px', flexShrink: 0 }}>
        <div style={{ 
          flex: 1,
          display: 'flex', 
          gap: '8px', 
          padding: '8px', 
          backgroundColor: '#0d4552',
          borderRadius: '8px',
        }}>
          <button
            onClick={() => setLanguage('en')}
            style={{
              flex: 1,
              padding: '8px',
              backgroundColor: language === 'en' ? 'var(--brand)' : 'transparent',
              color: 'white',
              border: language === 'en' ? '2px solid var(--brand)' : '1px solid #1a6a7d',
              borderRadius: '6px',
              fontSize: '13px',
              fontWeight: '600',
              cursor: 'pointer',
              transition: 'all 0.2s'
            }}
          >
            EN
          </button>
          <button
            onClick={() => setLanguage('de')}
            style={{
              flex: 1,
              padding: '8px',
              backgroundColor: language === 'de' ? 'var(--brand)' : 'transparent',
              color: 'white',
              border: language === 'de' ? '2px solid var(--brand)' : '1px solid #1a6a7d',
              borderRadius: '6px',
              fontSize: '13px',
              fontWeight: '600',
              cursor: 'pointer',
              transition: 'all 0.2s'
            }}
          >
            DE
          </button>
        </div>
        <ThemeToggle onDark size={50} />
        </div>

        <button
          onClick={handleLogout}
          style={{
            display: 'flex',
            alignItems: 'center',
            gap: '12px',
            padding: '12px 16px',
            borderRadius: '8px',
            backgroundColor: 'transparent',
            color: 'white',
            border: '1px solid #11586a',
            width: '100%',
            fontSize: '14px',
            cursor: 'pointer',
            flexShrink: 0
          }}
          onMouseEnter={(e) => e.currentTarget.style.backgroundColor = '#0d4552'}
          onMouseLeave={(e) => e.currentTarget.style.backgroundColor = 'transparent'}
        >
          <LogOut size={20} />
          <span>{t('nav.logout')}</span>
        </button>
        {appVersion && (
          <div
            title={appVersion}
            style={{
              marginTop: '10px',
              textAlign: 'center',
              fontSize: '11px',
              color: 'rgba(255,255,255,0.55)',
              flexShrink: 0,
              letterSpacing: '0.2px'
            }}
          >
            {appVersion}
          </div>
        )}
      </aside>

      <main className="main-content" style={{
        marginLeft: '250px',
        flex: 1,
        padding: '30px',
        backgroundColor: 'var(--bg)',
        minHeight: '100vh',
        width: 'calc(100% - 250px)',
        boxSizing: 'border-box'
      }}>
        <Outlet />
      </main>

      <style>{`
        * {
          box-sizing: border-box;
        }

        .app-container {
          overflow-x: hidden;
        }

        /* Tablet and smaller - Switch to mobile layout earlier */
        @media (max-width: 900px) {
          .mobile-header {
            display: flex !important;
          }

          .mobile-overlay {
            display: block !important;
          }

          .sidebar {
            transform: translateX(-100%) !important;
            top: 60px !important;
            bottom: 0 !important;
            height: calc(100vh - 60px) !important;
            padding: 20px !important;
            overflow-y: auto !important;
            -webkit-overflow-scrolling: touch;
            box-shadow: 2px 0 8px rgba(0,0,0,0.3);
          }

          .sidebar.mobile-open {
            transform: translateX(0) !important;
          }

          .desktop-only {
            display: none !important;
          }

          .main-content {
            margin-left: 0 !important;
            margin-top: 60px !important;
            padding: 20px 15px !important;
            width: 100% !important;
            min-height: calc(100vh - 60px) !important;
          }

          body {
            overflow-x: hidden;
          }
        }

        /* Mobile phones - Further optimizations */
        @media (max-width: 480px) {
          .main-content {
            padding: 15px 10px !important;
          }
          
          .sidebar {
            padding: 15px !important;
          }
        }

        /* Prevent horizontal scroll on all mobile sizes */
        @media (max-width: 900px) {
          html, body {
            overflow-x: hidden;
            width: 100%;
            position: relative;
          }

          .app-container {
            width: 100%;
            overflow-x: hidden;
          }
        }

        /* Smooth scrolling on iOS */
        .sidebar {
          -webkit-overflow-scrolling: touch;
        }

        /* Prevent body scroll when mobile menu is open */
        body.mobile-menu-open {
          overflow: hidden;
        }
      `}</style>
    </div>
  );
}