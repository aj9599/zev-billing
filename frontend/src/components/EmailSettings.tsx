import { useState, useEffect } from 'react';
import { Mail, Send, Server, Clock, Calendar, Heart, CheckCircle, Shield, FileText } from 'lucide-react';
import { api } from '../api/client';
import { useTranslation } from '../i18n';
import type { EmailAlertSettings, PortalMailStatus } from '../types';

export default function EmailSettings() {
  const { t } = useTranslation();

  const [emailForm, setEmailForm] = useState<EmailAlertSettings>({
    smtp_host: '', smtp_port: 587, smtp_user: '', smtp_password: '',
    smtp_from: '', alert_recipient: '',
    is_enabled: false, rate_limit_minutes: 60,
    health_report_enabled: false, health_report_frequency: 'weekly',
    health_report_day: 1, health_report_hour: 8,
    invoice_email_subject: '', invoice_email_body: '',
    mail_transport: 'own', mail_reply_to: '', meter_offline_minutes: 60,
  });
  const [portalStatus, setPortalStatus] = useState<PortalMailStatus | null>(null);
  const usesPortal = emailForm.mail_transport === 'portal';
  const canTest = usesPortal ? !!portalStatus?.available : !!emailForm.smtp_host;
  const [emailLoading, setEmailLoading] = useState(false);
  const [emailTestLoading, setEmailTestLoading] = useState(false);
  const [emailHealthTestLoading, setEmailHealthTestLoading] = useState(false);
  const [emailMessage, setEmailMessage] = useState('');
  const [emailMessageType, setEmailMessageType] = useState<'success' | 'error'>('success');

  useEffect(() => {
    loadEmailSettings();
  }, []);

  useEffect(() => {
    if (!usesPortal || portalStatus) return;
    api.getPortalMailStatus().then(setPortalStatus).catch(() => setPortalStatus({ paired: true, available: false, error: 'unreachable' }));
  }, [usesPortal, portalStatus]);

  // Server errors arrive as JSON {message} or plain text; show the reason.
  const reason = (err: unknown) => {
    const raw = err instanceof Error ? err.message : '';
    try { return JSON.parse(raw).message || raw; } catch { return raw; }
  };

  const loadEmailSettings = async () => {
    try {
      const data = await api.getEmailAlertSettings();
      setEmailForm({ ...data, mail_transport: data.mail_transport || 'own', mail_reply_to: data.mail_reply_to || '', meter_offline_minutes: data.meter_offline_minutes || 60 });
    } catch {
      // Settings not configured yet, use defaults
    }
  };

  const handleSaveEmailSettings = async () => {
    setEmailLoading(true);
    setEmailMessage('');
    try {
      await api.updateEmailAlertSettings(emailForm);
      setEmailMessage(t('settings.emailSettingsSaved'));
      setEmailMessageType('success');
    } catch {
      setEmailMessage(t('settings.emailSettingsFailed'));
      setEmailMessageType('error');
    } finally {
      setEmailLoading(false);
    }
  };

  const handleTestEmail = async () => {
    setEmailTestLoading(true);
    setEmailMessage('');
    try {
      await api.testEmailAlert();
      setEmailMessage(t('settings.testEmailSuccess'));
      setEmailMessageType('success');
    } catch (err) {
      const why = reason(err);
      setEmailMessage(t('settings.testEmailFailed') + (why ? `: ${why}` : ''));
      setEmailMessageType('error');
    } finally {
      setEmailTestLoading(false);
    }
  };

  const handleTestHealthReport = async () => {
    setEmailHealthTestLoading(true);
    setEmailMessage('');
    try {
      await api.testHealthReport();
      setEmailMessage(t('settings.testHealthReportSuccess'));
      setEmailMessageType('success');
    } catch (err) {
      const why = reason(err);
      setEmailMessage(t('settings.testHealthReportFailed') + (why ? `: ${why}` : ''));
      setEmailMessageType('error');
    } finally {
      setEmailHealthTestLoading(false);
    }
  };

  const dayNames = [
    t('settings.sunday'), t('settings.monday'), t('settings.tuesday'),
    t('settings.wednesday'), t('settings.thursday'), t('settings.friday'), t('settings.saturday')
  ];

  return (
    <div style={{ width: '100%', maxWidth: '100%' }}>
      {/* Header */}
      <div className="app-fade-in" style={{ marginBottom: '24px' }}>
        <h1 className="page-title">
          <Mail size={32} style={{ color: 'var(--brand)' }} />
          {t('emailSettings.title')}
        </h1>
        <p style={{ color: 'var(--gray-500)', fontSize: '15px', margin: 0 }}>{t('emailSettings.subtitle')}</p>
      </div>

      {/* Email Notifications Card */}
      <div className="app-fade-in" style={{
        backgroundColor: 'var(--surface)',
        borderRadius: '14px',
        border: '1px solid var(--gray-200)',
        boxShadow: '0 1px 3px rgba(0,0,0,0.06)',
        overflow: 'hidden',
        animationDelay: '0.05s'
      }}>
        {/* Card Header */}
        <div style={{
          padding: '20px 24px',
          borderBottom: '1px solid var(--gray-100)',
          display: 'flex', alignItems: 'center', gap: '12px'
        }}>
          <div style={{
            width: '40px', height: '40px', borderRadius: '10px',
            background: 'var(--brand)',
            display: 'flex', alignItems: 'center', justifyContent: 'center',
            boxShadow: '0 2px 8px rgba(13, 96, 115, 0.3)', flexShrink: 0
          }}>
            <Mail size={20} color="white" />
          </div>
          <div style={{ flex: 1 }}>
            <h2 style={{ fontSize: '18px', fontWeight: '700', margin: 0, marginBottom: '2px', color: 'var(--gray-800)' }}>
              {t('settings.emailAlerts')}
            </h2>
            <p style={{ fontSize: '13px', color: 'var(--gray-400)', margin: 0 }}>
              {t('settings.emailAlertsDesc')}
            </p>
          </div>
        </div>

        {/* Card Body */}
        <div style={{ padding: '24px' }}>
          {/* Email Status Message */}
          {emailMessage && (
            <div style={{
              padding: '10px 14px', marginBottom: '20px', borderRadius: '8px',
              backgroundColor: emailMessageType === 'success' ? 'rgba(16, 185, 129, 0.08)' : 'rgba(239, 68, 68, 0.08)',
              color: emailMessageType === 'success' ? 'var(--emerald-600)' : 'var(--red-600)',
              border: `1px solid ${emailMessageType === 'success' ? 'rgba(16, 185, 129, 0.2)' : 'rgba(239, 68, 68, 0.2)'}`,
              fontSize: '13px', fontWeight: '600', display: 'flex', alignItems: 'center', gap: '8px'
            }}>
              {emailMessageType === 'success' ? <CheckCircle size={16} /> : <Shield size={16} />}
              {emailMessage}
            </div>
          )}

          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(400px, 100%), 1fr))', gap: '24px' }}>
            {/* Left Column: SMTP Config */}
            <div>
              <h3 style={{ fontSize: '14px', fontWeight: '700', color: 'var(--gray-700)', marginBottom: '16px', display: 'flex', alignItems: 'center', gap: '6px', margin: '0 0 16px 0' }}>
                <Server size={14} /> {t('settings.smtpConfig')}
              </h3>

              {/* Transport: own SMTP or mein-zev.ch */}
              <div role="radiogroup" aria-label={t('settings.mailTransport')} style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '8px', marginBottom: '16px' }}>
                {(['own', 'portal'] as const).map((mode) => {
                  const active = (emailForm.mail_transport || 'own') === mode;
                  return (
                    <button
                      key={mode} type="button" role="radio" aria-checked={active}
                      onClick={() => setEmailForm({ ...emailForm, mail_transport: mode })}
                      style={{
                        textAlign: 'left', padding: '10px 12px', borderRadius: '10px', cursor: 'pointer',
                        border: active ? '2px solid var(--brand)' : '1px solid var(--gray-200)',
                        background: active ? 'var(--brand-soft)' : 'var(--surface)',
                        color: 'var(--gray-800)',
                      }}
                    >
                      <div style={{ fontWeight: 700, fontSize: '13px' }}>
                        {mode === 'own' ? t('settings.mailTransportOwn') : t('settings.mailTransportPortal')}
                      </div>
                      <div style={{ fontSize: '11px', color: 'var(--gray-500)', marginTop: '2px', lineHeight: 1.4 }}>
                        {mode === 'own' ? t('settings.mailTransportOwnDesc') : t('settings.mailTransportPortalDesc')}
                      </div>
                    </button>
                  );
                })}
              </div>

              {usesPortal && (
                <div style={{
                  padding: '10px 12px', borderRadius: '8px', marginBottom: '12px', fontSize: '12px', lineHeight: 1.5,
                  border: '1px solid var(--gray-200)',
                  background: portalStatus?.available ? 'rgba(16, 185, 129, 0.08)' : 'var(--gray-50)',
                  color: portalStatus?.available ? 'var(--emerald-600)' : 'var(--gray-600)',
                }}>
                  {!portalStatus ? t('settings.portalMailChecking')
                    : !portalStatus.paired ? t('settings.portalMailNotPaired')
                    : portalStatus.available ? t('settings.portalMailReady').replace('{from}', portalStatus.from || 'info@mein-zev.ch')
                    : portalStatus.error ? t('settings.portalMailUnreachable')
                    : t('settings.portalMailNotSetUp')}
                </div>
              )}

              {!usesPortal && (<>
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 100px', gap: '12px', marginBottom: '12px' }}>
                <div>
                  <label style={{ display: 'block', marginBottom: '4px', fontWeight: '600', color: 'var(--gray-700)', fontSize: '12px' }}>
                    {t('settings.smtpHost')}
                  </label>
                  <input
                    type="text" value={emailForm.smtp_host}
                    onChange={(e) => setEmailForm({ ...emailForm, smtp_host: e.target.value })}
                    placeholder={t('settings.smtpHostPlaceholder')}
                    style={{ width: '100%', padding: '8px 10px', border: '1px solid var(--gray-200)', borderRadius: '8px', fontSize: '13px', outline: 'none' }}
                  />
                </div>
                <div>
                  <label style={{ display: 'block', marginBottom: '4px', fontWeight: '600', color: 'var(--gray-700)', fontSize: '12px' }}>
                    {t('settings.smtpPort')}
                  </label>
                  <input
                    type="number" value={emailForm.smtp_port}
                    onChange={(e) => setEmailForm({ ...emailForm, smtp_port: parseInt(e.target.value) || 587 })}
                    style={{ width: '100%', padding: '8px 10px', border: '1px solid var(--gray-200)', borderRadius: '8px', fontSize: '13px', outline: 'none' }}
                  />
                </div>
              </div>

              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '12px', marginBottom: '12px' }}>
                <div>
                  <label style={{ display: 'block', marginBottom: '4px', fontWeight: '600', color: 'var(--gray-700)', fontSize: '12px' }}>
                    {t('settings.smtpUser')}
                  </label>
                  <input
                    type="text" value={emailForm.smtp_user}
                    onChange={(e) => setEmailForm({ ...emailForm, smtp_user: e.target.value })}
                    placeholder={t('settings.smtpUserPlaceholder')}
                    style={{ width: '100%', padding: '8px 10px', border: '1px solid var(--gray-200)', borderRadius: '8px', fontSize: '13px', outline: 'none' }}
                  />
                </div>
                <div>
                  <label style={{ display: 'block', marginBottom: '4px', fontWeight: '600', color: 'var(--gray-700)', fontSize: '12px' }}>
                    {t('settings.smtpPassword')}
                  </label>
                  <input
                    type="password" value={emailForm.smtp_password}
                    onChange={(e) => setEmailForm({ ...emailForm, smtp_password: e.target.value })}
                    placeholder={t('settings.smtpPasswordPlaceholder')}
                    style={{ width: '100%', padding: '8px 10px', border: '1px solid var(--gray-200)', borderRadius: '8px', fontSize: '13px', outline: 'none' }}
                  />
                </div>
              </div>

              </>)}

              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '12px', marginBottom: '12px' }}>
                {usesPortal ? (
                <div>
                  <label style={{ display: 'block', marginBottom: '4px', fontWeight: '600', color: 'var(--gray-700)', fontSize: '12px' }}>
                    {t('settings.mailReplyTo')}
                  </label>
                  <input
                    type="email" value={emailForm.mail_reply_to || ''}
                    onChange={(e) => setEmailForm({ ...emailForm, mail_reply_to: e.target.value })}
                    placeholder={t('settings.mailReplyToPlaceholder')}
                    style={{ width: '100%', padding: '8px 10px', border: '1px solid var(--gray-200)', borderRadius: '8px', fontSize: '13px', outline: 'none' }}
                  />
                  <div style={{ marginTop: '4px', fontSize: '11px', color: 'var(--gray-400)', lineHeight: '1.45' }}>
                    {t('settings.mailReplyToHelp')}
                  </div>
                </div>
                ) : (                <div>
                  <label style={{ display: 'block', marginBottom: '4px', fontWeight: '600', color: 'var(--gray-700)', fontSize: '12px' }}>
                    {t('settings.smtpFrom')}
                  </label>
                  <input
                    type="email" value={emailForm.smtp_from}
                    onChange={(e) => setEmailForm({ ...emailForm, smtp_from: e.target.value })}
                    placeholder={t('settings.smtpFromPlaceholder')}
                    style={{ width: '100%', padding: '8px 10px', border: '1px solid var(--gray-200)', borderRadius: '8px', fontSize: '13px', outline: 'none' }}
                  />
                  <div style={{ marginTop: '4px', fontSize: '11px', color: 'var(--gray-400)', lineHeight: '1.45' }}>
                    {t('settings.smtpFromHelp')}
                  </div>
                </div>
                )}
                <div>
                  <label style={{ display: 'block', marginBottom: '4px', fontWeight: '600', color: 'var(--gray-700)', fontSize: '12px' }}>
                    {t('settings.alertRecipient')}
                  </label>
                  <input
                    type="email" value={emailForm.alert_recipient}
                    onChange={(e) => setEmailForm({ ...emailForm, alert_recipient: e.target.value })}
                    placeholder={t('settings.alertRecipientPlaceholder')}
                    style={{ width: '100%', padding: '8px 10px', border: '1px solid var(--gray-200)', borderRadius: '8px', fontSize: '13px', outline: 'none' }}
                  />
                  <div style={{ marginTop: '4px', fontSize: '11px', color: 'var(--gray-400)', lineHeight: '1.45' }}>
                    {t('settings.alertRecipientHelp')}
                  </div>
                </div>
              </div>

              {/* Last sent info */}
              <div style={{ display: 'flex', gap: '16px', marginTop: '16px', fontSize: '12px', color: 'var(--gray-400)' }}>
                <span>{t('settings.lastAlertSent')}: {emailForm.last_alert_sent || t('settings.neverSent')}</span>
                <span>{t('settings.lastHealthReportSent')}: {emailForm.last_health_report_sent || t('settings.neverSent')}</span>
              </div>
            </div>

            {/* Right Column: Alert Config */}
            <div>
              {/* Error Alerts Section */}
              <h3 style={{ fontSize: '14px', fontWeight: '700', color: 'var(--gray-700)', marginBottom: '16px', display: 'flex', alignItems: 'center', gap: '6px', margin: '0 0 16px 0' }}>
                <Send size={14} /> {t('settings.errorAlerts')}
              </h3>

              <div style={{
                padding: '14px 16px', backgroundColor: 'var(--gray-50)', borderRadius: '10px',
                border: '1px solid var(--gray-100)', marginBottom: '16px'
              }}>
                <label style={{ display: 'flex', alignItems: 'center', gap: '10px', cursor: 'pointer' }}>
                  <input
                    type="checkbox" checked={emailForm.is_enabled}
                    onChange={(e) => setEmailForm({ ...emailForm, is_enabled: e.target.checked })}
                    style={{ width: '18px', height: '18px', accentColor: 'var(--brand)', cursor: 'pointer' }}
                  />
                  <div>
                    <div style={{ fontWeight: '600', fontSize: '13px', color: 'var(--gray-800)' }}>{t('settings.enableErrorAlerts')}</div>
                    <div style={{ fontSize: '11px', color: 'var(--gray-500)' }}>{t('settings.enableErrorAlertsDesc')}</div>
                  </div>
                </label>
                <div style={{ marginTop: '12px', display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap' }}>
                  <Clock size={14} color="#6b7280" />
                  <label htmlFor="meter-offline-after" style={{ fontSize: '12px', color: 'var(--gray-500)' }}>{t('settings.meterOfflineAfter')}:</label>
                  <select
                    id="meter-offline-after"
                    value={emailForm.meter_offline_minutes || 60}
                    onChange={(e) => setEmailForm({ ...emailForm, meter_offline_minutes: parseInt(e.target.value) || 60 })}
                    style={{ padding: '4px 8px', border: '1px solid var(--gray-200)', borderRadius: '6px', fontSize: '13px', outline: 'none' }}
                  >
                    {[15, 30, 60, 120, 360, 720, 1440].map((m) => (
                      <option key={m} value={m}>{m < 60 ? `${m} ${t('settings.minutesShort')}` : `${m / 60} ${t('settings.hoursShort')}`}</option>
                    ))}
                  </select>
                  <div style={{ fontSize: '11px', color: 'var(--gray-500)', flexBasis: '100%' }}>{t('settings.meterOfflineAfterDesc')}</div>
                </div>
                {emailForm.is_enabled && (
                  <div style={{ marginTop: '12px', display: 'flex', alignItems: 'center', gap: '8px' }}>
                    <Clock size={14} color="#6b7280" />
                    <label style={{ fontSize: '12px', color: 'var(--gray-500)' }}>{t('settings.rateLimitMinutes')}:</label>
                    <input
                      type="number" value={emailForm.rate_limit_minutes} min={5} max={1440}
                      onChange={(e) => setEmailForm({ ...emailForm, rate_limit_minutes: parseInt(e.target.value) || 60 })}
                      style={{ width: '70px', padding: '4px 8px', border: '1px solid var(--gray-200)', borderRadius: '6px', fontSize: '13px', outline: 'none' }}
                    />
                  </div>
                )}
              </div>

              {/* Health Reports Section */}
              <h3 style={{ fontSize: '14px', fontWeight: '700', color: 'var(--gray-700)', marginBottom: '16px', display: 'flex', alignItems: 'center', gap: '6px', margin: '0 0 16px 0' }}>
                <Heart size={14} /> {t('settings.healthReports')}
              </h3>

              <div style={{
                padding: '14px 16px', backgroundColor: 'var(--gray-50)', borderRadius: '10px',
                border: '1px solid var(--gray-100)', marginBottom: '16px'
              }}>
                <label style={{ display: 'flex', alignItems: 'center', gap: '10px', cursor: 'pointer' }}>
                  <input
                    type="checkbox" checked={emailForm.health_report_enabled}
                    onChange={(e) => setEmailForm({ ...emailForm, health_report_enabled: e.target.checked })}
                    style={{ width: '18px', height: '18px', accentColor: 'var(--brand)', cursor: 'pointer' }}
                  />
                  <div>
                    <div style={{ fontWeight: '600', fontSize: '13px', color: 'var(--gray-800)' }}>{t('settings.enableHealthReports')}</div>
                    <div style={{ fontSize: '11px', color: 'var(--gray-500)' }}>{t('settings.enableHealthReportsDesc')}</div>
                  </div>
                </label>

                {emailForm.health_report_enabled && (
                  <div style={{ marginTop: '12px', display: 'flex', flexDirection: 'column', gap: '10px' }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap' }}>
                      <Calendar size={14} color="#6b7280" />
                      <label style={{ fontSize: '12px', color: 'var(--gray-500)' }}>{t('settings.healthFrequency')}:</label>
                      <select
                        value={emailForm.health_report_frequency}
                        onChange={(e) => setEmailForm({ ...emailForm, health_report_frequency: e.target.value, health_report_day: e.target.value === 'monthly' ? 1 : e.target.value === 'custom' ? 7 : 1 })}
                        style={{ padding: '4px 8px', border: '1px solid var(--gray-200)', borderRadius: '6px', fontSize: '13px', outline: 'none' }}
                      >
                        <option value="weekly">{t('settings.healthFrequencyWeekly')}</option>
                        <option value="monthly">{t('settings.healthFrequencyMonthly')}</option>
                        <option value="custom">{t('settings.healthFrequencyCustom')}</option>
                      </select>
                    </div>

                    <div style={{ display: 'flex', alignItems: 'center', gap: '8px', flexWrap: 'wrap' }}>
                      <label style={{ fontSize: '12px', color: 'var(--gray-500)', marginLeft: '22px' }}>
                        {emailForm.health_report_frequency === 'weekly' ? t('settings.healthDayOfWeek') :
                         emailForm.health_report_frequency === 'monthly' ? t('settings.healthDayOfMonth') :
                         t('settings.healthIntervalDays')}:
                      </label>
                      {emailForm.health_report_frequency === 'weekly' ? (
                        <select
                          value={emailForm.health_report_day}
                          onChange={(e) => setEmailForm({ ...emailForm, health_report_day: parseInt(e.target.value) })}
                          style={{ padding: '4px 8px', border: '1px solid var(--gray-200)', borderRadius: '6px', fontSize: '13px', outline: 'none' }}
                        >
                          {dayNames.map((name, idx) => (
                            <option key={idx} value={idx}>{name}</option>
                          ))}
                        </select>
                      ) : (
                        <input
                          type="number" value={emailForm.health_report_day}
                          min={emailForm.health_report_frequency === 'monthly' ? 1 : 1}
                          max={emailForm.health_report_frequency === 'monthly' ? 28 : 365}
                          onChange={(e) => setEmailForm({ ...emailForm, health_report_day: parseInt(e.target.value) || 1 })}
                          style={{ width: '60px', padding: '4px 8px', border: '1px solid var(--gray-200)', borderRadius: '6px', fontSize: '13px', outline: 'none' }}
                        />
                      )}
                    </div>

                    <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                      <Clock size={14} color="#6b7280" />
                      <label style={{ fontSize: '12px', color: 'var(--gray-500)' }}>{t('settings.healthHour')}:</label>
                      <select
                        value={emailForm.health_report_hour}
                        onChange={(e) => setEmailForm({ ...emailForm, health_report_hour: parseInt(e.target.value) })}
                        style={{ padding: '4px 8px', border: '1px solid var(--gray-200)', borderRadius: '6px', fontSize: '13px', outline: 'none' }}
                      >
                        {Array.from({ length: 24 }, (_, i) => (
                          <option key={i} value={i}>{String(i).padStart(2, '0')}:00</option>
                        ))}
                      </select>
                    </div>
                  </div>
                )}
              </div>
            </div>
          </div>

          {/* Invoice Email Template Section */}
          <div style={{ marginTop: '24px', borderTop: '1px solid var(--gray-100)', paddingTop: '20px' }}>
            <h3 style={{ fontSize: '14px', fontWeight: '700', color: 'var(--gray-700)', marginBottom: '6px', display: 'flex', alignItems: 'center', gap: '6px' }}>
              <FileText size={14} /> {t('settings.invoiceEmail')}
            </h3>
            <p style={{ fontSize: '12px', color: 'var(--gray-400)', margin: '0 0 16px 0', lineHeight: '1.5' }}>
              {t('settings.invoiceEmailDesc')}
            </p>

            <div style={{ marginBottom: '12px' }}>
              <label style={{ display: 'block', marginBottom: '4px', fontWeight: '600', color: 'var(--gray-700)', fontSize: '12px' }}>
                {t('settings.invoiceEmailSubject')}
              </label>
              <input
                type="text" value={emailForm.invoice_email_subject || ''}
                onChange={(e) => setEmailForm({ ...emailForm, invoice_email_subject: e.target.value })}
                placeholder={t('settings.invoiceEmailSubjectPlaceholder')}
                style={{ width: '100%', padding: '8px 10px', border: '1px solid var(--gray-200)', borderRadius: '8px', fontSize: '13px', outline: 'none' }}
              />
            </div>

            <div>
              <label style={{ display: 'block', marginBottom: '4px', fontWeight: '600', color: 'var(--gray-700)', fontSize: '12px' }}>
                {t('settings.invoiceEmailBody')}
              </label>
              <textarea
                value={emailForm.invoice_email_body || ''}
                onChange={(e) => setEmailForm({ ...emailForm, invoice_email_body: e.target.value })}
                placeholder={t('settings.invoiceEmailBodyPlaceholder')}
                rows={8}
                style={{ width: '100%', padding: '10px', border: '1px solid var(--gray-200)', borderRadius: '8px', fontSize: '13px', outline: 'none', fontFamily: 'inherit', resize: 'vertical' }}
              />
              <div style={{ marginTop: '6px', fontSize: '11px', color: 'var(--gray-400)', lineHeight: '1.5' }}>
                {t('settings.invoiceEmailPlaceholders')}
                <code style={{ background: 'var(--gray-100)', padding: '1px 4px', borderRadius: '4px', margin: '0 2px' }}>{'{greeting}'}</code>
                <code style={{ background: 'var(--gray-100)', padding: '1px 4px', borderRadius: '4px', margin: '0 2px' }}>{'{invoice_number}'}</code>
                <code style={{ background: 'var(--gray-100)', padding: '1px 4px', borderRadius: '4px', margin: '0 2px' }}>{'{period_start}'}</code>
                <code style={{ background: 'var(--gray-100)', padding: '1px 4px', borderRadius: '4px', margin: '0 2px' }}>{'{period_end}'}</code>
              </div>
            </div>
          </div>

          {/* Action Buttons */}
          <div style={{ display: 'flex', gap: '10px', marginTop: '20px', flexWrap: 'wrap', borderTop: '1px solid var(--gray-100)', paddingTop: '20px' }}>
            <button
              onClick={handleSaveEmailSettings}
              disabled={emailLoading}
              style={{
                padding: '10px 20px',
                background: 'var(--brand)',
                color: 'white', border: 'none', borderRadius: '8px',
                fontSize: '13px', fontWeight: '700', cursor: emailLoading ? 'not-allowed' : 'pointer',
                opacity: emailLoading ? 0.6 : 1, boxShadow: '0 2px 8px rgba(13, 96, 115, 0.35)',
                transition: 'all 0.2s'
              }}
            >
              {t('settings.saveEmailSettings')}
            </button>
            <button
              onClick={handleTestEmail}
              disabled={emailTestLoading || !canTest}
              style={{
                padding: '10px 20px',
                background: 'var(--surface)', color: 'var(--brand)',
                border: '1px solid var(--brand)', borderRadius: '8px',
                fontSize: '13px', fontWeight: '600', cursor: (emailTestLoading || !canTest) ? 'not-allowed' : 'pointer',
                opacity: (emailTestLoading || !canTest) ? 0.5 : 1,
                display: 'flex', alignItems: 'center', gap: '6px', transition: 'all 0.2s'
              }}
            >
              <Send size={14} />
              {emailTestLoading ? t('settings.testEmailSending') : t('settings.testEmail')}
            </button>
            <button
              onClick={handleTestHealthReport}
              disabled={emailHealthTestLoading || !canTest}
              style={{
                padding: '10px 20px',
                background: 'var(--surface)', color: 'var(--emerald-500)',
                border: '1px solid var(--emerald-500)', borderRadius: '8px',
                fontSize: '13px', fontWeight: '600', cursor: (emailHealthTestLoading || !canTest) ? 'not-allowed' : 'pointer',
                opacity: (emailHealthTestLoading || !canTest) ? 0.5 : 1,
                display: 'flex', alignItems: 'center', gap: '6px', transition: 'all 0.2s'
              }}
            >
              <Heart size={14} />
              {emailHealthTestLoading ? t('settings.testHealthReportSending') : t('settings.testHealthReport')}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
