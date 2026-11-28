import { useEffect, useState } from 'react';
import { Users, Building2, Zap, FileText } from 'lucide-react';
import { useTranslation } from '../../i18n';
import { api } from '../../api/client';

interface Statistics {
  total_users: number;
  regular_users: number;
  admin_users: number;
  total_buildings: number;
  total_complexes: number;
  total_meters: number;
  total_chargers: number;
  total_invoices: number;
}

export const StatisticsCards = () => {
  const { t } = useTranslation();
  const [stats, setStats] = useState<Statistics | null>(null);

  useEffect(() => {
    loadStatistics();
    const interval = setInterval(loadStatistics, 30000); // Refresh every 30s
    return () => clearInterval(interval);
  }, []);

  const loadStatistics = async () => {
    try {
      const [dashboardStats, invoices] = await Promise.all([
        api.getDashboardStats(),
        api.getInvoices()
      ]);
      
      setStats({
        total_users: dashboardStats.total_users,
        regular_users: dashboardStats.regular_users,
        admin_users: dashboardStats.admin_users,
        total_buildings: dashboardStats.total_buildings,
        total_complexes: dashboardStats.total_complexes,
        total_meters: dashboardStats.total_meters,
        total_chargers: dashboardStats.total_chargers,
        total_invoices: invoices.length
      });
    } catch (err) {
      console.error('Failed to load statistics:', err);
    }
  };

  if (!stats) return null;

  return (
    <div style={{ marginBottom: '30px', width: '100%' }}>
      <h2 style={{ fontSize: '20px', fontWeight: '700', marginBottom: '16px', color: 'var(--gray-800)' }}>
        {t('logs.systemOverview')}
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
          border: '2px solid var(--brand)',
          transition: 'all 0.3s ease'
        }}
        onMouseEnter={(e) => e.currentTarget.style.transform = 'translateY(-4px)'}
        onMouseLeave={(e) => e.currentTarget.style.transform = 'translateY(0)'}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '12px', marginBottom: '12px' }}>
            <Users size={24} color="#0d6073" />
            <div style={{ fontSize: '14px', color: 'var(--gray-500)', fontWeight: '500' }}>{t('logs.totalUsers')}</div>
          </div>
          <div style={{ fontSize: '28px', fontWeight: '800', color: 'var(--brand)' }}>
            {stats.total_users}
          </div>
          <div style={{ fontSize: '12px', color: 'var(--gray-500)', marginTop: '8px' }}>
            {stats.regular_users} {t('logs.regular')} • {stats.admin_users} {t('logs.admins')}
          </div>
        </div>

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
          <div style={{ display: 'flex', alignItems: 'center', gap: '12px', marginBottom: '12px' }}>
            <Building2 size={24} color="#10b981" />
            <div style={{ fontSize: '14px', color: 'var(--gray-500)', fontWeight: '500' }}>{t('logs.totalBuildings')}</div>
          </div>
          <div style={{ fontSize: '28px', fontWeight: '800', color: 'var(--emerald-500)' }}>
            {stats.total_buildings}
          </div>
          <div style={{ fontSize: '12px', color: 'var(--gray-500)', marginTop: '8px' }}>
            {stats.total_complexes} {t('logs.complexes')}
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
          <div style={{ display: 'flex', alignItems: 'center', gap: '12px', marginBottom: '12px' }}>
            <Zap size={24} color="#f59e0b" />
            <div style={{ fontSize: '14px', color: 'var(--gray-500)', fontWeight: '500' }}>{t('logs.metersAndChargers')}</div>
          </div>
          <div style={{ fontSize: '28px', fontWeight: '800', color: 'var(--amber-500)' }}>
            {stats.total_meters + stats.total_chargers}
          </div>
          <div style={{ fontSize: '12px', color: 'var(--gray-500)', marginTop: '8px' }}>
            {stats.total_meters} {t('logs.meters')} • {stats.total_chargers} {t('logs.chargers')}
          </div>
        </div>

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
          <div style={{ display: 'flex', alignItems: 'center', gap: '12px', marginBottom: '12px' }}>
            <FileText size={24} color="#3b82f6" />
            <div style={{ fontSize: '14px', color: 'var(--gray-500)', fontWeight: '500' }}>{t('logs.totalInvoices')}</div>
          </div>
          <div style={{ fontSize: '28px', fontWeight: '800', color: 'var(--blue-500)' }}>
            {stats.total_invoices}
          </div>
          <div style={{ fontSize: '12px', color: 'var(--gray-500)', marginTop: '8px' }}>
            {t('logs.invoicesGenerated')}
          </div>
        </div>
      </div>
    </div>
  );
};