import { Bell } from 'lucide-react';
import { useTranslation } from '../i18n';
import PushCard from './PushCard';

// Own page in Einstellungen › Push-Nachrichten, so owners find it directly.
export default function PushSettings() {
  const { t } = useTranslation();
  return (
    <div className="settings-container" style={{ width: '100%', maxWidth: '760px' }}>
      <div className="settings-header app-fade-in" style={{ marginBottom: '30px' }}>
        <h1 className="page-title">
          <Bell size={36} style={{ color: 'var(--brand)' }} />
          {t('push.title')}
        </h1>
        <p style={{ color: 'var(--gray-500)', fontSize: '16px', margin: 0 }}>
          {t('push.pageSubtitle')}
        </p>
      </div>
      <PushCard t={t} />
    </div>
  );
}
