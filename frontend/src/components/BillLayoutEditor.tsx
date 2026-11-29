import { useEffect, useRef, useState } from 'react';
import { X, Palette, FileText, Save, Info, Image as ImageIcon, Upload, Trash2, RotateCcw, Phone, Mail, Globe, Hash, Loader } from 'lucide-react';
import { api } from '../api/client';
import { useTranslation } from '../i18n';
import type { Building, BillLayout } from '../types';
import standardLogo from '../assets/mein-zev-logo.png';

// logo_data '' = standard mein-zev.ch logo, 'none' = no logo, else own logo.
const LOGO_NONE = 'none';

interface BillLayoutEditorProps {
  isOpen: boolean;
  buildings: Building[];
  initialBuildingId?: number;
  onClose: () => void;
}

const DEFAULT_LAYOUT: BillLayout = {
  title: '',
  intro_text: '',
  footer_text: '',
  primary_color: '#0D6073',
  logo_data: '',
  logo_position: 'left',
  logo_size: 'medium',
  contact_phone: '',
  contact_email: '',
  contact_website: '',
  vat_number: '',
  show_footer_line: false,
};

// A4 at 96 dpi: the preview iframe renders the invoice at this width and is
// scaled down to fit the column.
const A4_WIDTH_PX = 794;
// Logos are scaled down in the browser before upload: the invoice shows them
// at most ~95 × 26 mm, so 1200 × 400 px is plenty for print.
const LOGO_MAX_W = 1200;
const LOGO_MAX_H = 400;
const LOGO_MAX_BYTES = 850 * 1024;

function loadImage(src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error('image'));
    img.src = src;
  });
}

function readAsDataURL(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result));
    r.onerror = () => reject(r.error);
    r.readAsDataURL(file);
  });
}

// Turns any picture the browser can show (PNG, JPEG, SVG, WebP, GIF) into a
// PNG data URL of sensible size. JPEG photos stay JPEG to keep them small.
async function prepareLogo(file: File): Promise<string> {
  const src = await readAsDataURL(file);
  const img = await loadImage(src);
  let w = img.naturalWidth || 600;
  let h = img.naturalHeight || 200;
  const scale = Math.min(1, LOGO_MAX_W / w, LOGO_MAX_H / h);
  w = Math.max(1, Math.round(w * scale));
  h = Math.max(1, Math.round(h * scale));
  const keepJpeg = file.type === 'image/jpeg';
  for (let attempt = 0; attempt < 5; attempt++) {
    const canvas = document.createElement('canvas');
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext('2d')!;
    if (keepJpeg) {
      ctx.fillStyle = '#fff';
      ctx.fillRect(0, 0, w, h);
    }
    ctx.drawImage(img, 0, 0, w, h);
    const out = keepJpeg ? canvas.toDataURL('image/jpeg', 0.9) : canvas.toDataURL('image/png');
    if (out.length <= LOGO_MAX_BYTES) return out;
    w = Math.round(w * 0.75);
    h = Math.round(h * 0.75);
  }
  throw new Error('too-large');
}

