import { Info } from 'lucide-react';
import { useTranslation } from '../../i18n';
import type { UpdateInfo, VersionInfo } from './types';

// "Version 2.0.0 (Build 1049)"; falls back to the short commit for old backends.
const versionText = (v: VersionInfo | undefined, commit: string) =>
  v && v.version !== '0.0.0' ? v.label : commit;

const formatDate = (iso: string) => {
  const [y, m, d] = iso.split('-');
  return y && m && d ? `${d}.${m}.${y}` : iso;
};

interface UpdateInfoCardProps {
  updateInfo: UpdateInfo | null;
  showUpdateCard: boolean;
  onClose: () => void;
}

export const UpdateInfoCard = ({ updateInfo, showUpdateCard, onClose }: UpdateInfoCardProps) => {
  const { t } = useTranslation();

  if (!updateInfo || !showUpdateCard) return null;

  const changes = updateInfo.changes ?? [];

  return (
    <div style={{ 
      marginBottom: '30px',
      backgroundColor: updateInfo.updates_available ? 'var(--amber-100)' : 'var(--emerald-100)',
      padding: '20px',
      borderRadius: '12px',
      border: `2px solid ${updateInfo.updates_available ? 'var(--amber-400)' : 'var(--emerald-500)'}`,
      animation: 'fadeIn 0.3s ease-in',
      position: 'relative'
    }}>
      {updateInfo.updates_available && (
        <button
          onClick={onClose}
          style={{
            position: 'absolute',
            top: '12px',
            right: '12px',
            background: 'none',
            border: 'none',
            fontSize: '20px',
            color: 'var(--gray-400)',
            cursor: 'pointer',
            padding: '4px 8px',
            lineHeight: '1',
            borderRadius: '4px',
            transition: 'all 0.2s ease'
          }}
          onMouseEnter={(e) => {
            e.currentTarget.style.backgroundColor = 'rgba(0,0,0,0.05)';
            e.currentTarget.style.color = 'var(--gray-600)';
          }}
          onMouseLeave={(e) => {
            e.currentTarget.style.backgroundColor = 'transparent';
            e.currentTarget.style.color = 'var(--gray-400)';
          }}
          title="Dismiss notification"
        >
          ×
        </button>
      )}
      
      <div style={{ display: 'flex', alignItems: 'center', gap: '12px', marginBottom: '12px' }}>
        <Info size={24} color={updateInfo.updates_available ? '#f59e0b' : '#10b981'} />
        <div style={{ fontSize: '18px', fontWeight: '700', color: 'var(--gray-800)' }}>
          {updateInfo.updates_available ? t('logs.updatesAvailable') : t('logs.systemUpToDate')}
        </div>
      </div>
      <div style={{ fontSize: '14px', color: 'var(--gray-600)' }}>
        <div style={{ marginBottom: '8px' }}>
          <strong>{t('logs.currentVersion')}:</strong> {versionText(updateInfo.current, updateInfo.current_commit)}
        </div>
        {updateInfo.updates_available && (
          <>
            <div style={{ marginBottom: '8px' }}>
              <strong>{t('logs.latestVersion')}:</strong> {versionText(updateInfo.remote, updateInfo.remote_commit)}
            </div>
            {changes.length > 0 ? (
              <div style={{
                marginTop: '12px',
                padding: '12px 16px',
                backgroundColor: 'var(--surface)',
                borderRadius: '8px',
                maxHeight: '240px',
                overflow: 'auto'
              }}>
                <strong>{t('logs.changeLog')}:</strong>
                <ul style={{ margin: '8px 0 0', paddingLeft: '18px', lineHeight: 1.6 }}>
                  {changes.map((c, i) => (
                    <li key={i}>
                      {c.title}
                      <span style={{ color: 'var(--gray-400)', fontSize: '12px', marginLeft: '8px' }}>{formatDate(c.date)}</span>
                    </li>
                  ))}
                </ul>
              </div>
            ) : updateInfo.commit_log && (
              <div style={{
                marginTop: '12px',
                padding: '12px',
                backgroundColor: 'var(--surface)',
                borderRadius: '8px',
                fontFamily: 'monospace',
                fontSize: '12px',
                whiteSpace: 'pre-wrap',
                maxHeight: '200px',
                overflow: 'auto'
              }}>
                <strong>{t('logs.changeLog')}:</strong>
                <br />
                {updateInfo.commit_log}
              </div>
            )}
          </>
        )}
      </div>
    </div>
  );
};