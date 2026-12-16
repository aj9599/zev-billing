import { useEffect, useState } from 'react';
import { Plus, X, KeyRound } from 'lucide-react';
import { api } from '../../api/client';
import { useTranslation } from '../../i18n';
import { notify } from '../../utils/toast';
import CardMenu from '../ui/CardMenu';
import type { ConnectionProfile, ConnectionProfileSpec } from '../../types';
import { PROFILE_TYPE_LABELS, PROFILE_FIELD_LABELS, NUMBER_FIELDS } from './media';

interface Props {
  specs: Record<string, ConnectionProfileSpec>;
  onChanged: () => void;
}

interface Draft {
  id: number | null;
  name: string;
  type: string;
  config: Record<string, any>;
  notes: string;
  secretsSet: string[];
  clear: string[];
}

const inputStyle: React.CSSProperties = {
  width: '100%', padding: '9px 12px', borderRadius: 8, border: '1px solid var(--line)',
  background: 'var(--surface)', color: 'var(--ink)', fontSize: 14, boxSizing: 'border-box',
};
const labelStyle: React.CSSProperties = { display: 'block', fontSize: 13, fontWeight: 600, color: 'var(--ink-2)', marginBottom: 4 };

export default function ProfilesPanel({ specs, onChanged }: Props) {
  const { t } = useTranslation();
  const [profiles, setProfiles] = useState<ConnectionProfile[]>([]);
  const [draft, setDraft] = useState<Draft | null>(null);
  const [busy, setBusy] = useState(false);

  const load = () => api.getConnectionProfiles().then(setProfiles).catch(() => setProfiles([]));
  useEffect(() => { load(); }, []);

  const openNew = (type = 'loxone') => setDraft({ id: null, name: '', type, config: type === 'loxone' ? { loxone_connection_mode: 'local' } : {}, notes: '', secretsSet: [], clear: [] });
  const openEdit = (p: ConnectionProfile) => setDraft({ id: p.id, name: p.name, type: p.type, config: { ...p.config }, notes: p.notes || '', secretsSet: p.secrets_set || [], clear: [] });

  const save = async () => {
    if (!draft) return;
    setBusy(true);
    try {
      const res = await api.saveConnectionProfile(draft.id, { name: draft.name, type: draft.type, config: draft.config, notes: draft.notes, clear_secrets: draft.clear });
      notify.success(res.devices_updated > 0
        ? t('connections.profileSavedDevices').replace('{n}', String(res.devices_updated))
        : t('connections.profileSaved'));
      setDraft(null);
      load();
      onChanged();
    } catch (e: any) {
      let msg = e?.message || '';
      try { msg = JSON.parse(msg).error || msg; } catch { /* plain text */ }
      notify.error(msg || t('connections.saveFailed'));
    } finally {
      setBusy(false);
    }
  };

  const remove = async (p: ConnectionProfile) => {
    const users = p.meters.length + p.chargers.length;
    if (!window.confirm(users > 0 ? t('connections.profileDeleteUsed').replace('{n}', String(users)) : t('connections.profileDeleteConfirm'))) return;
    await api.deleteConnectionProfile(p.id);
    load();
    onChanged();
  };

  const spec = draft ? specs[draft.type] : null;
  const isSecret = (f: string) => !!spec?.secrets?.includes(f);
  const setField = (f: string, v: any) => draft && setDraft({ ...draft, config: { ...draft.config, [f]: v } });

  const renderField = (f: string) => {
    if (!draft) return null;
    const label = PROFILE_FIELD_LABELS[f] || f;
    if (f === 'loxone_connection_mode') {
      return (
        <select style={inputStyle} value={draft.config[f] || 'local'} onChange={e => setField(f, e.target.value)}>
          <option value="local">{t('meters.loxoneConnectionModeLocal')}</option>
          <option value="remote">{t('meters.loxoneConnectionModeRemote')}</option>
        </select>
      );
    }
    if (f === 'auth_type') {
      return (
        <select style={inputStyle} value={draft.config[f] || 'apikey'} onChange={e => setField(f, e.target.value)}>
          <option value="apikey">{t('meters.smartmeAuthApiKey')}</option>
          <option value="basic">{t('meters.smartmeAuthBasic')}</option>
          <option value="oauth">{t('meters.smartmeAuthOAuth')}</option>
        </select>
      );
    }
    if (isSecret(f)) {
      const stored = draft.secretsSet.includes(f) && !draft.clear.includes(f);
      return (
        <div style={{ display: 'flex', gap: 8 }}>
          <input
            type="password"
            autoComplete="new-password"
            style={inputStyle}
            value={draft.config[f] || ''}
            placeholder={stored ? t('connections.secretStored') : ''}
            onChange={e => setField(f, e.target.value)}
            aria-label={label}
          />
          {stored && (
            <button type="button" className="ui-btn ui-btn-secondary" style={{ whiteSpace: 'nowrap' }}
              onClick={() => setDraft({ ...draft, clear: [...draft.clear, f], config: { ...draft.config, [f]: '' } })}>
              {t('connections.secretClear')}
            </button>
          )}
        </div>
      );
    }
    return (
      <input
        style={inputStyle}
        type={NUMBER_FIELDS.has(f) ? 'number' : 'text'}
        value={draft.config[f] ?? ''}
        onChange={e => setField(f, NUMBER_FIELDS.has(f) ? (e.target.value === '' ? undefined : parseInt(e.target.value)) : e.target.value)}
        aria-label={label}
      />
    );
  };

  const visibleFields = (spec?.fields || []).filter(f => {
    if (!draft) return false;
    if (draft.type === 'smartme') {
      const a = draft.config.auth_type || 'apikey';
      if (a === 'apikey') return ['auth_type', 'api_key'].includes(f);
      if (a === 'basic') return ['auth_type', 'username', 'password'].includes(f);
      return ['auth_type', 'client_id', 'client_secret'].includes(f);
    }
    if (f === 'loxone_mac_address') return draft.config.loxone_connection_mode === 'remote';
    return true;
  });

  const grouped = Object.keys(PROFILE_TYPE_LABELS).map(type => ({ type, list: profiles.filter(p => p.type === type) })).filter(g => g.list.length > 0);

  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 12, flexWrap: 'wrap', marginBottom: 16 }}>
        <p style={{ margin: 0, fontSize: 13, color: 'var(--ink-2)', maxWidth: 640 }}>{t('connections.profilesHelp')}</p>
        <button className="ui-btn" onClick={() => openNew()}><Plus size={16} /> {t('connections.profileNew')}</button>
      </div>

      {profiles.length === 0 && (
        <div className="ui-card" style={{ padding: 24, textAlign: 'center', color: 'var(--ink-3)', fontSize: 14 }}>
          {t('connections.profilesEmpty')}
        </div>
      )}

      {grouped.map(g => (
        <div key={g.type} style={{ marginBottom: 20 }}>
          <h3 style={{ fontSize: 13, textTransform: 'uppercase', letterSpacing: '0.04em', color: 'var(--ink-3)', margin: '0 0 8px' }}>{PROFILE_TYPE_LABELS[g.type]}</h3>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(280px, 1fr))', gap: 14 }}>
            {g.list.map(p => {
              const host = p.config.loxone_host || p.config.mqtt_broker || p.config.ip_address || p.config.e3dc_host || '';
              const user = p.config.loxone_username || p.config.mqtt_username || p.config.username || p.config.zaptec_username || p.config.e3dc_user || '';
              const users = [...p.meters.map(m => m.name), ...p.chargers.map(c => c.name)];
              return (
                <div key={p.id} className="ui-card" style={{ padding: 16, position: 'relative' }}>
                  <div style={{ position: 'absolute', top: 10, right: 10 }}>
                    <CardMenu items={[
                      { key: 'edit', label: t('common.edit'), onClick: () => openEdit(p) },
                      { key: 'delete', label: t('common.delete'), onClick: () => remove(p), danger: true },
                    ]} />
                  </div>
                  <div style={{ fontWeight: 700, color: 'var(--ink)', paddingRight: 40 }}>{p.name}</div>
                  <div style={{ fontSize: 13, color: 'var(--ink-2)', marginTop: 4, paddingRight: 40 }}>
                    {host}{p.config.mqtt_port || p.config.port ? `:${p.config.mqtt_port || p.config.port}` : ''}
                    {user && <> · {user}</>}
                    {p.secrets_set.length > 0 && <> · <KeyRound size={12} style={{ verticalAlign: '-1px' }} /> {t('connections.secretStoredShort')}</>}
                  </div>
                  <div style={{ fontSize: 12, color: 'var(--ink-3)', marginTop: 8 }}>
                    {users.length === 0 ? t('connections.profileUnused') : `${t('connections.profileUsedBy')} ${users.slice(0, 5).join(', ')}${users.length > 5 ? ` +${users.length - 5}` : ''}`}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      ))}

      {draft && (
        <div role="dialog" aria-modal="true" style={{ position: 'fixed', inset: 0, background: 'rgba(0,0,0,0.4)', display: 'flex', alignItems: 'center', justifyContent: 'center', zIndex: 1000, padding: 15 }}>
          <div className="ui-card" style={{ width: '100%', maxWidth: 520, maxHeight: '90vh', overflowY: 'auto', padding: 22 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 16 }}>
              <h2 style={{ margin: 0, fontSize: 18, color: 'var(--ink)' }}>{draft.id ? t('connections.profileEdit') : t('connections.profileNew')}</h2>
              <button aria-label={t('common.close')} onClick={() => setDraft(null)} style={{ border: 0, background: 'none', cursor: 'pointer', color: 'var(--ink-2)' }}><X size={20} /></button>
            </div>
            <div style={{ display: 'grid', gap: 12 }}>
              <div>
                <label style={labelStyle}>{t('connections.profileName')}</label>
                <input style={inputStyle} value={draft.name} placeholder="Loxone Haus1" onChange={e => setDraft({ ...draft, name: e.target.value })} />
              </div>
              <div>
                <label style={labelStyle}>{t('connections.profileType')}</label>
                <select style={inputStyle} value={draft.type} disabled={!!draft.id}
                  onChange={e => setDraft({ ...draft, type: e.target.value, config: e.target.value === 'loxone' ? { loxone_connection_mode: 'local' } : {} })}>
                  {Object.keys(specs).filter(k => PROFILE_TYPE_LABELS[k]).map(k => <option key={k} value={k}>{PROFILE_TYPE_LABELS[k]}</option>)}
                </select>
              </div>
              {visibleFields.map(f => (
                <div key={f}>
                  <label style={labelStyle}>{PROFILE_FIELD_LABELS[f] || f}</label>
                  {renderField(f)}
                </div>
              ))}
              <div>
                <label style={labelStyle}>{t('connections.profileNotes')}</label>
                <input style={inputStyle} value={draft.notes} onChange={e => setDraft({ ...draft, notes: e.target.value })} />
              </div>
              {draft.id && <p style={{ fontSize: 12, color: 'var(--ink-3)', margin: 0 }}>{t('connections.profileSaveHint')}</p>}
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10, marginTop: 18 }}>
              <button className="ui-btn ui-btn-secondary" onClick={() => setDraft(null)}>{t('common.cancel')}</button>
              <button className="ui-btn" disabled={busy || !draft.name.trim()} onClick={save}>{t('common.save')}</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