export default function BillLayoutEditor({
  isOpen,
  buildings,
  initialBuildingId,
  onClose,
}: BillLayoutEditorProps) {
  const { t, language } = useTranslation();
  const [buildingId, setBuildingId] = useState<number | null>(null);
  const [form, setForm] = useState<BillLayout>(DEFAULT_LAYOUT);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);
  const [previewHtml, setPreviewHtml] = useState('');
  const [previewBusy, setPreviewBusy] = useState(false);
  const [previewScale, setPreviewScale] = useState(0.55);
  const [previewHeight, setPreviewHeight] = useState(1500);
  const [wide, setWide] = useState(() => window.innerWidth >= 1000);
  const previewBoxRef = useRef<HTMLDivElement>(null);
  const iframeRef = useRef<HTMLIFrameElement>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  // Filter to non-group buildings (layouts are per concrete building).
  const eligibleBuildings = buildings.filter(b => !b.is_group);

  useEffect(() => {
    const onResize = () => setWide(window.innerWidth >= 1000);
    window.addEventListener('resize', onResize);
    return () => window.removeEventListener('resize', onResize);
  }, []);

  useEffect(() => {
    if (!isOpen) return;
    setMessage(null);
    const target = initialBuildingId && eligibleBuildings.some(b => b.id === initialBuildingId)
      ? initialBuildingId
      : eligibleBuildings[0]?.id ?? null;
    setBuildingId(target);
  }, [isOpen, initialBuildingId, buildings.length]);

  useEffect(() => {
    if (!isOpen || buildingId == null) return;
    let cancelled = false;
    setLoading(true);
    api.getBillLayout(buildingId)
      .then(data => {
        if (cancelled) return;
        setForm({ ...DEFAULT_LAYOUT, ...data, primary_color: data.primary_color || '#0D6073' });
      })
      .catch(() => {
        if (!cancelled) setForm(DEFAULT_LAYOUT);
      })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [isOpen, buildingId]);

  // Live preview: the backend renders the real invoice HTML for this layout.
  useEffect(() => {
    if (!isOpen || buildingId == null) return;
    const ctrl = new AbortController();
    const timer = window.setTimeout(() => {
      setPreviewBusy(true);
      api.previewBillLayout(buildingId, form, language, ctrl.signal)
        .then(html => setPreviewHtml(html))
        .catch(() => { /* keep the last preview */ })
        .finally(() => { if (!ctrl.signal.aborted) setPreviewBusy(false); });
    }, 350);
    return () => { window.clearTimeout(timer); ctrl.abort(); };
  }, [isOpen, buildingId, form, language]);

  // Fit the A4 page into the preview column.
  useEffect(() => {
    const el = previewBoxRef.current;
    if (!el) return;
    const update = () => setPreviewScale(Math.min(1, (el.clientWidth - 2) / A4_WIDTH_PX));
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, [isOpen, wide]);

  const handlePreviewLoad = () => {
    const doc = iframeRef.current?.contentDocument;
    if (doc?.body) setPreviewHeight(Math.max(1123, doc.documentElement.scrollHeight));
  };

  const ownLogo = form.logo_data !== '' && form.logo_data !== LOGO_NONE;
  const hasLogo = form.logo_data !== LOGO_NONE;
  const logoSrc = ownLogo ? form.logo_data : standardLogo;
  const logoBtnStyle = (color: string): React.CSSProperties => ({
    display: 'flex', alignItems: 'center', gap: 6, padding: '8px 14px', borderRadius: 8,
    border: '1px solid var(--gray-200)', backgroundColor: 'var(--surface)', color,
    fontSize: 13, fontWeight: 600, cursor: 'pointer'
  });

  const handleLogoFile = async (file: File | undefined) => {
    if (!file) return;
    setMessage(null);
    if (!file.type.startsWith('image/')) {
      setMessage({ kind: 'err', text: t('billLayout.logoWrongType') });
      return;
    }
    try {
      const data = await prepareLogo(file);
      setForm(f => ({ ...f, logo_data: data }));
    } catch {
      setMessage({ kind: 'err', text: t('billLayout.logoFailed') });
    } finally {
      if (fileRef.current) fileRef.current.value = '';
    }
  };

  const handleSave = async () => {
    if (buildingId == null) return;
    setSaving(true);
    setMessage(null);
    try {
      await api.updateBillLayout(buildingId, form);
      setMessage({ kind: 'ok', text: t('billLayout.saved') });
    } catch (err: any) {
      setMessage({ kind: 'err', text: t('billLayout.saveFailed') + (err?.message ? `: ${err.message}` : '') });
    } finally {
      setSaving(false);
    }
  };

  const handleReset = () => {
    setForm(DEFAULT_LAYOUT);
  };

  if (!isOpen) return null;

  const labelStyle: React.CSSProperties = {
    display: 'block', marginBottom: '6px', fontSize: '13px', fontWeight: 600, color: 'var(--gray-700)'
  };
  const inputStyle: React.CSSProperties = {
    width: '100%', padding: '10px 12px', border: '1px solid var(--gray-200)',
    borderRadius: '8px', fontSize: '14px', outline: 'none', backgroundColor: 'var(--surface)', color: 'var(--gray-800)'
  };
  const helpStyle: React.CSSProperties = { fontSize: '11px', color: 'var(--gray-400)', margin: '4px 0 0 0' };
  const sectionStyle: React.CSSProperties = {
    border: '1px solid var(--gray-200)', borderRadius: 12, padding: 16, marginBottom: 16, backgroundColor: 'var(--surface)'
  };
  const sectionTitle = (icon: React.ReactNode, text: string) => (
    <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 14, fontWeight: 700, color: 'var(--gray-800)', marginBottom: 12 }}>
      {icon}{text}
    </div>
  );
  const segmented = <T extends string>(value: T, options: { value: T; label: string }[], onChange: (v: T) => void) => (
    <div style={{ display: 'inline-flex', border: '1px solid var(--gray-200)', borderRadius: 8, overflow: 'hidden' }}>
      {options.map(o => (
        <button
          key={o.value}
          type="button"
          onClick={() => onChange(o.value)}
          style={{
            padding: '7px 12px', fontSize: 13, fontWeight: 600, border: 'none', cursor: 'pointer',
            backgroundColor: value === o.value ? 'var(--brand)' : 'var(--surface)',
            color: value === o.value ? 'white' : 'var(--gray-600)'
          }}
        >
          {o.label}
        </button>
      ))}
    </div>
  );

  const formColumn = (
    <div style={{ opacity: loading ? 0.5 : 1, transition: 'opacity 0.2s' }}>
      {/* Building selector */}
      <div style={{ marginBottom: '16px' }}>
        <label style={labelStyle}>{t('billLayout.building')}</label>
        <select
          value={buildingId ?? ''}
          onChange={(e) => setBuildingId(e.target.value ? Number(e.target.value) : null)}
          style={inputStyle}
        >
          {eligibleBuildings.length === 0 && (
            <option value="">{t('billLayout.noBuildings')}</option>
          )}
          {eligibleBuildings.map(b => (
            <option key={b.id} value={b.id}>{b.name}</option>
          ))}
        </select>
      </div>

      {message && (
        <div style={{
          padding: '10px 14px', marginBottom: '16px', borderRadius: '8px',
          backgroundColor: message.kind === 'ok' ? 'rgba(16, 185, 129, 0.08)' : 'rgba(239, 68, 68, 0.08)',
          color: message.kind === 'ok' ? 'var(--emerald-600)' : 'var(--red-600)',
          border: `1px solid ${message.kind === 'ok' ? 'rgba(16, 185, 129, 0.2)' : 'rgba(239, 68, 68, 0.2)'}`,
          fontSize: '13px', fontWeight: 600
        }}>
          {message.text}
        </div>
      )}

      {/* Logo */}
      <div style={sectionStyle}>
        {sectionTitle(<ImageIcon size={16} style={{ color: 'var(--brand)' }} />, t('billLayout.logoSection'))}
        <div style={{ display: 'flex', gap: 14, alignItems: 'center', flexWrap: 'wrap' }}>
          <div
            onClick={() => fileRef.current?.click()}
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => { e.preventDefault(); handleLogoFile(e.dataTransfer.files?.[0]); }}
            style={{
              width: 180, height: 76, borderRadius: 10, cursor: 'pointer',
              border: `1px dashed ${hasLogo ? 'var(--gray-200)' : 'var(--gray-300)'}`,
              backgroundColor: hasLogo ? '#fff' : 'var(--gray-50)',
              display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 8
            }}
            title={t('billLayout.logoUpload')}
          >
            {hasLogo
              ? <img src={logoSrc} alt="" style={{ maxWidth: '100%', maxHeight: '100%', objectFit: 'contain' }} />
              : <span style={{ fontSize: 12, color: 'var(--gray-400)', textAlign: 'center' }}>{t('billLayout.logoDrop')}</span>}
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            <button type="button" onClick={() => fileRef.current?.click()} style={logoBtnStyle('var(--gray-700)')}>
              <Upload size={14} />{ownLogo ? t('billLayout.logoReplace') : t('billLayout.logoUploadOwn')}
            </button>
            {form.logo_data !== '' && (
              <button type="button" onClick={() => setForm({ ...form, logo_data: '' })} style={logoBtnStyle('var(--brand)')}>
                <RotateCcw size={14} />{t('billLayout.logoUseStandard')}
              </button>
            )}
            {form.logo_data !== LOGO_NONE && (
              <button type="button" onClick={() => setForm({ ...form, logo_data: LOGO_NONE })} style={logoBtnStyle('var(--red-600)')}>
                <Trash2 size={14} />{t('billLayout.logoNone')}
              </button>
            )}
          </div>
          <input
            ref={fileRef}
            type="file"
            accept="image/png,image/jpeg,image/svg+xml,image/webp"
            style={{ display: 'none' }}
            onChange={(e) => handleLogoFile(e.target.files?.[0])}
          />
        </div>
        <p style={helpStyle}>
          {form.logo_data === '' ? t('billLayout.logoStandardHint') + ' ' : ''}{t('billLayout.logoHelp')}
        </p>
        {hasLogo && (
          <div style={{ display: 'flex', gap: 20, flexWrap: 'wrap', marginTop: 12 }}>
            <div>
              <label style={labelStyle}>{t('billLayout.logoPosition')}</label>
              {segmented(form.logo_position, [
                { value: 'left', label: t('billLayout.logoLeft') },
                { value: 'right', label: t('billLayout.logoRight') },
              ], v => setForm({ ...form, logo_position: v }))}
            </div>
            <div>
              <label style={labelStyle}>{t('billLayout.logoSize')}</label>
              {segmented(form.logo_size, [
                { value: 'small', label: t('billLayout.logoSmall') },
                { value: 'medium', label: t('billLayout.logoMedium') },
                { value: 'large', label: t('billLayout.logoLarge') },
              ], v => setForm({ ...form, logo_size: v }))}
            </div>
          </div>
        )}
      </div>

      {/* Title & colour */}
      <div style={sectionStyle}>
        {sectionTitle(<Palette size={16} style={{ color: 'var(--brand)' }} />, t('billLayout.lookSection'))}
        <div style={{ display: 'grid', gridTemplateColumns: wide ? '1fr 170px' : '1fr', gap: '16px' }}>
          <div>
            <label style={labelStyle}>
              <FileText size={12} style={{ verticalAlign: 'middle', marginRight: 4 }} />
              {t('billLayout.titleField')}
            </label>
            <input
              type="text"
              value={form.title}
              onChange={(e) => setForm({ ...form, title: e.target.value })}
              placeholder={t('billLayout.titlePlaceholder')}
              style={inputStyle}
            />
            <p style={helpStyle}>{t('billLayout.titleHelp')}</p>
          </div>
          <div>
            <label style={labelStyle}>{t('billLayout.colorField')}</label>
            <div style={{ display: 'flex', gap: '8px', alignItems: 'center' }}>
              <input
                type="color"
                value={form.primary_color}
                onChange={(e) => setForm({ ...form, primary_color: e.target.value })}
                style={{ width: 44, height: 38, padding: 0, border: '1px solid var(--gray-200)', borderRadius: 8, cursor: 'pointer', background: 'var(--surface)' }}
              />
              <input
                type="text"
                value={form.primary_color}
                onChange={(e) => setForm({ ...form, primary_color: e.target.value })}
                style={{ ...inputStyle, flex: 1, fontSize: 13, fontFamily: 'monospace' }}
              />
            </div>
          </div>
        </div>
      </div>

      {/* Contact */}
      <div style={sectionStyle}>
        {sectionTitle(<Phone size={16} style={{ color: 'var(--brand)' }} />, t('billLayout.contactSection'))}
        <div style={{ display: 'grid', gridTemplateColumns: wide ? '1fr 1fr' : '1fr', gap: 12 }}>
          {([
            ['contact_phone', Phone, 'billLayout.contactPhone', '052 123 45 67'],
            ['contact_email', Mail, 'billLayout.contactEmail', 'info@beispiel.ch'],
            ['contact_website', Globe, 'billLayout.contactWebsite', 'www.beispiel.ch'],
            ['vat_number', Hash, 'billLayout.vatNumber', 'CHE-123.456.789 MWST'],
          ] as const).map(([key, Icon, label, placeholder]) => (
            <div key={key}>
              <label style={labelStyle}>
                <Icon size={12} style={{ verticalAlign: 'middle', marginRight: 4 }} />{t(label)}
              </label>
              <input
                type="text"
                value={form[key]}
                onChange={(e) => setForm({ ...form, [key]: e.target.value })}
                placeholder={placeholder}
                style={inputStyle}
              />
            </div>
          ))}
        </div>
        <p style={helpStyle}>{t('billLayout.contactHelp')}</p>
        <label style={{ display: 'flex', alignItems: 'center', gap: 10, marginTop: 14, cursor: 'pointer', fontSize: 13, color: 'var(--gray-700)', fontWeight: 600 }}>
          <input
            type="checkbox"
            checked={form.show_footer_line}
            onChange={(e) => setForm({ ...form, show_footer_line: e.target.checked })}
            style={{ width: 16, height: 16, accentColor: 'var(--brand)' }}
          />
          {t('billLayout.footerLine')}
        </label>
        <p style={{ ...helpStyle, marginLeft: 26 }}>{t('billLayout.footerLineHelp')}</p>
      </div>

      {/* Texts */}
      <div style={sectionStyle}>
        {sectionTitle(<FileText size={16} style={{ color: 'var(--brand)' }} />, t('billLayout.textSection'))}
        <div style={{ marginBottom: '16px' }}>
          <label style={labelStyle}>{t('billLayout.introField')}</label>
          <textarea
            value={form.intro_text}
            onChange={(e) => setForm({ ...form, intro_text: e.target.value })}
            placeholder={t('billLayout.introPlaceholder')}
            rows={3}
            style={{ ...inputStyle, fontSize: 13, resize: 'vertical', lineHeight: 1.5 }}
          />
          <p style={helpStyle}>{t('billLayout.introHelp')}</p>
        </div>
        <div>
          <label style={labelStyle}>{t('billLayout.footerField')}</label>
          <textarea
            value={form.footer_text}
            onChange={(e) => setForm({ ...form, footer_text: e.target.value })}
            placeholder={t('billLayout.footerPlaceholder')}
            rows={3}
            style={{ ...inputStyle, fontSize: 13, resize: 'vertical', lineHeight: 1.5 }}
          />
          <p style={helpStyle}>{t('billLayout.footerHelp')}</p>
        </div>
      </div>

      {/* QR-page note */}
      <div style={{
        padding: '12px 14px', backgroundColor: 'var(--amber-50)',
        border: '1px solid var(--amber-200)', borderRadius: '8px',
        display: 'flex', gap: '10px', alignItems: 'flex-start'
      }}>
        <Info size={16} style={{ color: 'var(--amber-700)', marginTop: 2, flexShrink: 0 }} />
        <p style={{ margin: 0, fontSize: '12px', color: 'var(--amber-800)', lineHeight: 1.5 }}>
          {t('billLayout.qrPageNote')}
        </p>
      </div>
    </div>
  );

  const previewColumn = (
    <div style={{
      borderRadius: 10, border: '1px solid var(--gray-200)', overflow: 'hidden',
      backgroundColor: 'var(--gray-100)', display: 'flex', flexDirection: 'column',
      minHeight: wide ? 0 : 420, height: wide ? '100%' : 'auto'
    }}>
      <div style={{
        padding: '8px 12px', fontSize: 12, color: 'var(--gray-500)', borderBottom: '1px solid var(--gray-200)',
        fontWeight: 600, display: 'flex', alignItems: 'center', justifyContent: 'space-between'
      }}>
        <span>{t('billLayout.previewLive')}</span>
        {previewBusy && <Loader size={13} style={{ animation: 'bl-spin 1s linear infinite' }} />}
      </div>
      <div ref={previewBoxRef} style={{ flex: 1, overflow: 'auto', padding: 12 }}>
        <div style={{
          width: A4_WIDTH_PX * previewScale, height: previewHeight * previewScale,
          margin: '0 auto', boxShadow: '0 2px 10px rgba(0,0,0,0.12)', backgroundColor: '#fff', overflow: 'hidden'
        }}>
          {previewHtml ? (
            <iframe
              ref={iframeRef}
              title={t('billLayout.preview')}
              srcDoc={previewHtml}
              sandbox="allow-same-origin"
              onLoad={handlePreviewLoad}
              style={{
                width: A4_WIDTH_PX, height: previewHeight, border: 'none', background: '#fff',
                transform: `scale(${previewScale})`, transformOrigin: 'top left', pointerEvents: 'none'
              }}
            />
          ) : (
            <div style={{ padding: 24, fontSize: 12, color: 'var(--gray-400)' }}>{t('billLayout.previewLoading')}</div>
          )}
        </div>
      </div>
    </div>
  );

  return (
    <div style={{
      position: 'fixed', top: 0, left: 0, right: 0, bottom: 0,
      backgroundColor: 'rgba(0,0,0,0.5)',
      display: 'flex', alignItems: 'center', justifyContent: 'center',
      zIndex: 1000, padding: wide ? '20px' : '8px'
    }}>
      <div style={{
        backgroundColor: 'var(--surface)', borderRadius: '14px',
        maxWidth: '1240px', width: '100%', height: wide ? '92vh' : 'auto', maxHeight: wide ? '92vh' : '96vh',
        display: 'flex', flexDirection: 'column',
        boxShadow: '0 25px 50px -12px rgba(0,0,0,0.25)'
      }}>
        {/* Header */}
        <div style={{
          padding: wide ? '18px 24px' : '14px 16px', borderBottom: '1px solid var(--gray-100)',
          display: 'flex', justifyContent: 'space-between', alignItems: 'center'
        }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
            <div style={{
              width: '38px', height: '38px', borderRadius: '10px', flexShrink: 0,
              background: 'var(--brand)',
              display: 'flex', alignItems: 'center', justifyContent: 'center'
            }}>
              <Palette size={18} color="white" />
            </div>
            <div>
              <h2 style={{ fontSize: '18px', fontWeight: 700, margin: 0, color: 'var(--gray-800)' }}>
                {t('billLayout.title')}
              </h2>
              {wide && (
                <p style={{ fontSize: '12px', color: 'var(--gray-400)', margin: 0 }}>
                  {t('billLayout.subtitle')}
                </p>
              )}
            </div>
          </div>
          <button
            onClick={onClose}
            style={{
              width: 32, height: 32, borderRadius: 8,
              border: 'none', backgroundColor: 'var(--gray-100)', color: 'var(--gray-500)',
              cursor: 'pointer', display: 'flex', alignItems: 'center', justifyContent: 'center'
            }}
          >
            <X size={16} />
          </button>
        </div>

        {/* Body */}
        {wide ? (
          <div style={{ flex: 1, minHeight: 0, display: 'grid', gridTemplateColumns: 'minmax(0, 1fr) minmax(0, 1fr)', gap: 20, padding: 20 }}>
            <div style={{ overflowY: 'auto', paddingRight: 4 }}>{formColumn}</div>
            {previewColumn}
          </div>
        ) : (
          <div style={{ padding: 16, overflowY: 'auto', flex: 1 }}>
            {formColumn}
            <div style={{ marginTop: 16 }}>{previewColumn}</div>
          </div>
        )}

        {/* Footer */}
        <div style={{
          padding: wide ? '14px 24px' : '12px 16px', borderTop: '1px solid var(--gray-100)',
          display: 'flex', justifyContent: 'space-between', gap: 12, flexWrap: 'wrap',
          backgroundColor: 'var(--neutral-50)', borderRadius: '0 0 14px 14px'
        }}>
          <button
            onClick={handleReset}
            style={{
              padding: wide ? '10px 18px' : '10px 4px', backgroundColor: wide ? 'var(--surface)' : 'transparent', color: 'var(--gray-500)',
              border: wide ? '1px solid var(--gray-200)' : 'none', borderRadius: 10, cursor: 'pointer',
              fontSize: 13, fontWeight: 600
            }}
          >
            {t('billLayout.reset')}
          </button>
          <div style={{ display: 'flex', gap: 10 }}>
            <button
              onClick={onClose}
              style={{
                padding: '10px 18px', backgroundColor: 'var(--surface)', color: 'var(--gray-700)',
                border: '1px solid var(--gray-200)', borderRadius: 10, cursor: 'pointer',
                fontSize: 13, fontWeight: 600
              }}
            >
              {t('common.close')}
            </button>
            <button
              onClick={handleSave}
              disabled={saving || buildingId == null}
              style={{
                padding: '10px 18px',
                background: saving ? 'var(--gray-300)' : 'var(--brand)',
                color: 'white', border: 'none', borderRadius: 10,
                cursor: saving || buildingId == null ? 'not-allowed' : 'pointer',
                fontSize: 13, fontWeight: 700,
                display: 'flex', alignItems: 'center', gap: 6
              }}
            >
              <Save size={14} />
              {saving ? t('common.saving') : t('common.save')}
            </button>
          </div>
        </div>
      </div>
      <style>{`@keyframes bl-spin { from { transform: rotate(0deg); } to { transform: rotate(360deg); } }`}</style>
    </div>
  );
}
