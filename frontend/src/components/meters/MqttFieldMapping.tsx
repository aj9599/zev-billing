import { useState } from 'react';
import { ChevronDown, ChevronRight, FlaskConical, Download } from 'lucide-react';
import { api } from '../../api/client';
import { useTranslation } from '../../i18n';
import type { MqttFieldPreview } from '../../types';
import { cleanFieldMap, type MqttFieldMap } from './hooks/useMeterForm';

interface Props {
    value?: MqttFieldMap;
    onChange: (fm: MqttFieldMap) => void;
    meterId?: number;
    isMobile: boolean;
}

// Which value goes where, with the default names the app looks for.
const ROWS: { key: keyof MqttFieldMap; label: string; defaults: string; required?: boolean }[] = [
    { key: 'e_in', label: 'meters.fieldEnergyIn', defaults: 'E_In, 1_8_0', required: true },
    { key: 'e_out', label: 'meters.fieldEnergyOut', defaults: 'E_Out, 2_8_0' },
    { key: 'p_in', label: 'meters.fieldPowerIn', defaults: 'P_In, 1_7_0' },
    { key: 'p_out', label: 'meters.fieldPowerOut', defaults: 'P_Out, 2_7_0' },
    { key: 'rp_in', label: 'meters.fieldReactivePowerIn', defaults: 'rP_In, 3_7_0' },
    { key: 'rp_out', label: 'meters.fieldReactivePowerOut', defaults: 'rP_Out, 4_7_0' },
    { key: 're_in', label: 'meters.fieldReactiveEnergyIn', defaults: 'rE_In, 3_8_0' },
    { key: 're_out', label: 'meters.fieldReactiveEnergyOut', defaults: 'rE_Out, 4_8_0' },
];

const fmt = (v: number | undefined, digits: number, unit: string) =>
    v === undefined || v === null ? '–' : `${v.toLocaleString('de-CH', { maximumFractionDigits: digits })} ${unit}`;

const box: React.CSSProperties = {
    backgroundColor: 'var(--gray-50)', padding: '14px', borderRadius: '10px',
    marginBottom: '14px', border: '1px solid var(--gray-200)'
};
const input: React.CSSProperties = {
    width: '100%', padding: '8px 10px', borderRadius: 8, border: '1px solid var(--gray-300)',
    background: 'var(--surface)', color: 'var(--gray-800)', fontSize: 13, boxSizing: 'border-box',
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace'
};
const small: React.CSSProperties = { fontSize: 12, color: 'var(--gray-500)', margin: '4px 0 0', lineHeight: 1.5 };

