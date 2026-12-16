import { useEffect, useState } from 'react';
import { Link2 } from 'lucide-react';
import { api } from '../../api/client';
import { useTranslation } from '../../i18n';
import type { ConnectionProfile } from '../../types';
import { profileTypeFor, PROFILE_SECRETS, PRESET_SECRET } from './media';

let cache: Promise<ConnectionProfile[]> | null = null;
function loadProfiles(): Promise<ConnectionProfile[]> {
  if (!cache) {
    cache = api.getConnectionProfiles().catch(() => []);
    setTimeout(() => { cache = null; }, 10000);
  }
  return cache;
}

interface Props {
  connectionType: string;
  config: Record<string, any>;
  onChange: (config: any) => void;
}

/** «Preset» dropdown above the connection fields of a meter or charger.
 *  Hidden when no preset of the matching kind exists. */
export default function ProfilePicker({ connectionType, config, onChange }: Props) {
  const { t } = useTranslation();
  const [profiles, setProfiles] = useState<ConnectionProfile[]>([]);
  const ptype = profileTypeFor(connectionType);

  useEffect(() => { loadProfiles().then(setProfiles); }, []);

  if (!ptype) return null;
  const options = profiles.filter(p => p.type === ptype);
  const current = options.find(p => p.id === config.profile_id);
  if (options.length === 0 && !config.profile_id) return null;

  const pick = (idStr: string) => {
    const id = parseInt(idStr);
    const p = options.find(o => o.id === id);
    if (!p) {
      const next = { ...config };
      delete next.profile_id;
      for (const s of PROFILE_SECRETS[ptype] || []) if (next[s] === PRESET_SECRET) next[s] = '';
      onChange(next);
      return;
    }
    const next: Record<string, any> = { ...config, ...p.config, profile_id: p.id };
    for (const s of p.secrets_set || []) next[s] = PRESET_SECRET;
    onChange(next);
  };

  return (
    <div style={{ marginBottom: 14, padding: '12px 14px', borderRadius: 10, border: '1px solid var(--line)', background: 'var(--gray-50)' }}>
      <label style={{ display: 'flex', alignItems: 'center', gap: 6, fontSize: 13, fontWeight: 600, color: 'var(--ink-2)', marginBottom: 6 }}>
        <Link2 size={14} /> {t('connections.presetLabel')}
      </label>
      <select
        value={current ? String(current.id) : ''}
        onChange={e => pick(e.target.value)}
        style={{ width: '100%', padding: '9px 12px', borderRadius: 8, border: '1px solid var(--line)', background: 'var(--surface)', color: 'var(--ink)', fontSize: 14 }}
      >
        <option value="">{t('connections.presetNone')}</option>
        {options.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
      </select>
      {current && (
        <p style={{ fontSize: 12, color: 'var(--ink-3)', margin: '6px 0 0' }}>
          {t('connections.presetActive').replace('{name}', current.name)}
        </p>
      )}
    </div>
  );
}
