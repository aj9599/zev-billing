import { Home, User as UserIcon, Building, Zap, Plug, Gauge, Layers } from 'lucide-react';
import type { Building as BuildingType, ApartmentWithUser, BillingMode, BillContent, Charger, User } from '../../../../types';
import { useTranslation } from '../../../../i18n';
import InfoTip from '../../../ui/InfoTip';

interface AutoBillingStep1SelectionProps {
  buildings: BuildingType[];
  users: User[];
  chargers: Charger[];
  selectedBuildingIds: number[];
  selectedApartments: Set<string>;
  apartmentsWithUsers: Map<number, ApartmentWithUser[]>;
  isVZEVMode: boolean;
  billingMode: BillingMode;
  billContent: BillContent;
  chargerOnly: boolean;
  recipientUserId?: number;
  selectedChargerId?: number;
  onBuildingToggle: (buildingId: number) => boolean;
  onApartmentToggle: (buildingId: number, apartmentUnit: string) => void;
  onSelectAllActive: () => void;
  onMixingWarning: () => void;
  onRecipientChange: (userId: number | null) => void;
  onChargerChange: (chargerId: number | null) => void;
  onChargerOnlyToggle: (enabled: boolean) => void;
  onBillContentChange: (content: BillContent) => void;
}

export default function AutoBillingStep1Selection({
  buildings,
  users,
  chargers,
  selectedBuildingIds,
  selectedApartments,
  apartmentsWithUsers,
  isVZEVMode,
  billingMode,
  billContent,
  chargerOnly,
  recipientUserId,
  selectedChargerId,
  onBuildingToggle,
  onApartmentToggle,
  onSelectAllActive,
  onMixingWarning,
  onRecipientChange,
  onChargerChange,
  onChargerOnlyToggle,
  onBillContentChange
}: AutoBillingStep1SelectionProps) {
  const { t } = useTranslation();

  const isBuildingScope = billingMode === 'building' || billingMode === 'charger';
  const showBillContent = !isVZEVMode && selectedBuildingIds.length > 0 && !isBuildingScope;
  const billContentOptions: { value: BillContent; label: string; icon: typeof Layers }[] = [
    { value: 'both', label: t('billConfig.step1.contentBoth'), icon: Layers },
    { value: 'meters', label: t('billConfig.step1.contentMeters'), icon: Gauge },
    { value: 'chargers', label: t('billConfig.step1.contentChargers'), icon: Plug },
  ];
  const recipientCandidates = users.filter(
    u => u.user_type === 'regular' && u.is_active && u.building_id != null && selectedBuildingIds.includes(u.building_id)
  );
  const chargerCandidates = chargers.filter(c => selectedBuildingIds.includes(c.building_id));

  const handleBuildingToggle = (buildingId: number) => {
    const success = onBuildingToggle(buildingId);
    if (!success) {
      onMixingWarning();
    }
  };

  const getActiveUsersCount = () => {
    let count = 0;
    selectedApartments.forEach(key => {
      const parts = key.split('|||');
      if (parts.length < 2) return;
      const buildingId = parseInt(parts[0]);
      const aptUnit = parts.slice(1).join('|||');
      const apartments = apartmentsWithUsers.get(buildingId);
      const apartment = apartments?.find(a => 
        a.building_id === buildingId && 
        a.apartment_unit === aptUnit
      );
      if (apartment?.user?.is_active) count++;
    });
    return count;
  };

  return (
    <div>
      <h3 style={{ fontSize: '20px', fontWeight: '600', marginBottom: '24px' }}>
        {t('billConfig.step1.title')}
      </h3>

      {/* vZEV Mode Indicator */}
      {isVZEVMode && (
        <div style={{
          padding: '16px',
          backgroundColor: 'var(--tint-e0e7ff)',
          borderRadius: '8px',
          marginBottom: '20px',
          border: '2px solid var(--indigo-700)'
        }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '8px' }}>
            <Zap size={24} style={{ color: 'var(--indigo-700)' }} />
            <h4 style={{ fontSize: '16px', fontWeight: '600', margin: 0, color: 'var(--indigo-700)' }}>
              {t('autoBilling.vzevMode.title')} <InfoTip term="vzev" />
            </h4>
          </div>
          <p style={{ fontSize: '14px', margin: 0, color: 'var(--indigo-700)' }}>
            {t('autoBilling.vzevMode.description')}
          </p>
        </div>
      )}

      {selectedBuildingIds.length > 0 && !isVZEVMode && (
        <div style={{
          padding: '16px',
          backgroundColor: 'var(--blue-100)',
          borderRadius: '8px',
          marginBottom: '20px',
          border: '2px solid var(--blue-500)'
        }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '8px' }}>
            <Plug size={24} style={{ color: 'var(--blue-800)' }} />
            <h4 style={{ fontSize: '16px', fontWeight: '600', margin: 0, color: 'var(--blue-800)' }}>
              {t('autoBilling.zevMode.title')} <InfoTip term="zev" />
            </h4>
          </div>
          <p style={{ fontSize: '14px', margin: 0, color: 'var(--blue-800)' }}>
            {t('autoBilling.zevMode.description')}
          </p>
        </div>
      )}

      {/* Building Selection */}
      <div style={{ marginBottom: '30px' }}>
        <label style={{ display: 'block', fontWeight: '600', marginBottom: '12px', fontSize: '15px' }}>
          1. {isVZEVMode ? t('autoBilling.selectComplex') : t('autoBilling.selectBuildings')} ({selectedBuildingIds.length} {t('billConfig.step1.selected')})
        </label>
        <div style={{
          maxHeight: '200px',
          overflowY: 'auto',
          border: '1px solid var(--bs-gray-300)',
          borderRadius: '6px',
          backgroundColor: 'var(--surface)'
        }}>
          {buildings.length === 0 ? (
            <div style={{ padding: '30px', textAlign: 'center', color: 'var(--bs-gray-600)' }}>
              <Building size={48} style={{ margin: '0 auto 12px', opacity: 0.3 }} />
              <p>{t('autoBilling.noBuildingsAvailable')}</p>
            </div>
          ) : (
            buildings.map(building => (
              <label
                key={building.id}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  padding: '12px 16px',
                  cursor: 'pointer',
                  borderBottom: '1px solid var(--neutral-150)',
                  transition: 'background-color 0.2s',
                  backgroundColor: building.is_group ? 'var(--sky-50)' : 'var(--surface)'
                }}
                onMouseOver={(e) => e.currentTarget.style.backgroundColor = building.is_group ? 'var(--tint-e0f2fe)' : 'var(--tint-f8f9fa)'}
                onMouseOut={(e) => e.currentTarget.style.backgroundColor = building.is_group ? 'var(--tint-f0f9ff)' : 'var(--surface)'}
              >
                <input
                  type="checkbox"
                  checked={selectedBuildingIds.includes(building.id)}
                  onChange={() => handleBuildingToggle(building.id)}
                  style={{ marginRight: '12px', cursor: 'pointer', width: '18px', height: '18px' }}
                />
                <Home size={16} style={{ marginRight: '8px', color: building.is_group ? 'var(--sky-600)' : 'var(--brand)' }} />
                <span style={{ fontSize: '15px', fontWeight: '500' }}>{building.name}</span>
                {building.is_group && (
                  <span style={{
                    marginLeft: '8px',
                    padding: '2px 8px',
                    backgroundColor: 'var(--indigo-700)',
                    color: 'white',
                    borderRadius: '4px',
                    fontSize: '11px',
                    fontWeight: '600'
                  }}>
                    {t('autoBilling.vzevComplex')}
                  </span>
                )}
              </label>
            ))
          )}
        </div>
      </div>

      {/* What to bill: meters / chargers / both — available for every building type */}
      {showBillContent && (
        <div style={{ marginBottom: '24px' }}>
          <label style={{ display: 'block', fontWeight: '600', marginBottom: '8px', fontSize: '15px' }}>
            {t('billConfig.step1.contentTitle')}
          </label>
          <div style={{ display: 'flex', gap: '10px', flexWrap: 'wrap' }}>
            {billContentOptions.map(opt => {
              const Icon = opt.icon;
              const active = billContent === opt.value;
              return (
                <button
                  key={opt.value}
                  type="button"
                  onClick={() => onBillContentChange(opt.value)}
                  style={{
                    flex: '1 1 0',
                    minWidth: '120px',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    gap: '8px',
                    padding: '12px 14px',
                    borderRadius: '8px',
                    border: active ? '2px solid var(--brand)' : '1px solid var(--bs-gray-300)',
                    backgroundColor: active ? 'var(--tint-eef0ff)' : 'var(--surface)',
                    color: active ? '#3b41a8' : '#495057',
                    fontWeight: active ? 600 : 500,
                    fontSize: '14px',
                    cursor: 'pointer',
                    transition: 'all 0.15s'
                  }}
                >
                  <Icon size={16} />
                  {opt.label}
                </button>
              );
            })}
          </div>
          <p style={{ fontSize: '12px', color: 'var(--bs-gray-600)', margin: '8px 2px 0' }}>
            {t('billConfig.step1.contentHint')}
          </p>
        </div>
      )}

      {/* Building-mode banner (no apartment management) */}
      {isBuildingScope && (
        <div style={{
          padding: '14px 16px',
          backgroundColor: 'var(--tint-fff7ed)',
          borderRadius: '8px',
          marginBottom: '20px',
          border: '2px solid var(--amber-500)'
        }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '6px' }}>
            <Home size={20} color="#b45309" />
            <h4 style={{ fontSize: '15px', fontWeight: '600', margin: 0, color: 'var(--amber-700)' }}>
              {billingMode === 'charger' ? t('billConfig.step1.modeCharger') : t('billConfig.step1.modeBuilding')}
            </h4>
          </div>
          <p style={{ fontSize: '13px', margin: 0, color: 'var(--amber-800)' }}>
            {billingMode === 'charger'
              ? t('billConfig.step1.modeChargerDescription')
              : t('billConfig.step1.modeBuildingDescription')}
          </p>
        </div>
      )}

      {/* Recipient + charger picker for building / charger mode */}
      {isBuildingScope && selectedBuildingIds.length > 0 && (
        <div style={{ marginBottom: '24px' }}>
          <label style={{ display: 'block', fontWeight: '600', marginBottom: '8px', fontSize: '15px' }}>
            2. {t('billConfig.step1.selectRecipient')}
          </label>
          {recipientCandidates.length === 0 ? (
            <div style={{ padding: '12px 14px', borderRadius: '6px', backgroundColor: 'var(--red-100)', color: 'var(--red-800)', fontSize: '13px' }}>
              {t('billConfig.step1.noRecipientFound')}
            </div>
          ) : (
            <select
              value={recipientUserId ?? ''}
              onChange={(e) => onRecipientChange(e.target.value ? Number(e.target.value) : null)}
              style={{
                width: '100%',
                padding: '10px 12px',
                borderRadius: '6px',
                border: '1px solid var(--bs-gray-300)',
                fontSize: '14px',
                backgroundColor: 'var(--surface)'
              }}
            >
              <option value="">{t('billConfig.step1.selectRecipientPlaceholder')}</option>
              {recipientCandidates.map(u => (
                <option key={u.id} value={u.id}>
                  {u.first_name} {u.last_name}{u.email ? ` — ${u.email}` : ''}
                </option>
              ))}
            </select>
          )}

          {/* Charger-only toggle */}
          <label style={{ display: 'flex', alignItems: 'center', gap: '10px', marginTop: '14px', cursor: 'pointer' }}>
            <input
              type="checkbox"
              checked={chargerOnly}
              onChange={(e) => onChargerOnlyToggle(e.target.checked)}
              style={{ width: '18px', height: '18px', cursor: 'pointer' }}
            />
            <span style={{ fontSize: '14px', fontWeight: '500' }}>
              {t('billConfig.step1.chargerOnlyToggle')}
            </span>
          </label>

          {/* Charger picker */}
          {chargerOnly && (
            <div style={{ marginTop: '12px' }}>
              <label style={{ display: 'block', fontWeight: '600', marginBottom: '8px', fontSize: '14px' }}>
                <Plug size={14} style={{ marginRight: '6px', verticalAlign: 'middle' }} />
                {t('billConfig.step1.selectCharger')}
              </label>
              {chargerCandidates.length === 0 ? (
                <div style={{ padding: '12px 14px', borderRadius: '6px', backgroundColor: 'var(--red-100)', color: 'var(--red-800)', fontSize: '13px' }}>
                  {t('billConfig.step1.noChargerFound')}
                </div>
              ) : (
                <select
                  value={selectedChargerId ?? ''}
                  onChange={(e) => onChargerChange(e.target.value ? Number(e.target.value) : null)}
                  style={{
                    width: '100%',
                    padding: '10px 12px',
                    borderRadius: '6px',
                    border: '1px solid var(--bs-gray-300)',
                    fontSize: '14px',
                    backgroundColor: 'var(--surface)'
                  }}
                >
                  <option value="">{t('billConfig.step1.selectChargerPlaceholder')}</option>
                  {chargerCandidates.map(c => {
                    const bldg = buildings.find(b => b.id === c.building_id);
                    return (
                      <option key={c.id} value={c.id}>
                        {c.name}{bldg ? ` — ${bldg.name}` : ''}
                      </option>
                    );
                  })}
                </select>
              )}
            </div>
          )}
        </div>
      )}

      {/* Apartment Selection — only for apartment-managed buildings */}
      {!isBuildingScope && (
      <div style={{ marginBottom: '20px' }}>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '12px' }}>
          <label style={{ fontWeight: '600', fontSize: '15px' }}>
            2. {t('billConfig.step1.selectApartments')} ({selectedApartments.size} {t('billConfig.step1.selected')})
          </label>
          {selectedBuildingIds.length > 0 && (
            <button
              onClick={onSelectAllActive}
              style={{
                padding: '6px 12px',
                backgroundColor: 'var(--brand)',
                color: 'white',
                border: 'none',
                borderRadius: '4px',
                fontSize: '13px',
                cursor: 'pointer',
                fontWeight: '500'
              }}
            >
              {t('billConfig.step1.selectAllActive')}
            </button>
          )}
        </div>

        <div style={{
          maxHeight: '350px',
          overflowY: 'auto',
          border: '1px solid var(--bs-gray-300)',
          borderRadius: '6px',
          backgroundColor: 'var(--surface)'
        }}>
          {selectedBuildingIds.length === 0 ? (
            <div style={{ padding: '30px', textAlign: 'center', color: 'var(--bs-gray-600)' }}>
              <Home size={48} style={{ margin: '0 auto 12px', opacity: 0.3 }} />
              <p>{t('billConfig.step1.selectBuildingFirst')}</p>
            </div>
          ) : (
            selectedBuildingIds.map(buildingId => {
              const building = buildings.find(b => b.id === buildingId);
              const apartments = apartmentsWithUsers.get(buildingId) || [];

              if (apartments.length === 0) {
                return (
                  <div key={buildingId} style={{ padding: '20px', borderBottom: '2px solid var(--bs-gray-200)' }}>
                    <div style={{ fontWeight: '600', marginBottom: '8px', color: 'var(--brand)' }}>
                      {building?.name}
                    </div>
                    <div style={{ color: 'var(--bs-gray-600)', fontSize: '14px', fontStyle: 'italic' }}>
                      {t('billConfig.step1.noApartmentsFound')}
                    </div>
                  </div>
                );
              }

              return (
                <div key={buildingId} style={{ borderBottom: '2px solid var(--bs-gray-200)' }}>
                  <div style={{
                    padding: '12px 16px',
                    backgroundColor: 'var(--bs-gray-100)',
                    fontWeight: '600',
                    color: 'var(--brand)',
                    fontSize: '14px',
                    borderBottom: '1px solid var(--bs-gray-300)'
                  }}>
                    {building?.name} ({apartments.length} {apartments.length === 1 ? t('billConfig.step1.apartment') : t('billConfig.step1.apartments')})
                  </div>
                  {apartments.map(apartment => {
                    const key = `${buildingId}|||${apartment.apartment_unit}`;
                    const isSelected = selectedApartments.has(key);
                    const hasUser = !!apartment.user;
                    const isActive = apartment.user?.is_active ?? false;

                    return (
                      <label
                        key={key}
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          padding: '12px 16px',
                          cursor: hasUser ? 'pointer' : 'not-allowed',
                          borderBottom: '1px solid var(--neutral-150)',
                          transition: 'background-color 0.2s',
                          opacity: hasUser ? (isActive ? 1 : 0.6) : 0.4,
                          backgroundColor: isSelected ? 'var(--info-bg)' : 'var(--surface)'
                        }}
                        onMouseOver={(e) => hasUser && (e.currentTarget.style.backgroundColor = isSelected ? 'var(--tint-d0e7ff)' : 'var(--tint-f8f9fa)')}
                        onMouseOut={(e) => hasUser && (e.currentTarget.style.backgroundColor = isSelected ? 'var(--tint-e7f3ff)' : 'var(--surface)')}
                      >
                        <input
                          type="checkbox"
                          checked={isSelected}
                          onChange={() => hasUser && onApartmentToggle(buildingId, apartment.apartment_unit)}
                          disabled={!hasUser}
                          style={{
                            marginRight: '12px',
                            cursor: hasUser ? 'pointer' : 'not-allowed',
                            width: '18px',
                            height: '18px'
                          }}
                        />
                        <div style={{ flex: 1 }}>
                          <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '4px' }}>
                            <Home size={14} style={{ color: 'var(--brand)' }} />
                            <span style={{ fontSize: '15px', fontWeight: '600' }}>
                              {t('billConfig.step1.apartmentLabel')} {apartment.apartment_unit}
                            </span>
                          </div>
                          {hasUser ? (
                            <div style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '13px', color: 'var(--bs-gray-600)', paddingLeft: '22px' }}>
                              <UserIcon size={12} />
                              <span>
                                {apartment.user?.first_name} {apartment.user?.last_name}
                                {!isActive && (
                                  <span style={{ color: 'var(--bs-red)', marginLeft: '6px', fontWeight: '500' }}>
                                    ({t('billConfig.step1.archived')})
                                  </span>
                                )}
                              </span>
                            </div>
                          ) : (
                            <div style={{ fontSize: '13px', color: 'var(--bs-red)', paddingLeft: '22px', fontStyle: 'italic' }}>
                              {t('billConfig.step1.noUserAssigned')}
                            </div>
                          )}
                        </div>
                      </label>
                    );
                  })}
                </div>
              );
            })
          )}
        </div>
      </div>
      )}

      {/* Selection Summary — apartment mode */}
      {!isBuildingScope && selectedApartments.size > 0 && (
        <div style={{
          padding: '16px',
          backgroundColor: 'var(--info-bg)',
          borderRadius: '6px',
          fontSize: '14px',
          color: 'var(--info-text)'
        }}>
          <strong>{t('billConfig.step1.selectedSummary')}:</strong> {selectedApartments.size} {selectedApartments.size === 1 ? t('billConfig.step1.apartment') : t('billConfig.step1.apartments')} ({getActiveUsersCount()} {t('billConfig.step1.users')})
        </div>
      )}

      {/* Selection Summary — building / charger mode */}
      {isBuildingScope && recipientUserId && (
        <div style={{
          padding: '16px',
          backgroundColor: 'var(--info-bg)',
          borderRadius: '6px',
          fontSize: '14px',
          color: 'var(--info-text)'
        }}>
          <strong>{t('billConfig.step1.selectedSummary')}:</strong>{' '}
          {billingMode === 'charger'
            ? t('billConfig.step1.summaryCharger')
            : t('billConfig.step1.summaryBuilding')}
        </div>
      )}
    </div>
  );
}