export default function MqttFieldMapping({ value, onChange, meterId, isMobile }: Props) {
    const { t } = useTranslation();
    const fm = value || {};
    const custom = !!cleanFieldMap(fm);
    const [open, setOpen] = useState(custom);
    const [sample, setSample] = useState('');
    const [preview, setPreview] = useState<MqttFieldPreview | null>(null);
    const [busy, setBusy] = useState(false);

    const set = (k: keyof MqttFieldMap, v: string) => onChange({ ...fm, [k]: v });

    const test = async (useLast: boolean) => {
        setBusy(true);
        try {
            const res = await api.previewMqttFields({
                payload: useLast ? '' : sample,
                meter_id: useLast ? meterId : undefined,
                fields: (cleanFieldMap(fm) || {}) as Record<string, string>
            });
            if (res.payload && useLast) setSample(res.payload);
            setPreview(res.preview);
        } catch (e: any) {
            setPreview({ ok: false, error: e?.message || 'Fehler', keys: [] });
        } finally {
            setBusy(false);
        }
    };

    const hasReactive = preview && (preview.reactive_in_kvar !== undefined || preview.reactive_energy_in_kvarh !== undefined);

    return (
        <div style={box}>
            <button type="button" onClick={() => setOpen(!open)}
                style={{ display: 'flex', alignItems: 'center', gap: 6, background: 'none', border: 'none', padding: 0, cursor: 'pointer', fontWeight: 600, fontSize: 14, color: 'var(--gray-800)' }}>
                {open ? <ChevronDown size={16} /> : <ChevronRight size={16} />}
                {t('meters.fieldMapping')}
                <span style={{ fontWeight: 500, fontSize: 12, color: custom ? 'var(--blue-700)' : 'var(--gray-500)', marginLeft: 6 }}>
                    {custom ? t('meters.fieldMappingCustom') : t('meters.fieldMappingDefault')}
                </span>
            </button>
            {open && (
                <div style={{ marginTop: 12 }}>
                    <p style={{ ...small, marginTop: 0, marginBottom: 12 }}>{t('meters.fieldMappingHelp')}</p>
                    <div style={{ display: 'grid', gridTemplateColumns: isMobile ? '1fr' : '1fr 1fr', gap: '10px 14px' }}>
                        {ROWS.map(r => (
                            <div key={r.key}>
                                <label style={{ display: 'block', fontSize: 12, fontWeight: 600, color: 'var(--gray-700)', marginBottom: 3 }}>
                                    {t(r.label)}{r.required ? ' *' : ''}
                                </label>
                                <input style={input} value={(fm[r.key] as string) || ''} placeholder={r.defaults}
                                    onChange={e => set(r.key, e.target.value)} />
                            </div>
                        ))}
                        <div>
                            <label style={{ display: 'block', fontSize: 12, fontWeight: 600, color: 'var(--gray-700)', marginBottom: 3 }}>{t('meters.fieldPowerUnit')}</label>
                            <select style={input} value={fm.power_unit || 'kW'} onChange={e => set('power_unit', e.target.value)}>
                                <option value="kW">kW (kvar)</option>
                                <option value="W">W (var)</option>
                            </select>
                        </div>
                        <div>
                            <label style={{ display: 'block', fontSize: 12, fontWeight: 600, color: 'var(--gray-700)', marginBottom: 3 }}>{t('meters.fieldEnergyUnit')}</label>
                            <select style={input} value={fm.energy_unit || 'kWh'} onChange={e => set('energy_unit', e.target.value)}>
                                <option value="kWh">kWh (kvarh)</option>
                                <option value="Wh">Wh (varh)</option>
                            </select>
                        </div>
                    </div>
                    <p style={small}>{t('meters.fieldMappingPath')}</p>

                    {/* Test with a real message */}
                    <div style={{ marginTop: 14, paddingTop: 12, borderTop: '1px solid var(--gray-200)' }}>
                        <label style={{ display: 'block', fontSize: 12, fontWeight: 600, color: 'var(--gray-700)', marginBottom: 3 }}>{t('meters.fieldTestTitle')}</label>
                        <textarea style={{ ...input, minHeight: 70, resize: 'vertical' }} value={sample}
                            placeholder='{"P_In": 1.2, "P_Out": 0, "E_In": 18234.87, "E_Out": 6120.7}'
                            onChange={e => setSample(e.target.value)} />
                        <div style={{ display: 'flex', gap: 8, marginTop: 8, flexWrap: 'wrap' }}>
                            {meterId ? (
                                <button type="button" className="ui-btn" disabled={busy} onClick={() => test(true)}
                                    style={{ display: 'inline-flex', alignItems: 'center', gap: 6, padding: '6px 12px', fontSize: 13, borderRadius: 8, border: '1px solid var(--gray-300)', background: 'var(--surface)', color: 'var(--gray-800)', cursor: 'pointer' }}>
                                    <Download size={14} /> {t('meters.fieldTestLast')}
                                </button>
                            ) : null}
                            <button type="button" className="ui-btn" disabled={busy || !sample.trim()} onClick={() => test(false)}
                                style={{ display: 'inline-flex', alignItems: 'center', gap: 6, padding: '6px 12px', fontSize: 13, borderRadius: 8, border: '1px solid var(--blue-200)', background: 'var(--surface)', color: 'var(--blue-800)', cursor: 'pointer', fontWeight: 600 }}>
                                <FlaskConical size={14} /> {t('meters.fieldTestRun')}
                            </button>
                        </div>
                        {preview && (
                            <div style={{ marginTop: 10, fontSize: 13, lineHeight: 1.7, color: 'var(--gray-800)' }}>
                                {preview.ok ? (
                                    <div style={{ color: 'var(--green-600, #16a34a)', fontWeight: 600 }}>✓ {t('meters.fieldTestOk')}</div>
                                ) : (
                                    <div style={{ color: 'var(--red-500)', fontWeight: 600 }}>✗ {preview.error}</div>
                                )}
                                <div style={{ display: 'grid', gridTemplateColumns: 'auto 1fr', columnGap: 14 }}>
                                    <span>{t('meters.fieldEnergyIn')}</span><b>{fmt(preview.energy_in_kwh, 3, 'kWh')}</b>
                                    <span>{t('meters.fieldEnergyOut')}</span><b>{fmt(preview.energy_out_kwh, 3, 'kWh')}</b>
                                    <span>{t('meters.fieldPowerIn')}</span><b>{fmt(preview.power_in_w, 0, 'W')}</b>
                                    <span>{t('meters.fieldPowerOut')}</span><b>{fmt(preview.power_out_w, 0, 'W')}</b>
                                    {hasReactive && (<>
                                        <span>{t('meters.reactivePower')}</span><b>{fmt(preview.reactive_in_kvar, 3, 'kvar')} / {fmt(preview.reactive_out_kvar, 3, 'kvar')}</b>
                                        <span>{t('meters.reactiveEnergy')}</span><b>{fmt(preview.reactive_energy_in_kvarh, 3, 'kvarh')} / {fmt(preview.reactive_energy_out_kvarh, 3, 'kvarh')}</b>
                                        {preview.cos_phi !== undefined && (<><span>cos φ</span><b>{preview.cos_phi.toFixed(3)}</b></>)}
                                    </>)}
                                </div>
                                {preview.keys.length > 0 && (
                                    <p style={small}>{t('meters.fieldTestKeys')}: <code>{preview.keys.join(', ')}</code></p>
                                )}
                            </div>
                        )}
                    </div>
                </div>
            )}
        </div>
    );
}
