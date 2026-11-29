import { X, Building, Home, FileText } from 'lucide-react';
import { useTranslation } from '../../../i18n';
import InfoTip from '../../ui/InfoTip';
import { getAvailableBuildings } from '../utils/buildingUtils';
import LegoApartmentBuilder from './apartments/LegoApartmentBuilder';
import type { Building as BuildingType } from '../../../types';

interface BuildingFormModalProps {
  editingBuilding: BuildingType | null;
  formData: Partial<BuildingType>;
  setFormData: (data: Partial<BuildingType>) => void;
  buildings: BuildingType[];
  onSubmit: (e: React.FormEvent) => void;
  onClose: () => void;
  isMobile: boolean;
}

export default function BuildingFormModal({
  editingBuilding,
  formData,
  setFormData,
  buildings,
  onSubmit,
  onClose,
  isMobile
}: BuildingFormModalProps) {
  const { t } = useTranslation();
  const availableBuildings = getAvailableBuildings(buildings, editingBuilding?.id);

  const toggleGroupBuilding = (buildingId: number) => {
    const current = formData.group_buildings || [];
    if (current.includes(buildingId)) {
      setFormData({
        ...formData,
        group_buildings: current.filter(id => id !== buildingId)
      });
    } else {
      setFormData({
        ...formData,
        group_buildings: [...current, buildingId]
      });
    }
  };

  return (
    <div style={{
      position: 'fixed',
      top: 0,
      left: 0,
      right: 0,
      bottom: 0,
      backgroundColor: 'rgba(0,0,0,0.4)',
      display: 'flex',
      alignItems: 'center',
      justifyContent: 'center',
      zIndex: 1000,
      padding: '15px',
      backdropFilter: 'blur(4px)'
    }}>
      <div
        className="modal-content"
        style={{
          backgroundColor: 'var(--gray-50)',
          borderRadius: '16px',
          padding: 0,
          width: '95%',
          maxWidth: '1200px',
          maxHeight: '90vh',
          overflow: 'hidden',
          boxShadow: '0 20px 60px rgba(0,0,0,0.15)',
          display: 'flex',
          flexDirection: 'column'
        }}
      >
        {/* Header */}
        <div style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          padding: isMobile ? '16px 20px' : '20px 30px',
          backgroundColor: 'var(--surface)',
          borderBottom: '1px solid var(--neutral-150)'
        }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
            <div style={{
              width: '36px',
              height: '36px',
              borderRadius: '10px',
              background: 'var(--brand)',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center'
            }}>
              <Building size={18} color="white" />
            </div>
            <h2 style={{
              fontSize: isMobile ? '18px' : '20px',
              fontWeight: '700',
              color: 'var(--gray-800)',
              margin: 0
            }}>
              {editingBuilding ? t('buildings.editBuilding') : t('buildings.addBuilding')}
            </h2>
          </div>
          <button
            onClick={onClose}
            style={{
              width: '32px',
              height: '32px',
              borderRadius: '8px',
              border: 'none',
              backgroundColor: 'var(--gray-100)',
              cursor: 'pointer',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              transition: 'background-color 0.2s'
            }}
            onMouseEnter={(e) => { e.currentTarget.style.backgroundColor = 'var(--gray-200)'; }}
            onMouseLeave={(e) => { e.currentTarget.style.backgroundColor = 'var(--gray-100)'; }}
          >
            <X size={18} color="#6b7280" />
          </button>
        </div>

        {/* Scrollable body */}
        <div style={{
          overflow: 'auto',
          padding: isMobile ? '20px' : '24px 30px',
          flex: 1
        }}>
          <form onSubmit={onSubmit} id="building-form">
            {/* Name field */}
            <div style={{ marginBottom: '20px' }}>
              <label style={labelStyle}>{t('common.name')} *</label>
              <input
                type="text"
                required
                value={formData.name}
                onChange={(e) => setFormData({ ...formData, name: e.target.value })}
                style={inputStyle(isMobile)}
                onFocus={(e) => { e.currentTarget.style.borderColor = 'var(--brand)'; e.currentTarget.style.boxShadow = '0 0 0 3px rgba(13, 96, 115,0.1)'; }}
                onBlur={(e) => { e.currentTarget.style.borderColor = 'var(--gray-200)'; e.currentTarget.style.boxShadow = 'none'; }}
              />
            </div>

            {/* Group toggle */}
            <div style={{
              marginBottom: '20px',
              padding: '14px 16px',
              backgroundColor: 'var(--surface)',
              borderRadius: '10px',
              border: '1px solid var(--gray-200)'
            }}>
              <label style={{
                display: 'flex',
                alignItems: 'center',
                gap: '10px',
                cursor: 'pointer'
              }}>
                <div style={{
                  width: '20px',
                  height: '20px',
                  borderRadius: '6px',
                  border: `2px solid ${formData.is_group ? 'var(--brand)' : 'var(--gray-300)'}`,
                  backgroundColor: formData.is_group ? 'var(--brand)' : 'transparent',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  transition: 'all 0.2s',
                  flexShrink: 0
                }}>
                  {formData.is_group && (
                    <svg width="12" height="12" viewBox="0 0 12 12" fill="none">
                      <path d="M2 6L5 9L10 3" stroke="white" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/>
                    </svg>
                  )}
                </div>
                <input
                  type="checkbox"
                  checked={formData.is_group}
                  onChange={(e) => setFormData({ ...formData, is_group: e.target.checked })}
                  style={{ display: 'none' }}
                />
                <span style={{ fontWeight: '600', fontSize: '14px', color: 'var(--gray-800)' }}>
                  {t('buildings.isComplex')}
                </span>
                <InfoTip term="complex" />
              </label>
            </div>

            {/* Group building selection */}
            {formData.is_group && (
              <div style={{
                marginBottom: '20px',
                padding: '16px',
                backgroundColor: 'var(--surface)',
                borderRadius: '10px',
                border: '1px solid var(--gray-200)'
              }}>
                <label style={{ ...labelStyle, marginBottom: '12px' }}>
                  {t('buildings.selectBuildings')}
                </label>
                {availableBuildings.length === 0 ? (
                  <p style={{ color: 'var(--gray-400)', fontSize: '14px', margin: 0 }}>
                    {t('buildings.noAvailableBuildings')}
                  </p>
                ) : (
                  <div style={{
                    display: 'flex',
                    flexDirection: 'column',
                    gap: '4px',
                    maxHeight: '200px',
                    overflowY: 'auto'
                  }}>
                    {availableBuildings.map(b => (
                      <label
                        key={b.id}
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          gap: '10px',
                          cursor: 'pointer',
                          padding: '8px 10px',
                          borderRadius: '8px',
                          transition: 'background-color 0.15s'
                        }}
                        onMouseEnter={(e) => { e.currentTarget.style.backgroundColor = 'var(--gray-50)'; }}
                        onMouseLeave={(e) => { e.currentTarget.style.backgroundColor = 'transparent'; }}
                      >
                        <div style={{
                          width: '18px',
                          height: '18px',
                          borderRadius: '5px',
                          border: `2px solid ${(formData.group_buildings || []).includes(b.id) ? 'var(--brand)' : 'var(--gray-300)'}`,
                          backgroundColor: (formData.group_buildings || []).includes(b.id) ? 'var(--brand)' : 'transparent',
                          display: 'flex',
                          alignItems: 'center',
                          justifyContent: 'center',
                          transition: 'all 0.2s',
                          flexShrink: 0
                        }}>
                          {(formData.group_buildings || []).includes(b.id) && (
                            <svg width="10" height="10" viewBox="0 0 12 12" fill="none">
                              <path d="M2 6L5 9L10 3" stroke="white" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/>
                            </svg>
                          )}
                        </div>
                        <input
                          type="checkbox"
                          checked={(formData.group_buildings || []).includes(b.id)}
                          onChange={() => toggleGroupBuilding(b.id)}
                          style={{ display: 'none' }}
                        />
                        <span style={{ fontSize: '14px', color: 'var(--gray-700)' }}>{b.name}</span>
                      </label>
                    ))}
                  </div>
                )}
              </div>
            )}

            {!formData.is_group && (
              <>
                {/* Address section */}
                <div style={{
                  marginBottom: '20px',
                  padding: '16px',
                  backgroundColor: 'var(--surface)',
                  borderRadius: '10px',
                  border: '1px solid var(--gray-200)'
                }}>
                  <label style={{ ...labelStyle, marginBottom: '12px' }}>
                    {t('common.address')}
                  </label>
                  <input
                    type="text"
                    value={formData.address_street}
                    onChange={(e) =>
                      setFormData({ ...formData, address_street: e.target.value })
                    }
                    placeholder={t('users.street')}
                    style={{ ...inputStyle(isMobile), marginBottom: '8px' }}
                    onFocus={(e) => { e.currentTarget.style.borderColor = 'var(--brand)'; e.currentTarget.style.boxShadow = '0 0 0 3px rgba(13, 96, 115,0.1)'; }}
                    onBlur={(e) => { e.currentTarget.style.borderColor = 'var(--gray-200)'; e.currentTarget.style.boxShadow = 'none'; }}
                  />
                  <div style={{
                    display: 'grid',
                    gridTemplateColumns: isMobile ? '1fr' : '1fr 2fr',
                    gap: '8px'
                  }}>
                    <input
                      type="text"
                      value={formData.address_zip}
                      onChange={(e) =>
                        setFormData({ ...formData, address_zip: e.target.value })
                      }
                      placeholder={t('users.zip')}
                      style={inputStyle(isMobile)}
                      onFocus={(e) => { e.currentTarget.style.borderColor = 'var(--brand)'; e.currentTarget.style.boxShadow = '0 0 0 3px rgba(13, 96, 115,0.1)'; }}
                      onBlur={(e) => { e.currentTarget.style.borderColor = 'var(--gray-200)'; e.currentTarget.style.boxShadow = 'none'; }}
                    />
                    <input
                      type="text"
                      value={formData.address_city}
                      onChange={(e) =>
                        setFormData({ ...formData, address_city: e.target.value })
                      }
                      placeholder={t('users.city')}
                      style={inputStyle(isMobile)}
                      onFocus={(e) => { e.currentTarget.style.borderColor = 'var(--brand)'; e.currentTarget.style.boxShadow = '0 0 0 3px rgba(13, 96, 115,0.1)'; }}
                      onBlur={(e) => { e.currentTarget.style.borderColor = 'var(--gray-200)'; e.currentTarget.style.boxShadow = 'none'; }}
                    />
                  </div>
                </div>

                {/* Apartment Management Toggle */}
                <div style={{
                  marginBottom: '20px',
                  padding: '14px 16px',
                  backgroundColor: 'var(--surface)',
                  borderRadius: '10px',
                  border: '1px solid var(--gray-200)'
                }}>
                  <label style={{
                    display: 'flex',
                    alignItems: 'center',
                    gap: '10px',
                    cursor: 'pointer'
                  }}>
                    <div style={{
                      width: '20px',
                      height: '20px',
                      borderRadius: '6px',
                      border: `2px solid ${formData.has_apartments ? 'var(--brand)' : 'var(--gray-300)'}`,
                      backgroundColor: formData.has_apartments ? 'var(--brand)' : 'transparent',
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      transition: 'all 0.2s',
                      flexShrink: 0
                    }}>
                      {formData.has_apartments && (
                        <svg width="12" height="12" viewBox="0 0 12 12" fill="none">
                          <path d="M2 6L5 9L10 3" stroke="white" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/>
                        </svg>
                      )}
                    </div>
                    <input
                      type="checkbox"
                      checked={formData.has_apartments}
                      onChange={(e) =>
                        setFormData({
                          ...formData,
                          has_apartments: e.target.checked,
                          floors_config: e.target.checked ? formData.floors_config : []
                        })
                      }
                      style={{ display: 'none' }}
                    />
                    <div>
                      <div style={{ fontWeight: '600', fontSize: '14px', color: 'var(--gray-800)' }}>
                        <Home size={14} style={{ marginRight: '6px', verticalAlign: '-2px' }} />
                        {t('buildings.apartmentConfig.enable')}
                      </div>
                      <div style={{ fontSize: '12px', color: 'var(--gray-500)', marginTop: '2px' }}>
                        {t('buildings.apartmentConfig.enableDescription')}
                      </div>
                    </div>
                  </label>
                  {!formData.has_apartments && (
                    <p style={{
                      fontSize: '11px',
                      color: 'var(--gray-400)',
                      marginTop: '8px',
                      marginLeft: '30px',
                      fontStyle: 'italic',
                      margin: '8px 0 0 30px'
                    }}>
                      {t('buildings.apartmentConfig.singleFamilyHint')}
                    </p>
                  )}
                </div>

                {/* LEGO-Style Apartment Builder */}
                {formData.has_apartments && (
                  <LegoApartmentBuilder
                    formData={formData}
                    setFormData={setFormData}
                    isMobile={isMobile}
                  />
                )}
              </>
            )}

            {/* Notes */}
            <div style={{
              marginBottom: '0',
              padding: '16px',
              backgroundColor: 'var(--surface)',
              borderRadius: '10px',
              border: '1px solid var(--gray-200)'
            }}>
              <label style={{ ...labelStyle, display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '10px' }}>
                <FileText size={14} color="#6b7280" />
                {t('common.notes')}
              </label>
              <textarea
                value={formData.notes}
                onChange={(e) => setFormData({ ...formData, notes: e.target.value })}
                rows={3}
                style={{
                  ...inputStyle(isMobile),
                  fontFamily: 'inherit',
                  resize: 'vertical',
                  minHeight: '80px'
                }}
                onFocus={(e) => { e.currentTarget.style.borderColor = 'var(--brand)'; e.currentTarget.style.boxShadow = '0 0 0 3px rgba(13, 96, 115,0.1)'; }}
                onBlur={(e) => { e.currentTarget.style.borderColor = 'var(--gray-200)'; e.currentTarget.style.boxShadow = 'none'; }}
              />
            </div>
          </form>
        </div>

        {/* Footer buttons */}
        <div style={{
          display: 'flex',
          flexDirection: isMobile ? 'column' : 'row',
          gap: '10px',
          padding: isMobile ? '16px 20px' : '16px 30px',
          backgroundColor: 'var(--surface)',
          borderTop: '1px solid var(--neutral-150)'
        }}>
          <button
            type="submit"
            form="building-form"
            style={{
              flex: 1,
              padding: '12px 24px',
              background: 'var(--brand)',
              color: 'white',
              border: 'none',
              borderRadius: '10px',
              fontSize: '14px',
              fontWeight: '600',
              cursor: 'pointer',
              transition: 'all 0.2s',
              boxShadow: '0 2px 8px rgba(13, 96, 115, 0.3)'
            }}
            onMouseEnter={(e) => { e.currentTarget.style.boxShadow = '0 4px 12px rgba(13, 96, 115, 0.4)'; e.currentTarget.style.transform = 'translateY(-1px)'; }}
            onMouseLeave={(e) => { e.currentTarget.style.boxShadow = '0 2px 8px rgba(13, 96, 115, 0.3)'; e.currentTarget.style.transform = 'translateY(0)'; }}
          >
            {editingBuilding ? t('common.update') : t('common.create')}
          </button>
          <button
            type="button"
            onClick={onClose}
            style={{
              flex: isMobile ? 1 : 'none',
              padding: '12px 24px',
              backgroundColor: 'var(--surface)',
              color: 'var(--gray-500)',
              border: '1px solid var(--gray-200)',
              borderRadius: '10px',
              fontSize: '14px',
              fontWeight: '600',
              cursor: 'pointer',
              transition: 'all 0.2s'
            }}
            onMouseEnter={(e) => { e.currentTarget.style.backgroundColor = 'var(--gray-50)'; e.currentTarget.style.borderColor = 'var(--gray-300)'; }}
            onMouseLeave={(e) => { e.currentTarget.style.backgroundColor = 'var(--surface)'; e.currentTarget.style.borderColor = 'var(--gray-200)'; }}
          >
            {t('common.cancel')}
          </button>
        </div>
      </div>
    </div>
  );
}

// ─── Shared styles ──────────────────────────────────────────────────

const labelStyle: React.CSSProperties = {
  display: 'block',
  marginBottom: '8px',
  fontWeight: '600',
  fontSize: '13px',
  color: 'var(--gray-700)',
  letterSpacing: '0.01em'
};

const inputStyle = (isMobile: boolean): React.CSSProperties => ({
  width: '100%',
  padding: '10px 12px',
  border: '1px solid #e5e7eb',
  borderRadius: '8px',
  fontSize: isMobile ? '16px' : '14px',
  color: 'var(--fg-1f2937)',
  backgroundColor: 'var(--surface)',
  transition: 'border-color 0.2s, box-shadow 0.2s',
  outline: 'none'
});
