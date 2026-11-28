import { AlertTriangle, CheckCircle } from 'lucide-react';
import { useTranslation } from '../../../../i18n';
import type { Building, BillingMode, Charger } from '../../../../types';

interface AutoBillingStep7ReviewProps {
  name: string;
  isVZEVMode: boolean;
  frequency: 'monthly' | 'quarterly' | 'half_yearly' | 'yearly';
  generationDay: number;
  firstExecutionDate: string;
  buildingIds: number[];
  buildings: Building[];
  chargers: Charger[];
  apartmentCount: number;
  userCount: number;
  sharedMeterCount: number;
  customItemCount: number;
  billingMode: BillingMode;
  chargerId?: number;
  senderName: string;
  senderAddress: string;
  senderCity: string;
  senderZip: string;
  bankName: string;
  bankIban: string;
  bankAccountHolder: string;
}

export default function AutoBillingStep7Review({
  name,
  isVZEVMode,
  frequency,
  generationDay,
  firstExecutionDate,
  buildingIds,
  buildings,
  chargers,
  apartmentCount,
  userCount,
  sharedMeterCount,
  customItemCount,
  billingMode,
  chargerId,
  senderName,
  senderAddress,
  senderCity,
  senderZip,
  bankName,
  bankIban,
  bankAccountHolder
}: AutoBillingStep7ReviewProps) {
  const { t } = useTranslation();

  const getFrequencyLabel = (freq: string) => {
    return t(`autoBilling.frequency.${freq}`);
  };

  const getBuildingNames = () => {
    return buildingIds
      .map(id => buildings.find(b => b.id === id)?.name)
      .filter(Boolean)
      .join(', ');
  };

  return (
    <div>
      <h3 style={{ fontSize: '20px', fontWeight: '600', marginBottom: '24px' }}>
        {t('autoBilling.modal.reviewConfiguration')}
      </h3>

      {/* Configuration Summary */}
      <div style={{
        marginBottom: '24px',
        padding: '20px',
        backgroundColor: 'var(--bs-gray-100)',
        borderRadius: '8px'
      }}>
        <h4 style={{ fontSize: '16px', fontWeight: '600', marginBottom: '12px', color: 'var(--brand)' }}>
          {t('autoBilling.modal.configurationSummary')}
        </h4>
        <ul style={{ margin: 0, paddingLeft: '20px', fontSize: '14px', lineHeight: '1.8' }}>
          <li>
            <strong>{t('autoBilling.configName')}:</strong> {name}
          </li>
          <li>
            <strong>{t('autoBilling.mode')}:</strong>{' '}
            {isVZEVMode ? t('autoBilling.virtualAllocation') : t('autoBilling.directSharing')}
          </li>
          <li>
            <strong>{t('billConfig.step5.buildings')}:</strong> {buildingIds.length}
            <span style={{ color: 'var(--bs-gray-600)', marginLeft: '8px' }}>
              ({getBuildingNames()})
            </span>
          </li>
          {billingMode === 'apartments' && (
            <>
              <li>
                <strong>{t('billConfig.step5.apartments')}:</strong> {apartmentCount}
              </li>
              <li>
                <strong>{t('billConfig.step5.users')}:</strong> {userCount}
              </li>
            </>
          )}
          {billingMode === 'building' && (
            <li>
              <strong>{t('autoBilling.review.billingScope')}:</strong>{' '}
              {t('billConfig.step1.summaryBuilding')}
            </li>
          )}
          {billingMode === 'charger' && (
            <li>
              <strong>{t('autoBilling.review.billingScope')}:</strong>{' '}
              {t('billConfig.step1.summaryCharger')}
              {chargerId && (() => {
                const c = chargers.find(ch => ch.id === chargerId);
                return c ? (
                  <span style={{ color: 'var(--bs-gray-600)', marginLeft: '8px' }}>
                    ({c.name})
                  </span>
                ) : null;
              })()}
            </li>
          )}
          <li>
            <strong>{t('autoBilling.frequency')}:</strong> {getFrequencyLabel(frequency)}
          </li>
          <li>
            <strong>{t('autoBilling.generationDay')}:</strong> {t('autoBilling.day')} {generationDay}
          </li>
          {firstExecutionDate && (
            <li>
              <strong>{t('autoBilling.firstExecutionDate')}:</strong>{' '}
              {new Date(firstExecutionDate).toLocaleDateString('de-CH')}
            </li>
          )}
        </ul>
      </div>

      {/* Billing Items Summary */}
      <div style={{
        marginBottom: '24px',
        padding: '20px',
        backgroundColor: 'var(--info-bg)',
        borderRadius: '8px'
      }}>
        <h4 style={{ fontSize: '16px', fontWeight: '600', marginBottom: '12px', color: 'var(--blue-800)' }}>
          {t('autoBilling.review.billingItems')}
        </h4>
        <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '16px' }}>
          <div style={{
            padding: '12px',
            backgroundColor: 'var(--surface)',
            borderRadius: '6px',
            textAlign: 'center'
          }}>
            <div style={{ fontSize: '24px', fontWeight: '700', color: 'var(--brand)' }}>
              {sharedMeterCount}
            </div>
            <div style={{ fontSize: '13px', color: 'var(--bs-gray-600)' }}>
              {t('autoBilling.review.sharedMeters')}
            </div>
          </div>
          <div style={{
            padding: '12px',
            backgroundColor: 'var(--surface)',
            borderRadius: '6px',
            textAlign: 'center'
          }}>
            <div style={{ fontSize: '24px', fontWeight: '700', color: 'var(--brand)' }}>
              {customItemCount}
            </div>
            <div style={{ fontSize: '13px', color: 'var(--bs-gray-600)' }}>
              {t('autoBilling.review.customItems')}
            </div>
          </div>
        </div>
      </div>

      {/* Sender Information */}
      {senderName && (
        <div style={{
          marginBottom: '16px',
          padding: '16px',
          backgroundColor: 'var(--green-50)',
          borderRadius: '8px',
          border: '1px solid var(--green-300)'
        }}>
          <h4 style={{ fontSize: '14px', fontWeight: '600', marginBottom: '8px', color: 'var(--green-800)' }}>
            {t('billConfig.step5.senderInfo')}
          </h4>
          <p style={{ margin: 0, fontSize: '13px', lineHeight: '1.6', color: 'var(--green-700)' }}>
            {senderName}<br />
            {senderAddress && `${senderAddress}`}
            {(senderAddress && (senderZip || senderCity)) && <br />}
            {senderZip} {senderCity}
          </p>
        </div>
      )}

      {/* Banking Information */}
      {bankIban && (
        <div style={{
          padding: '16px',
          backgroundColor: 'var(--green-50)',
          borderRadius: '8px',
          border: '1px solid var(--green-300)'
        }}>
          <h4 style={{ fontSize: '14px', fontWeight: '600', marginBottom: '8px', color: 'var(--green-800)' }}>
            {t('billConfig.step5.bankingInfo')}
          </h4>
          <p style={{ margin: 0, fontSize: '13px', lineHeight: '1.6', color: 'var(--green-700)' }}>
            {bankName && <>{bankName}<br /></>}
            <span style={{ fontFamily: 'monospace' }}>{bankIban}</span>
            {bankAccountHolder && <><br />{bankAccountHolder}</>}
          </p>
        </div>
      )}

      {/* Validation Warnings */}
      {(!senderName || !bankIban) && (
        <div style={{
          marginTop: '20px',
          padding: '16px',
          backgroundColor: 'var(--warn-bg)',
          borderRadius: '8px',
          border: '1px solid var(--warn-line)'
        }}>
          <div style={{ display: 'flex', alignItems: 'flex-start', gap: '12px' }}>
            <AlertTriangle size={20} style={{ color: 'var(--warn-text)', flexShrink: 0, marginTop: '2px' }} />
            <div style={{ fontSize: '14px', color: 'var(--warn-text)' }}>
              <strong style={{ display: 'block', marginBottom: '4px' }}>
                {t('autoBilling.missingRequiredFields')}
              </strong>
              <ul style={{ margin: 0, paddingLeft: '16px' }}>
                {!senderName && <li>{t('billConfig.step5.senderInfo')} - {t('billConfig.step5.name')}</li>}
                {!bankIban && <li>{t('billConfig.step5.bankingInfo')} - {t('billConfig.step5.iban')}</li>}
              </ul>
            </div>
          </div>
        </div>
      )}

      {/* Ready Indicator */}
      {senderName && bankIban && (
        <div style={{
          marginTop: '20px',
          padding: '16px',
          backgroundColor: 'var(--tint-d4edda)',
          borderRadius: '8px',
          border: '1px solid var(--bs-green)',
          display: 'flex',
          alignItems: 'center',
          gap: '12px'
        }}>
          <CheckCircle size={24} style={{ color: '#155724', flexShrink: 0 }} />
          <div style={{ fontSize: '14px', color: '#155724' }}>
            <strong>{t('autoBilling.readyToCreate')}</strong>
            <p style={{ margin: '4px 0 0 0' }}>
              {t('autoBilling.readyToCreateDescription')}
            </p>
          </div>
        </div>
      )}
    </div>
  );
}