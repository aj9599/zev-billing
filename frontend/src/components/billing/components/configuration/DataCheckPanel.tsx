import type { CSSProperties } from 'react';
import { AlertTriangle, ShieldCheck, Info, RefreshCw, Loader2 } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import type { DataCheckIssue, DataCheckResult } from '../../../../types';

interface DataCheckPanelProps {
  loading: boolean;
  result?: DataCheckResult;
  error?: string;
  acknowledged: boolean;
  onAcknowledge: (value: boolean) => void;
  onRecheck: () => void;
}

// Shows the result of the data check before invoices are created. Warnings
// must be confirmed with the checkbox before the generate button unlocks;
// notes (info) are only shown.
export default function DataCheckPanel({
  loading,
  result,
  error,
  acknowledged,
  onAcknowledge,
  onRecheck
}: DataCheckPanelProps) {
  const { t } = useTranslation();

  const issueText = (issue: DataCheckIssue): string => {
    const key = `dataCheck.code.${issue.code}`;
    let text = t(key);
    if (text === key) return issue.message;
    for (const [name, value] of Object.entries(issue.params || {})) {
      text = text.split(`{${name}}`).join(value);
    }
    return text;
  };

  const issueTitle = (issue: DataCheckIssue): string =>
    [issue.building_name, issue.subject].filter(Boolean).join(' · ') || t('dataCheck.period');

  const recheckButton = (
    <button
      type="button"
      onClick={onRecheck}
      disabled={loading}
      style={{
        display: 'inline-flex', alignItems: 'center', gap: '6px',
        padding: '6px 10px', fontSize: '13px', borderRadius: '6px',
        border: '1px solid var(--bs-gray-300)', background: 'var(--surface)',
        color: 'var(--ink)', cursor: loading ? 'wait' : 'pointer', flexShrink: 0
      }}
    >
      <RefreshCw size={14} />
      {t('dataCheck.recheck')}
    </button>
  );

  const box = (bg: string, border: string): CSSProperties => ({
    marginBottom: '24px',
    padding: '16px 18px',
    borderRadius: '10px',
    backgroundColor: bg,
    border: `1px solid ${border}`
  });

  if (loading) {
    return (
      <div style={{ ...box('var(--bs-gray-100)', 'var(--bs-gray-300)'), display: 'flex', alignItems: 'center', gap: '10px' }}>
        <Loader2 size={18} className="spin" />
        <span>{t('dataCheck.running')}</span>
      </div>
    );
  }

  if (error) {
    return (
      <div style={{ ...box('var(--bs-gray-100)', 'var(--bs-gray-300)'), display: 'flex', alignItems: 'center', gap: '10px', justifyContent: 'space-between' }}>
        <span style={{ display: 'flex', alignItems: 'center', gap: '10px' }}>
          <Info size={18} />
          {t('dataCheck.failed')} {error}
        </span>
        {recheckButton}
      </div>
    );
  }

  if (!result) return null;

  const warnings = result.issues.filter(i => i.severity === 'warning');
  const infos = result.issues.filter(i => i.severity !== 'warning');
  const checkedText = t(result.checked_chargers === 1 ? 'dataCheck.checkedOne' : 'dataCheck.checked')
    .replace('{meters}', String(result.checked_meters))
    .replace('{chargers}', String(result.checked_chargers));

  const list = (issues: DataCheckIssue[], color: string) => (
    <ul style={{ margin: '10px 0 0', paddingLeft: '18px', display: 'flex', flexDirection: 'column', gap: '8px' }}>
      {issues.map((issue, i) => (
        <li key={i} style={{ color, lineHeight: 1.45 }}>
          <strong>{issueTitle(issue)}:</strong> {issueText(issue)}
        </li>
      ))}
    </ul>
  );

  if (warnings.length === 0) {
    return (
      <div style={box('var(--green-50)', 'var(--green-200)')}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px' }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '10px', color: 'var(--green-700)' }}>
            <ShieldCheck size={20} />
            <div>
              <div style={{ fontWeight: 600 }}>{t('dataCheck.okTitle')}</div>
              <div style={{ fontSize: '13px' }}>{checkedText}</div>
            </div>
          </div>
          {recheckButton}
        </div>
        {infos.length > 0 && (
          <div style={{ marginTop: '12px', fontSize: '13px' }}>
            <div style={{ fontWeight: 600, color: 'var(--ink)' }}>{t('dataCheck.notesTitle')}</div>
            {list(infos, 'var(--ink)')}
          </div>
        )}
      </div>
    );
  }

  const title = (warnings.length === 1 ? t('dataCheck.warnTitleOne') : t('dataCheck.warnTitle'))
    .replace('{count}', String(warnings.length));

  return (
    <div style={box('var(--amber-50)', 'var(--amber-200)')}>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: '12px' }}>
        <div style={{ display: 'flex', gap: '10px', color: 'var(--amber-800)' }}>
          <AlertTriangle size={20} style={{ flexShrink: 0, marginTop: '2px' }} />
          <div>
            <div style={{ fontWeight: 600 }}>{title}</div>
            <div style={{ fontSize: '13px' }}>{t('dataCheck.warnIntro')} {checkedText}</div>
          </div>
        </div>
        {recheckButton}
      </div>

      <div style={{ fontSize: '14px' }}>{list(warnings, 'var(--amber-900)')}</div>

      {infos.length > 0 && (
        <div style={{ marginTop: '12px', fontSize: '13px' }}>
          <div style={{ fontWeight: 600, color: 'var(--ink)' }}>{t('dataCheck.notesTitle')}</div>
          {list(infos, 'var(--ink)')}
        </div>
      )}

      <label style={{
        display: 'flex', alignItems: 'flex-start', gap: '10px', marginTop: '16px',
        padding: '10px 12px', borderRadius: '8px', background: 'var(--surface)',
        border: '1px solid var(--amber-200)', cursor: 'pointer', fontSize: '14px'
      }}>
        <input
          type="checkbox"
          checked={acknowledged}
          onChange={e => onAcknowledge(e.target.checked)}
          style={{ marginTop: '3px' }}
        />
        <span>{t('dataCheck.acknowledge')}</span>
      </label>
    </div>
  );
}
