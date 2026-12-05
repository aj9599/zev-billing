import { X, Home, Calendar, CreditCard, Building, Info, User, Shield, Send } from 'lucide-react';
import type { User as UserType, Building as BuildingType } from '../../types';
import { getAvailableApartments } from './utils/userUtils';

interface UserFormModalProps {
  formData: Partial<UserType>;
  setFormData: (data: Partial<UserType>) => void;
  editingUser: UserType | null;
  buildings: BuildingType[];
  onSubmit: (e: React.FormEvent) => void;
  onClose: () => void;
  /** «Invite to the tenant portal» option shown when creating a tenant. */
  invite?: { available: boolean; reason?: string; checked: boolean; onChange: (v: boolean) => void };
  t: (key: string) => string;
}

export default function UserFormModal({
  formData,
  setFormData,
  editingUser,
  buildings,
  onSubmit,
  onClose,
  invite,
  t
}: UserFormModalProps) {
  const availableApartments = getAvailableApartments(
    formData.building_id,
    buildings,
    [],
    editingUser?.id
  );

  return (
    <div style={{
      position: 'fixed', top: 0, left: 0, right: 0, bottom: 0,
      backgroundColor: 'rgba(0,0,0,0.4)', display: 'flex', alignItems: 'center', justifyContent: 'center', zIndex: 1000,
      padding: '15px',
      backdropFilter: 'blur(4px)'
    }}>
      <div className="modal-content" style={{
        backgroundColor: 'var(--gray-50)', borderRadius: '16px', padding: 0,
        width: '90%', maxWidth: '600px', maxHeight: '90vh', overflow: 'hidden',
        boxShadow: '0 20px 60px rgba(0,0,0,0.15)',
        display: 'flex', flexDirection: 'column'
      }}>
        {/* Header */}
        <div style={{
          display: 'flex', justifyContent: 'space-between', alignItems: 'center',
          padding: '20px 24px',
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
              <User size={18} color="white" />
            </div>
            <h2 style={{ fontSize: '20px', fontWeight: '700', color: 'var(--gray-800)', margin: 0 }}>
              {editingUser ? t('users.editUser') : t('users.addUser')}
            </h2>
          </div>
          <button
            onClick={onClose}
            style={{
              width: '32px', height: '32px', borderRadius: '8px', border: 'none',
              backgroundColor: 'var(--gray-100)', cursor: 'pointer',
              display: 'flex', alignItems: 'center', justifyContent: 'center',
              transition: 'background-color 0.2s'
            }}
            onMouseEnter={(e) => { e.currentTarget.style.backgroundColor = 'var(--gray-200)'; }}
            onMouseLeave={(e) => { e.currentTarget.style.backgroundColor = 'var(--gray-100)'; }}
          >
            <X size={18} color="#6b7280" />
          </button>
        </div>

        {/* Scrollable body */}
        <div style={{ overflow: 'auto', padding: '20px 24px', flex: 1 }}>
          <form onSubmit={onSubmit} id="user-form">
            {/* User Type Selection */}
            <div style={{
              marginBottom: '16px', padding: '16px',
              backgroundColor: 'var(--surface)', borderRadius: '10px', border: '1px solid var(--gray-200)'
            }}>
              <label style={labelStyle}>{t('users.userType')} *</label>
              <div style={{ display: 'flex', gap: '10px', marginTop: '8px' }}>
                <TypeCard
                  selected={formData.user_type === 'regular'}
                  onClick={() => setFormData({ ...formData, user_type: 'regular' })}
                  icon={<User size={16} />}
                  label={t('users.regular')}
                  color="#10b981"
                />
                <TypeCard
                  selected={formData.user_type === 'administration'}
                  onClick={() => setFormData({ ...formData, user_type: 'administration' })}
                  icon={<Shield size={16} />}
                  label={t('users.administration')}
                  color="#0d6073"
                />
              </div>
            </div>

            {/* Active Status */}
            <div style={{
              marginBottom: '16px', padding: '14px 16px',
              backgroundColor: 'var(--surface)', borderRadius: '10px', border: '1px solid var(--gray-200)'
            }}>
              <label style={{ display: 'flex', alignItems: 'center', gap: '10px', cursor: 'pointer' }}>
                <CustomCheckbox
                  checked={!!formData.is_active}
                  onChange={(checked) => setFormData({ ...formData, is_active: checked })}
                />
                <div>
                  <div style={{ fontWeight: '600', fontSize: '14px', color: 'var(--gray-800)' }}>{t('users.activeUser')}</div>
                  <div style={{ fontSize: '12px', color: 'var(--gray-400)', marginTop: '2px' }}>{t('users.inactiveUserNote')}</div>
                </div>
              </label>
            </div>

            {/* Basic Information */}
            <div style={{
              marginBottom: '16px', padding: '16px',
              backgroundColor: 'var(--surface)', borderRadius: '10px', border: '1px solid var(--gray-200)'
            }}>
              <label style={{ ...labelStyle, marginBottom: '12px' }}>{t('users.firstName')} & {t('users.lastName')}</label>
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '10px' }}>
                <div>
                  <input type="text" required value={formData.first_name}
                    onChange={(e) => setFormData({ ...formData, first_name: e.target.value })}
                    placeholder={t('users.firstName')}
                    style={inputStyle}
                    onFocus={focusHandler} onBlur={blurHandler}
                  />
                </div>
                <div>
                  <input type="text" required value={formData.last_name}
                    onChange={(e) => setFormData({ ...formData, last_name: e.target.value })}
                    placeholder={t('users.lastName')}
                    style={inputStyle}
                    onFocus={focusHandler} onBlur={blurHandler}
                  />
                </div>
              </div>

              <div style={{ marginTop: '10px' }}>
                <input type="email" required value={formData.email}
                  onChange={(e) => setFormData({ ...formData, email: e.target.value })}
                  placeholder={t('common.email') + ' *'}
                  style={inputStyle}
                  onFocus={focusHandler} onBlur={blurHandler}
                />
              </div>
              <div style={{ marginTop: '10px' }}>
                <input type="tel" value={formData.phone}
                  onChange={(e) => setFormData({ ...formData, phone: e.target.value })}
                  placeholder={t('common.phone')}
                  style={inputStyle}
                  onFocus={focusHandler} onBlur={blurHandler}
                />
              </div>
              {invite && !editingUser && formData.user_type === 'regular' && (
                <label style={{
                  display: 'flex', alignItems: 'flex-start', gap: '10px', marginTop: '12px',
                  padding: '10px 12px', borderRadius: '10px',
                  backgroundColor: 'var(--gray-50)', border: '1px solid var(--gray-200)',
                  cursor: invite.available ? 'pointer' : 'default',
                  opacity: invite.available ? 1 : 0.75
                }}>
                  <input type="checkbox" checked={invite.available && invite.checked} disabled={!invite.available}
                    onChange={(e) => invite.onChange(e.target.checked)}
                    style={{ marginTop: '3px', accentColor: 'var(--brand)' }} />
                  <span style={{ fontSize: '13px', color: 'var(--gray-700)', lineHeight: 1.45 }}>
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: '6px', fontWeight: 600 }}>
                      <Send size={13} /> {t('users.portalInvite.onCreate')}
                    </span>
                    <span style={{ display: 'block', color: 'var(--gray-500)', fontSize: '12px', marginTop: '2px' }}>
                      {invite.available ? t('users.portalInvite.onCreateHint') : invite.reason}
                    </span>
                  </span>
                </label>
              )}
            </div>

            {/* Building Assignment - Only for Regular Users */}
            {formData.user_type === 'regular' && (
              <>
                {/* Building + Apartment */}
                <div style={{
                  marginBottom: '16px', padding: '16px',
                  backgroundColor: 'var(--surface)', borderRadius: '10px', border: '1px solid var(--gray-200)'
                }}>
                  <label style={{ ...labelStyle, display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '12px' }}>
                    <Building size={14} color="#0d6073" />
                    {t('users.building')}
                  </label>
                  <select value={formData.building_id || ''} onChange={(e) => {
                    const buildingId = e.target.value ? parseInt(e.target.value) : undefined;
                    setFormData({ ...formData, building_id: buildingId, apartment_unit: '' });
                  }}
                    style={selectStyle}
                    onFocus={focusHandler} onBlur={blurHandler}
                  >
                    <option value="">{t('users.selectBuilding')}</option>
                    {buildings.filter(b => !b.is_group).map(b => <option key={b.id} value={b.id}>{b.name}</option>)}
                  </select>
                  <div style={{ fontSize: '12px', color: 'var(--gray-400)', marginTop: '6px' }}>
                    {t('users.canChargeAnywhere')}
                  </div>

                  {/* Apartment Selection */}
                  {formData.building_id && buildings.find(b => b.id === formData.building_id)?.has_apartments && (
                    <div style={{
                      marginTop: '14px',
                      padding: '14px',
                      backgroundColor: 'var(--green-50)',
                      borderRadius: '8px',
                      borderLeft: '3px solid var(--green-500)'
                    }}>
                      <label style={{
                        display: 'flex', alignItems: 'center', gap: '6px',
                        marginBottom: '8px', fontWeight: '600', fontSize: '13px', color: 'var(--green-700)'
                      }}>
                        <Home size={14} />
                        {t('users.apartmentUnit')} *
                      </label>
                      <select
                        value={formData.apartment_unit || ''}
                        onChange={(e) => setFormData({ ...formData, apartment_unit: e.target.value })}
                        required
                        style={{
                          ...selectStyle,
                          borderColor: 'var(--green-200)',
                          backgroundColor: 'var(--surface)'
                        }}
                        onFocus={(e) => { e.currentTarget.style.borderColor = 'var(--green-500)'; e.currentTarget.style.boxShadow = '0 0 0 3px rgba(34,197,94,0.1)'; }}
                        onBlur={(e) => { e.currentTarget.style.borderColor = 'var(--green-200)'; e.currentTarget.style.boxShadow = 'none'; }}
                      >
                        <option value="">{t('users.selectApartment')}</option>
                        {availableApartments.map(apt => (
                          <option key={apt} value={apt}>{apt}</option>
                        ))}
                        {editingUser?.apartment_unit && formData.apartment_unit === editingUser.apartment_unit && (
                          <option value={editingUser.apartment_unit}>{editingUser.apartment_unit} ({t('users.current')})</option>
                        )}
                      </select>
                      <div style={{
                        marginTop: '8px', fontSize: '12px', color: 'var(--green-700)', lineHeight: '1.5',
                        display: 'flex', alignItems: 'flex-start', gap: '6px'
                      }}>
                        <Info size={14} style={{ flexShrink: 0, marginTop: '1px' }} />
                        <span>{t('users.apartmentExplanation')}</span>
                      </div>
                    </div>
                  )}
                </div>

                {/* Rent Period */}
                <div style={{
                  marginBottom: '16px', padding: '16px',
                  backgroundColor: 'var(--surface)', borderRadius: '10px', border: '1px solid var(--gray-200)'
                }}>
                  <label style={{
                    ...labelStyle,
                    display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '12px'
                  }}>
                    <Calendar size={14} color="#f59e0b" />
                    {t('users.rentPeriod')} *
                  </label>

                  <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '10px' }}>
                    <div>
                      <label style={{ display: 'block', marginBottom: '4px', fontSize: '12px', color: 'var(--gray-500)', fontWeight: '500' }}>
                        {t('users.startDate')} *
                      </label>
                      <input
                        type="date" required
                        value={formData.rent_start_date || ''}
                        onChange={(e) => setFormData({ ...formData, rent_start_date: e.target.value })}
                        style={inputStyle}
                        onFocus={focusHandler} onBlur={blurHandler}
                      />
                    </div>
                    <div>
                      <label style={{ display: 'block', marginBottom: '4px', fontSize: '12px', color: 'var(--gray-500)', fontWeight: '500' }}>
                        {t('users.endDate')}
                      </label>
                      <input
                        type="date"
                        value={formData.rent_end_date || ''}
                        onChange={(e) => setFormData({ ...formData, rent_end_date: e.target.value })}
                        placeholder="2099-01-01"
                        style={inputStyle}
                        onFocus={focusHandler} onBlur={blurHandler}
                      />
                    </div>
                  </div>
                  <div style={{
                    marginTop: '10px', fontSize: '12px', color: 'var(--amber-800)', lineHeight: '1.5',
                    display: 'flex', alignItems: 'flex-start', gap: '6px',
                    padding: '10px', backgroundColor: 'var(--amber-50)', borderRadius: '6px'
                  }}>
                    <Info size={14} style={{ flexShrink: 0, marginTop: '1px' }} />
                    <span>{t('users.rentPeriodExplanation')}</span>
                  </div>
                </div>

                {/* RFID Card IDs */}
                <div style={{
                  marginBottom: '16px', padding: '16px',
                  backgroundColor: 'var(--surface)', borderRadius: '10px', border: '1px solid var(--gray-200)'
                }}>
                  <label style={{ ...labelStyle, display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '10px' }}>
                    <CreditCard size={14} color="#0d6073" />
                    {t('users.rfidCardIds')}
                  </label>
                  <input
                    type="text"
                    value={formData.charger_ids || ''}
                    onChange={(e) => setFormData({ ...formData, charger_ids: e.target.value })}
                    placeholder="15"
                    style={{ ...inputStyle, fontFamily: 'monospace' }}
                    onFocus={focusHandler} onBlur={blurHandler}
                  />
                  <div style={{ marginTop: '6px', fontSize: '12px', color: 'var(--gray-500)', lineHeight: '1.4' }}>
                    <strong>{t('users.rfidImportant')}:</strong> {t('users.rfidEnterNumber')}
                    <br />
                    {t('users.rfidNotChargerId')} ({t('users.rfidOptional')})
                  </div>
                </div>
              </>
            )}

            {/* Managed Buildings - Only for Administration Users */}
            {formData.user_type === 'administration' && (
              <div style={{
                marginBottom: '16px', padding: '16px',
                backgroundColor: 'var(--surface)', borderRadius: '10px', border: '1px solid var(--gray-200)'
              }}>
                <label style={{ ...labelStyle, display: 'flex', alignItems: 'center', gap: '6px', marginBottom: '10px' }}>
                  <Building size={14} color="#0d6073" />
                  {t('users.managedBuildings')}
                </label>
                <div style={{
                  maxHeight: '200px', overflowY: 'auto', borderRadius: '8px',
                  border: '1px solid var(--gray-200)', backgroundColor: 'var(--neutral-50)'
                }}>
                  {buildings.map(building => (
                    <label key={building.id} style={{
                      display: 'flex', alignItems: 'center', gap: '10px',
                      padding: '10px 12px', cursor: 'pointer',
                      borderBottom: '1px solid var(--gray-100)', transition: 'background-color 0.15s'
                    }}
                      onMouseEnter={(e) => e.currentTarget.style.backgroundColor = 'var(--tint-f0f0ff)'}
                      onMouseLeave={(e) => e.currentTarget.style.backgroundColor = 'transparent'}
                    >
                      <CustomCheckbox
                        checked={(() => {
                          const managed = formData.managed_buildings || [];
                          const managedArray = Array.isArray(managed) ? managed : [];
                          return managedArray.includes(building.id);
                        })()}
                        onChange={(checked) => {
                          const current = formData.managed_buildings || [];
                          const currentArray: number[] = Array.isArray(current) ? current : [];
                          const updated = checked
                            ? [...currentArray, building.id]
                            : currentArray.filter((id: number) => id !== building.id);
                          setFormData({ ...formData, managed_buildings: updated });
                        }}
                      />
                      <span style={{ fontSize: '14px', color: 'var(--gray-700)' }}>
                        {building.name}
                        {building.is_group && (
                          <span style={{
                            marginLeft: '8px', fontSize: '11px', padding: '2px 6px',
                            backgroundColor: 'var(--gray-100)', borderRadius: '4px', color: 'var(--gray-500)'
                          }}>
                            {t('users.complex')}
                          </span>
                        )}
                      </span>
                    </label>
                  ))}
                </div>
                <div style={{ marginTop: '6px', fontSize: '12px', color: 'var(--gray-400)' }}>
                  {t('users.selectManagedBuildings')}
                </div>
              </div>
            )}

            {/* Address */}
            <div style={{
              marginBottom: '16px', padding: '16px',
              backgroundColor: 'var(--surface)', borderRadius: '10px', border: '1px solid var(--gray-200)'
            }}>
              <label style={{ ...labelStyle, marginBottom: '10px' }}>{t('common.address')}</label>
              <input type="text" value={formData.address_street}
                onChange={(e) => setFormData({ ...formData, address_street: e.target.value })}
                placeholder={t('users.street')}
                style={{ ...inputStyle, marginBottom: '8px' }}
                onFocus={focusHandler} onBlur={blurHandler}
              />
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '8px' }}>
                <input type="text" value={formData.address_zip}
                  onChange={(e) => setFormData({ ...formData, address_zip: e.target.value })}
                  placeholder={t('users.zip')} style={inputStyle}
                  onFocus={focusHandler} onBlur={blurHandler}
                />
                <input type="text" value={formData.address_city}
                  onChange={(e) => setFormData({ ...formData, address_city: e.target.value })}
                  placeholder={t('users.city')} style={inputStyle}
                  onFocus={focusHandler} onBlur={blurHandler}
                />
              </div>
            </div>

            {/* Bank Details - Only for Regular Users */}
            {formData.user_type === 'regular' && (
              <div style={{
                marginBottom: '16px', padding: '16px',
                backgroundColor: 'var(--surface)', borderRadius: '10px', border: '1px solid var(--gray-200)'
              }}>
                <label style={{ ...labelStyle, marginBottom: '10px' }}>{t('users.bankDetails')}</label>
                <input type="text" value={formData.bank_name}
                  onChange={(e) => setFormData({ ...formData, bank_name: e.target.value })}
                  placeholder={t('users.bankName')}
                  style={{ ...inputStyle, marginBottom: '8px' }}
                  onFocus={focusHandler} onBlur={blurHandler}
                />
                <input type="text" value={formData.bank_iban}
                  onChange={(e) => setFormData({ ...formData, bank_iban: e.target.value })}
                  placeholder={t('users.iban')}
                  style={{ ...inputStyle, marginBottom: '8px', fontFamily: 'monospace' }}
                  onFocus={focusHandler} onBlur={blurHandler}
                />
                <input type="text" value={formData.bank_account_holder}
                  onChange={(e) => setFormData({ ...formData, bank_account_holder: e.target.value })}
                  placeholder={t('users.accountHolder')} style={inputStyle}
                  onFocus={focusHandler} onBlur={blurHandler}
                />
              </div>
            )}

            {/* Invoice Language - Only for Regular Users */}
            {formData.user_type === 'regular' && (
              <div style={{
                marginBottom: '16px', padding: '16px',
                backgroundColor: 'var(--surface)', borderRadius: '10px', border: '1px solid var(--gray-200)'
              }}>
                <label style={{ ...labelStyle, marginBottom: '10px' }}>{t('users.invoiceLanguage')}</label>
                <select
                  value={formData.language || 'de'}
                  onChange={(e) => setFormData({ ...formData, language: e.target.value })}
                  style={selectStyle}
                  onFocus={focusHandler} onBlur={blurHandler}
                >
                  <option value="de">Deutsch</option>
                  <option value="fr">Français</option>
                  <option value="it">Italiano</option>
                  <option value="en">English</option>
                </select>
              </div>
            )}

            {/* Notes */}
            <div style={{
              marginBottom: '0', padding: '16px',
              backgroundColor: 'var(--surface)', borderRadius: '10px', border: '1px solid var(--gray-200)'
            }}>
              <label style={{ ...labelStyle, marginBottom: '10px' }}>{t('common.notes')}</label>
              <textarea value={formData.notes}
                onChange={(e) => setFormData({ ...formData, notes: e.target.value })}
                rows={3}
                style={{ ...inputStyle, fontFamily: 'inherit', resize: 'vertical', minHeight: '80px' }}
                onFocus={focusHandler} onBlur={blurHandler}
              />
            </div>
          </form>
        </div>

        {/* Footer buttons */}
        <div style={{
          display: 'flex', gap: '10px',
          padding: '16px 24px',
          backgroundColor: 'var(--surface)',
          borderTop: '1px solid var(--neutral-150)'
        }}>
          <button type="submit" form="user-form" style={{
            flex: 1, padding: '12px 24px',
            background: 'var(--brand)',
            color: 'white', border: 'none', borderRadius: '10px',
            fontSize: '14px', fontWeight: '600', cursor: 'pointer',
            transition: 'all 0.2s',
            boxShadow: '0 2px 8px rgba(13, 96, 115, 0.3)'
          }}
            onMouseEnter={(e) => { e.currentTarget.style.boxShadow = '0 4px 12px rgba(13, 96, 115, 0.4)'; e.currentTarget.style.transform = 'translateY(-1px)'; }}
            onMouseLeave={(e) => { e.currentTarget.style.boxShadow = '0 2px 8px rgba(13, 96, 115, 0.3)'; e.currentTarget.style.transform = 'translateY(0)'; }}
          >
            {editingUser ? t('common.update') : t('common.create')}
          </button>
          <button type="button" onClick={onClose} style={{
            padding: '12px 24px', backgroundColor: 'var(--surface)',
            color: 'var(--gray-500)', border: '1px solid var(--gray-200)', borderRadius: '10px',
            fontSize: '14px', fontWeight: '600', cursor: 'pointer',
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

// ─── Sub-components ─────────────────────────────────────────────────

function TypeCard({ selected, onClick, icon, label, color }: {
  selected: boolean;
  onClick: () => void;
  icon: React.ReactNode;
  label: string;
  color: string;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      style={{
        flex: 1,
        minWidth: 0,
        padding: '12px 8px',
        border: `2px solid ${selected ? color : 'var(--gray-200)'}`,
        backgroundColor: selected ? `${color}08` : 'var(--surface)',
        borderRadius: '10px',
        cursor: 'pointer',
        transition: 'all 0.2s',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        flexWrap: 'wrap',
        textAlign: 'center',
        gap: '4px 8px'
      }}
      onMouseEnter={(e) => { if (!selected) e.currentTarget.style.borderColor = 'var(--gray-300)'; }}
      onMouseLeave={(e) => { if (!selected) e.currentTarget.style.borderColor = 'var(--gray-200)'; }}
    >
      <span style={{ color: selected ? color : 'var(--gray-400)' }}>{icon}</span>
      <span style={{
        fontWeight: '600',
        fontSize: '14px',
        color: selected ? color : 'var(--gray-500)'
      }}>
        {label}
      </span>
    </button>
  );
}

function CustomCheckbox({ checked, onChange }: {
  checked: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <div
      onClick={() => onChange(!checked)}
      style={{
        width: '20px', height: '20px', borderRadius: '6px',
        border: `2px solid ${checked ? 'var(--brand)' : 'var(--gray-300)'}`,
        backgroundColor: checked ? 'var(--brand)' : 'transparent',
        display: 'flex', alignItems: 'center', justifyContent: 'center',
        transition: 'all 0.2s', flexShrink: 0, cursor: 'pointer'
      }}
    >
      {checked && (
        <svg width="12" height="12" viewBox="0 0 12 12" fill="none">
          <path d="M2 6L5 9L10 3" stroke="white" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"/>
        </svg>
      )}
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

const inputStyle: React.CSSProperties = {
  width: '100%',
  padding: '10px 12px',
  border: '1px solid var(--gray-200)',
  borderRadius: '8px',
  fontSize: '14px',
  color: 'var(--gray-800)',
  backgroundColor: 'var(--surface)',
  transition: 'border-color 0.2s, box-shadow 0.2s',
  outline: 'none'
};

const selectStyle: React.CSSProperties = {
  ...inputStyle,
  cursor: 'pointer'
};

const focusHandler = (e: React.FocusEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) => {
  e.currentTarget.style.borderColor = 'var(--brand)';
  e.currentTarget.style.boxShadow = '0 0 0 3px rgba(13, 96, 115,0.1)';
};

const blurHandler = (e: React.FocusEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) => {
  e.currentTarget.style.borderColor = 'var(--gray-200)';
  e.currentTarget.style.boxShadow = 'none';
};
