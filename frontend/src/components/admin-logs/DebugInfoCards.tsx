import { useTranslation } from '../../i18n';
import type { DebugInfo } from './types';

interface DebugInfoCardsProps {
  debugInfo: DebugInfo | null;
}

export const DebugInfoCards = ({ debugInfo }: DebugInfoCardsProps) => {
  const { t } = useTranslation();

  if (!debugInfo) return null;

  return (
    <div style={{ marginBottom: '30px', width: '100%' }}>
      <h2 style={{ fontSize: '20px', fontWeight: '700', marginBottom: '16px', color: 'var(--gray-800)' }}>
        {t('logs.realTimeStatus')}
      </h2>
      <div className="debug-grid" style={{
        display: 'grid',
        gridTemplateColumns: 'repeat(auto-fit, minmax(min(280px, 100%), 1fr))',
        gap: '20px',
        width: '100%'
      }}>
        <div className="debug-card" style={{
          backgroundColor: 'var(--surface)', 
          padding: '24px', 
          borderRadius: '16px',
          boxShadow: '0 4px 12px rgba(0,0,0,0.08)', 
          border: '2px solid var(--emerald-500)',
          transition: 'all 0.3s ease'
        }}
        onMouseEnter={(e) => e.currentTarget.style.transform = 'translateY(-4px)'}
        onMouseLeave={(e) => e.currentTarget.style.transform = 'translateY(0)'}>
          <div style={{ fontSize: '14px', color: 'var(--gray-500)', marginBottom: '8px', fontWeight: '500' }}>{t('logs.dataCollectorStatus')}</div>
          <div style={{ fontSize: '28px', fontWeight: '800', color: 'var(--emerald-500)', marginBottom: '8px' }}>
          ● {t('logs.running')}
          </div>
          <div style={{ fontSize: '12px', color: 'var(--gray-500)' }}>
            {t('logs.collectionInterval')}
          </div>
        </div>

        <div className="debug-card" style={{
          backgroundColor: 'var(--surface)', 
          padding: '24px', 
          borderRadius: '16px',
          boxShadow: '0 4px 12px rgba(0,0,0,0.08)',
          border: '2px solid var(--brand)',
          transition: 'all 0.3s ease'
        }}
        onMouseEnter={(e) => e.currentTarget.style.transform = 'translateY(-4px)'}
        onMouseLeave={(e) => e.currentTarget.style.transform = 'translateY(0)'}>
          <div style={{ fontSize: '14px', color: 'var(--gray-500)', marginBottom: '8px', fontWeight: '500' }}>{t('logs.activeMeters')}</div>
          <div style={{ fontSize: '28px', fontWeight: '800', color: 'var(--brand)' }}>
            {debugInfo.active_meters || 0} / {debugInfo.total_meters || 0}
          </div>
          <div style={{ fontSize: '12px', color: 'var(--gray-500)' }}>
            {t('logs.collectingData')}
          </div>
        </div>

        <div className="debug-card" style={{
          backgroundColor: 'var(--surface)', 
          padding: '24px', 
          borderRadius: '16px',
          boxShadow: '0 4px 12px rgba(0,0,0,0.08)',
          border: '2px solid var(--violet-500)',
          transition: 'all 0.3s ease'
        }}
        onMouseEnter={(e) => e.currentTarget.style.transform = 'translateY(-4px)'}
        onMouseLeave={(e) => e.currentTarget.style.transform = 'translateY(0)'}>
          <div style={{ fontSize: '14px', color: 'var(--gray-500)', marginBottom: '8px', fontWeight: '500' }}>{t('logs.activeChargers')}</div>
          <div style={{ fontSize: '28px', fontWeight: '800', color: 'var(--violet-500)' }}>
            {debugInfo.active_chargers || 0} / {debugInfo.total_chargers || 0}
          </div>
          <div style={{ fontSize: '12px', color: 'var(--gray-500)' }}>
            {t('logs.monitoringSessions')}
          </div>
        </div>

        <div className="debug-card" style={{
          backgroundColor: 'var(--surface)', 
          padding: '24px', 
          borderRadius: '16px',
          boxShadow: '0 4px 12px rgba(0,0,0,0.08)',
          border: '2px solid var(--amber-500)',
          transition: 'all 0.3s ease'
        }}
        onMouseEnter={(e) => e.currentTarget.style.transform = 'translateY(-4px)'}
        onMouseLeave={(e) => e.currentTarget.style.transform = 'translateY(0)'}>
          <div style={{ fontSize: '14px', color: 'var(--gray-500)', marginBottom: '8px', fontWeight: '500' }}>{t('logs.lastCollection')}</div>
          <div style={{ fontSize: '28px', fontWeight: '800', color: 'var(--amber-500)' }}>
            {debugInfo.last_collection ? new Date(debugInfo.last_collection).toLocaleTimeString('de-CH', { hour: '2-digit', minute: '2-digit' }) : t('logs.never')}
          </div>
          <div style={{ fontSize: '12px', color: 'var(--gray-500)' }}>
            {t('logs.nextIn').replace('{minutes}', (debugInfo.next_collection_minutes || 15).toString())}
          </div>
        </div>

        {debugInfo.udp_listeners && debugInfo.udp_listeners.length > 0 && (
          <div className="debug-card" style={{
            backgroundColor: 'var(--surface)', 
            padding: '24px', 
            borderRadius: '16px',
            boxShadow: '0 4px 12px rgba(0,0,0,0.08)', 
            border: '2px solid var(--blue-500)',
            transition: 'all 0.3s ease'
          }}
          onMouseEnter={(e) => e.currentTarget.style.transform = 'translateY(-4px)'}
          onMouseLeave={(e) => e.currentTarget.style.transform = 'translateY(0)'}>
            <div style={{ fontSize: '14px', color: 'var(--gray-500)', marginBottom: '8px', fontWeight: '500' }}>{t('logs.udpListeners')}</div>
            <div style={{ fontSize: '28px', fontWeight: '800', color: 'var(--blue-500)' }}>
              {debugInfo.udp_listeners.length} {t('logs.udpActive')}
            </div>
            <div style={{ fontSize: '12px', color: 'var(--gray-500)' }}>
              {t('logs.ports')} {debugInfo.udp_listeners.join(', ')}
            </div>
          </div>
        )}

        <div className="debug-card" style={{
          backgroundColor: 'var(--surface)', 
          padding: '24px', 
          borderRadius: '16px',
          boxShadow: '0 4px 12px rgba(0,0,0,0.08)',
          border: `2px solid ${debugInfo.recent_errors && debugInfo.recent_errors > 0 ? 'var(--bs-red)' : 'var(--emerald-500)'}`,
          transition: 'all 0.3s ease'
        }}
        onMouseEnter={(e) => e.currentTarget.style.transform = 'translateY(-4px)'}
        onMouseLeave={(e) => e.currentTarget.style.transform = 'translateY(0)'}>
          <div style={{ fontSize: '14px', color: 'var(--gray-500)', marginBottom: '8px', fontWeight: '500' }}>{t('logs.recentErrors')}</div>
          <div style={{ fontSize: '28px', fontWeight: '800', color: debugInfo.recent_errors && debugInfo.recent_errors > 0 ? 'var(--bs-red)' : 'var(--emerald-500)' }}>
            {debugInfo.recent_errors || 0}
          </div>
          <div style={{ fontSize: '12px', color: 'var(--gray-500)' }}>
            {t('logs.last24Hours')}
          </div>
        </div>
      </div>
    </div>
  );
};