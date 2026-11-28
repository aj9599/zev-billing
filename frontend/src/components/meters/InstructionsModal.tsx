import { X, Wifi, Radio, Zap, Settings, AlertCircle, Star, Rss, Cloud } from 'lucide-react';
import { useTranslation } from '../../i18n';

interface InstructionsModalProps {
    onClose: () => void;
}

export default function InstructionsModal({ onClose }: InstructionsModalProps) {
    const { t } = useTranslation();

    return (
        <div style={{
            position: 'fixed',
            top: 0,
            left: 0,
            right: 0,
            bottom: 0,
            backgroundColor: 'rgba(0,0,0,0.5)',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            zIndex: 2000,
            padding: '20px'
        }}>
            <div className="modal-content" style={{
                backgroundColor: 'var(--surface)',
                borderRadius: '12px',
                padding: '30px',
                maxWidth: '800px',
                maxHeight: '90vh',
                overflow: 'auto',
                width: '100%'
            }}>
                <div style={{
                    display: 'flex',
                    justifyContent: 'space-between',
                    alignItems: 'center',
                    marginBottom: '20px'
                }}>
                    <h2 style={{ fontSize: '24px', fontWeight: 'bold' }}>
                        {t('meters.instructions.title')}
                    </h2>
                    <button
                        onClick={onClose}
                        style={{ border: 'none', background: 'none', cursor: 'pointer' }}
                    >
                        <X size={24} />
                    </button>
                </div>

                <div style={{ lineHeight: '1.8', color: 'var(--gray-700)' }}>
                    {/* Loxone WebSocket API Section */}
                    <h3 style={{
                        fontSize: '18px',
                        fontWeight: '600',
                        marginTop: '20px',
                        marginBottom: '10px',
                        color: 'var(--gray-800)',
                        display: 'flex',
                        alignItems: 'center',
                        gap: '8px'
                    }}>
                        <Wifi size={20} color="#10b981" />
                        {t('meters.instructions.loxoneTitle')}
                    </h3>
                    <div style={{
                        backgroundColor: 'var(--emerald-100)',
                        padding: '16px',
                        borderRadius: '8px',
                        marginBottom: '16px',
                        border: '2px solid var(--emerald-500)'
                    }}>
                        <p style={{
                            display: 'flex',
                            alignItems: 'center',
                            gap: '8px',
                            marginBottom: '12px'
                        }}>
                            <Star size={16} fill="#fbbf24" color="#fbbf24" />
                            <strong>{t('meters.instructions.loxoneRecommended')}</strong>
                        </p>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px'
                        }}>
                            {t('meters.instructions.loxoneUuidTitle')}
                        </h4>
                        <ol style={{ marginLeft: '20px', marginBottom: '12px' }}>
                            <li>{t('meters.instructions.loxoneUuidStep1')}</li>
                            <li>{t('meters.instructions.loxoneUuidStep2')}</li>
                            <li>{t('meters.instructions.loxoneUuidStep3')}</li>
                            <li>{t('meters.instructions.loxoneUuidStep4')}</li>
                        </ol>

                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginBottom: '12px',
                            fontFamily: 'monospace',
                            fontSize: '13px'
                        }}>
                            <strong>{t('meters.instructions.loxoneUuidExample')}</strong><br />
                            http://192.168.1.100/data/LoxAPP3.json
                        </div>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px'
                        }}>
                            {t('meters.instructions.loxoneSetupTitle')}
                        </h4>
                        <ol style={{ marginLeft: '20px', marginTop: '10px' }}>
                            <li>{t('meters.instructions.loxoneStep1')}</li>
                            <li>{t('meters.instructions.loxoneStep2')}</li>
                            <li>{t('meters.instructions.loxoneStep3')}</li>
                            <li>{t('meters.instructions.loxoneStep4')}</li>
                            <li>{t('meters.instructions.loxoneStep5')}</li>
                        </ol>

                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginTop: '10px',
                            fontFamily: 'monospace',
                            fontSize: '13px'
                        }}>
                            <strong>{t('meters.instructions.loxoneExample')}</strong><br />
                            {t('meters.instructions.loxoneExampleHost')}<br />
                            {t('meters.instructions.loxoneExampleDevice')}<br />
                            {t('meters.instructions.loxoneExampleCredentials')}<br /><br />
                            <strong>{t('meters.instructions.loxoneBenefits')}</strong><br />
                            {t('meters.instructions.loxoneBenefit1')}<br />
                            {t('meters.instructions.loxoneBenefit2')}<br />
                            {t('meters.instructions.loxoneBenefit3')}
                        </div>

                        {/* Loxone Configuration Modes */}
                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px'
                        }}>
                            {t('meters.instructions.loxoneModeTitle')}
                        </h4>
                        <p style={{ marginBottom: '12px', fontSize: '14px' }}>
                            {t('meters.instructions.loxoneModeIntro')}
                        </p>

                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginBottom: '12px',
                            border: '1px solid var(--green-500)'
                        }}>
                            <strong style={{ color: 'var(--green-700)' }}>{t('meters.instructions.loxoneModeMeterBlockTitle')}</strong>
                            <p style={{ marginTop: '8px', marginBottom: '8px', fontSize: '13px' }}>
                                {t('meters.instructions.loxoneModeMeterBlockDesc')}
                            </p>
                            <ul style={{ marginLeft: '20px', fontSize: '13px' }}>
                                <li>{t('meters.instructions.loxoneModeMeterBlockPoint1')}</li>
                                <li>{t('meters.instructions.loxoneModeMeterBlockPoint2')}</li>
                                <li>{t('meters.instructions.loxoneModeMeterBlockPoint3')}</li>
                                <li>{t('meters.instructions.loxoneModeMeterBlockPoint4')}</li>
                            </ul>
                        </div>

                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginBottom: '12px',
                            border: '1px solid var(--blue-500)'
                        }}>
                            <strong style={{ color: 'var(--blue-800)' }}>{t('meters.instructions.loxoneModeVirtualOutputTitle')}</strong>
                            <p style={{ marginTop: '8px', marginBottom: '8px', fontSize: '13px' }}>
                                {t('meters.instructions.loxoneModeVirtualOutputDesc')}
                            </p>
                            <ul style={{ marginLeft: '20px', fontSize: '13px' }}>
                                <li>{t('meters.instructions.loxoneModeVirtualOutputPoint1')}</li>
                                <li>{t('meters.instructions.loxoneModeVirtualOutputPoint2')}</li>
                                <li>{t('meters.instructions.loxoneModeVirtualOutputPoint3')}</li>
                                <li>{t('meters.instructions.loxoneModeVirtualOutputPoint4')}</li>
                            </ul>
                        </div>

                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginTop: '10px',
                            fontFamily: 'monospace',
                            fontSize: '12px',
                            border: '1px solid var(--gray-200)'
                        }}>
                            <strong>{t('meters.instructions.loxoneModeExample')}</strong><br /><br />
                            <strong style={{ color: 'var(--green-700)' }}>Meter Block:</strong><br />
                            {t('meters.instructions.loxoneModeMeterBlockExample')}<br /><br />
                            <strong style={{ color: 'var(--blue-800)' }}>Virtual Output:</strong><br />
                            {t('meters.instructions.loxoneModeVirtualOutputExample')}
                        </div>

                        <div style={{
                            backgroundColor: 'var(--amber-100)',
                            padding: '10px',
                            borderRadius: '6px',
                            marginTop: '10px',
                            fontSize: '12px',
                            color: 'var(--amber-800)',
                            border: '1px solid var(--amber-500)'
                        }}>
                            ℹ️ <strong>{t('meters.instructions.loxoneModeNote')}</strong>
                        </div>
                    </div>

                    {/* Smart-me API Section */}
                    <h3 style={{
                        fontSize: '18px',
                        fontWeight: '600',
                        marginTop: '20px',
                        marginBottom: '10px',
                        color: 'var(--gray-800)',
                        display: 'flex',
                        alignItems: 'center',
                        gap: '8px'
                    }}>
                        <Cloud size={20} color="#0ea5e9" />
                        {t('meters.instructions.smartmeTitle')}
                    </h3>
                    <div style={{
                        backgroundColor: 'var(--sky-100)',
                        padding: '16px',
                        borderRadius: '8px',
                        marginBottom: '16px',
                        border: '2px solid var(--sky-500)'
                    }}>
                        <p style={{
                            display: 'flex',
                            alignItems: 'center',
                            gap: '8px',
                            marginBottom: '12px'
                        }}>
                            <Star size={16} fill="#0ea5e9" color="#0ea5e9" />
                            <strong>{t('meters.instructions.smartmeDescription')}</strong>
                        </p>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px'
                        }}>
                            {t('meters.instructions.smartmeWhatIsIt')}
                        </h4>
                        <p style={{ marginBottom: '12px', fontSize: '14px' }}>
                            {t('meters.instructions.smartmeWhatIsItDesc')}
                        </p>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px'
                        }}>
                            {t('meters.instructions.smartmeAuthMethods')}
                        </h4>
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginBottom: '12px'
                        }}>
                            <div style={{ marginBottom: '12px' }}>
                                <strong style={{ color: 'var(--sky-500)' }}>1. API Key Authentication (Recommended)</strong>
                                <p style={{ marginTop: '4px', fontSize: '13px' }}>
                                    {t('meters.instructions.smartmeApiKeyDesc')}
                                </p>
                                <ul style={{ marginLeft: '20px', marginTop: '6px', fontSize: '13px' }}>
                                    <li>{t('meters.instructions.smartmeApiKeyPoint1')}</li>
                                    <li>{t('meters.instructions.smartmeApiKeyPoint2')}</li>
                                    <li>{t('meters.instructions.smartmeApiKeyPoint3')}</li>
                                </ul>
                            </div>

                            <div style={{ marginBottom: '12px' }}>
                                <strong style={{ color: 'var(--sky-500)' }}>2. Basic Authentication</strong>
                                <p style={{ marginTop: '4px', fontSize: '13px' }}>
                                    {t('meters.instructions.smartmeBasicDesc')}
                                </p>
                                <ul style={{ marginLeft: '20px', marginTop: '6px', fontSize: '13px' }}>
                                    <li>{t('meters.instructions.smartmeBasicPoint1')}</li>
                                    <li>{t('meters.instructions.smartmeBasicPoint2')}</li>
                                </ul>
                            </div>

                            <div>
                                <strong style={{ color: 'var(--sky-500)' }}>3. OAuth 2.0 Authentication</strong>
                                <p style={{ marginTop: '4px', fontSize: '13px' }}>
                                    {t('meters.instructions.smartmeOAuthDesc')}
                                </p>
                                <ul style={{ marginLeft: '20px', marginTop: '6px', fontSize: '13px' }}>
                                    <li>{t('meters.instructions.smartmeOAuthPoint1')}</li>
                                    <li>{t('meters.instructions.smartmeOAuthPoint2')}</li>
                                    <li>{t('meters.instructions.smartmeOAuthPoint3')}</li>
                                </ul>
                            </div>
                        </div>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px'
                        }}>
                            {t('meters.instructions.smartmeSetupSteps')}
                        </h4>
                        <ol style={{ marginLeft: '20px', marginBottom: '12px' }}>
                            <li>
                                <strong>{t('meters.instructions.smartmeStep1Title')}</strong>
                                <ul style={{ marginLeft: '20px', marginTop: '4px', fontSize: '14px' }}>
                                    <li>{t('meters.instructions.smartmeStep1a')}</li>
                                    <li>{t('meters.instructions.smartmeStep1b')}</li>
                                    <li>{t('meters.instructions.smartmeStep1c')}</li>
                                </ul>
                            </li>
                            <li style={{ marginTop: '8px' }}>
                                <strong>{t('meters.instructions.smartmeStep2Title')}</strong>
                                <p style={{ marginTop: '4px', fontSize: '14px' }}>
                                    {t('meters.instructions.smartmeStep2Desc')}
                                </p>
                            </li>
                            <li style={{ marginTop: '8px' }}>
                                <strong>{t('meters.instructions.smartmeStep3Title')}</strong>
                                <p style={{ marginTop: '4px', fontSize: '14px' }}>
                                    {t('meters.instructions.smartmeStep3Desc')}
                                </p>
                                <div style={{
                                    backgroundColor: 'var(--sky-50)',
                                    padding: '10px',
                                    borderRadius: '6px',
                                    marginTop: '6px',
                                    fontFamily: 'monospace',
                                    fontSize: '12px'
                                }}>
                                    <strong>{t('meters.instructions.smartmeDeviceIdExample')}</strong><br />
                                    6a7fae30-c598-4778-8f1f-a14620550274
                                </div>
                            </li>
                            <li style={{ marginTop: '8px' }}>
                                <strong>{t('meters.instructions.smartmeStep4Title')}</strong>
                                <p style={{ marginTop: '4px', fontSize: '14px' }}>
                                    {t('meters.instructions.smartmeStep4Desc')}
                                </p>
                            </li>
                            <li style={{ marginTop: '8px' }}>
                                <strong>{t('meters.instructions.smartmeStep5Title')}</strong>
                                <p style={{ marginTop: '4px', fontSize: '14px' }}>
                                    {t('meters.instructions.smartmeStep5Desc')}
                                </p>
                            </li>
                        </ol>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px'
                        }}>
                            {t('meters.instructions.smartmeApiKeySetup')}
                        </h4>
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginBottom: '12px',
                            fontSize: '13px'
                        }}>
                            <ol style={{ marginLeft: '20px', marginTop: '8px' }}>
                                <li>{t('meters.instructions.smartmeApiKeySetup1')}</li>
                                <li>{t('meters.instructions.smartmeApiKeySetup2')}</li>
                                <li>{t('meters.instructions.smartmeApiKeySetup3')}</li>
                                <li>{t('meters.instructions.smartmeApiKeySetup4')}</li>
                                <li>{t('meters.instructions.smartmeApiKeySetup5')}</li>
                            </ol>
                            <div style={{
                                backgroundColor: 'var(--sky-50)',
                                padding: '10px',
                                borderRadius: '6px',
                                marginTop: '10px',
                                fontFamily: 'monospace',
                                fontSize: '12px'
                            }}>
                                <strong>{t('meters.instructions.smartmeApiKeyExample')}</strong><br />
                                MTRH5eUjFXV8U4i1viZF2jHNoUNsnDTx
                            </div>
                        </div>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px'
                        }}>
                            {t('meters.instructions.smartmeConfigExample')}
                        </h4>
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginBottom: '12px',
                            fontFamily: 'monospace',
                            fontSize: '12px'
                        }}>
                            <strong>{t('meters.instructions.smartmeExampleTitle')}</strong><br />
                            {t('meters.instructions.smartmeAuthType')}: API Key<br />
                            {t('meters.instructions.smartmeApiKeyField')}: MTRH5eUjFXV8U4i1viZF2jHNoUNsnDTx<br />
                            {t('meters.instructions.smartmeDeviceIdField')}: 6a7fae30-c598-4778-8f1f-a14620550274<br /><br />
                            <strong>{t('meters.instructions.smartmeFeatures')}</strong><br />
                            ✓ {t('meters.instructions.smartmeFeature1')}<br />
                            ✓ {t('meters.instructions.smartmeFeature2')}<br />
                            ✓ {t('meters.instructions.smartmeFeature3')}<br />
                            ✓ {t('meters.instructions.smartmeFeature4')}
                        </div>

                        <div style={{
                            backgroundColor: 'var(--amber-100)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginTop: '12px',
                            fontSize: '13px',
                            border: '1px solid var(--amber-500)'
                        }}>
                            <strong>⚠️ {t('meters.instructions.smartmeImportantNotes')}</strong>
                            <ul style={{ marginLeft: '20px', marginTop: '8px', marginBottom: '0' }}>
                                <li>{t('meters.instructions.smartmeNote1')}</li>
                                <li>{t('meters.instructions.smartmeNote2')}</li>
                                <li>{t('meters.instructions.smartmeNote3')}</li>
                                <li>{t('meters.instructions.smartmeNote4')}</li>
                                <li>{t('meters.instructions.smartmeNote5')}</li>
                            </ul>
                        </div>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px'
                        }}>
                            {t('meters.instructions.smartmeDataCollection')}
                        </h4>
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            fontSize: '13px'
                        }}>
                            <p>{t('meters.instructions.smartmeDataCollectionDesc')}</p>
                            <ul style={{ marginLeft: '20px', marginTop: '8px' }}>
                                <li><strong>{t('meters.instructions.smartmeCollectionFreq')}</strong> {t('meters.instructions.smartmeCollectionFreqDesc')}</li>
                                <li><strong>{t('meters.instructions.smartmeDataPoints')}</strong> {t('meters.instructions.smartmeDataPointsDesc')}</li>
                                <li><strong>{t('meters.instructions.smartmeUnits')}</strong> {t('meters.instructions.smartmeUnitsDesc')}</li>
                                <li><strong>{t('meters.instructions.smartmeTimestamps')}</strong> {t('meters.instructions.smartmeTimestampsDesc')}</li>
                            </ul>
                        </div>
                    </div>

                    {/* MQTT Protocol Section */}
                    <h3 style={{
                        fontSize: '18px',
                        fontWeight: '600',
                        marginTop: '20px',
                        marginBottom: '10px',
                        color: 'var(--gray-800)',
                        display: 'flex',
                        alignItems: 'center',
                        gap: '8px'
                    }}>
                        <Rss size={20} color="#8b5cf6" />
                        {t('meters.instructions.mqttTitle')}
                    </h3>
                    <div style={{
                        backgroundColor: 'var(--purple-100)',
                        padding: '16px',
                        borderRadius: '8px',
                        marginBottom: '16px',
                        border: '2px solid var(--violet-500)'
                    }}>
                        <p style={{
                            display: 'flex',
                            alignItems: 'center',
                            gap: '8px',
                            marginBottom: '12px'
                        }}>
                            <Star size={16} fill="#8b5cf6" color="#8b5cf6" />
                            <strong>{t('meters.instructions.mqttDescription')}</strong>
                        </p>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px'
                        }}>
                            {t('meters.instructions.mqttSetupTitle')}
                        </h4>
                        <ol style={{ marginLeft: '20px', marginBottom: '12px' }}>
                            <li>{t('meters.instructions.mqttStep1')}</li>
                            <li>{t('meters.instructions.mqttStep2')}</li>
                            <li>{t('meters.instructions.mqttStep3')}</li>
                            <li>{t('meters.instructions.mqttStep4')}</li>
                            <li>{t('meters.instructions.mqttStep5')}</li>
                            <li>{t('meters.instructions.mqttStep6')}</li>
                        </ol>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px'
                        }}>
                            {t('meters.instructions.mqttFormatsTitle')}
                        </h4>
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginTop: '10px',
                            fontFamily: 'monospace',
                            fontSize: '12px'
                        }}>
                            <strong>{t('meters.instructions.mqttFormat1Title')}</strong><br />
                            {`{`}<br />
                            &nbsp;&nbsp;"device_id": "YOUR_DEVICE_ID",<br />
                            &nbsp;&nbsp;"timestamp": 1234567890000,<br />
                            &nbsp;&nbsp;"energy": 123.456,<br />
                            &nbsp;&nbsp;"power": 1500<br />
                            {`}`}<br /><br />

                            <strong>{t('meters.instructions.mqttFormat2Title')}</strong><br />
                            {`{`}<br />
                            &nbsp;&nbsp;"energy": 123.456<br />
                            {`}`}<br />
                            {t('common.or')}<br />
                            {`{`}<br />
                            &nbsp;&nbsp;"power_kwh": 123.456<br />
                            {`}`}<br /><br />

                            <strong>{t('meters.instructions.mqttFormat3Title')}</strong><br />
                            123.456
                        </div>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px'
                        }}>
                            {t('meters.instructions.mqttConfigTitle')}
                        </h4>
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginTop: '10px',
                            fontFamily: 'monospace',
                            fontSize: '13px'
                        }}>
                            <strong>{t('meters.instructions.mqttTopicLabel')}</strong> {t('meters.instructions.mqttTopicExample')}<br />
                            <strong>{t('meters.instructions.mqttBrokerLabel')}</strong> {t('meters.instructions.mqttBrokerExample')}<br />
                            <strong>{t('meters.instructions.mqttPortLabel')}</strong> {t('meters.instructions.mqttPortExample')}<br />
                            <strong>{t('meters.instructions.mqttQosLabel')}</strong> {t('meters.instructions.mqttQosExample')}<br /><br />

                            <strong>{t('meters.instructions.mqttBenefitsTitle')}</strong><br />
                            {t('meters.instructions.mqttBenefit1')}<br />
                            {t('meters.instructions.mqttBenefit2')}<br />
                            {t('meters.instructions.mqttBenefit3')}<br />
                            {t('meters.instructions.mqttBenefit4')}<br />
                            {t('meters.instructions.mqttBenefit5')}
                        </div>
                    </div>

                    {/* UDP Protocol Section */}
                    <h3 style={{
                        fontSize: '18px',
                        fontWeight: '600',
                        marginTop: '20px',
                        marginBottom: '10px',
                        color: 'var(--gray-800)',
                        display: 'flex',
                        alignItems: 'center',
                        gap: '8px'
                    }}>
                        <Radio size={20} color="#f59e0b" />
                        {t('meters.instructions.udpTitle')}
                    </h3>
                    <div style={{
                        backgroundColor: 'var(--amber-100)',
                        padding: '16px',
                        borderRadius: '8px',
                        marginBottom: '16px',
                        border: '2px solid var(--amber-500)'
                    }}>
                        <p style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                            <AlertCircle size={16} color="#f59e0b" />
                            <strong>{t('meters.instructions.udpDeprecated')}</strong>
                        </p>
                        <ol style={{ marginLeft: '20px', marginTop: '10px' }}>
                            <li>{t('meters.instructions.udpStep1')}</li>
                            <li>{t('meters.instructions.udpStep2')}</li>
                            <li>{t('meters.instructions.udpStep3')}</li>
                            <li>{t('meters.instructions.udpStep4')}</li>
                            <li><strong>{t('meters.instructions.udpStep5')}</strong></li>
                        </ol>
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginTop: '10px',
                            fontFamily: 'monospace',
                            fontSize: '13px'
                        }}>
                            <strong>{t('meters.instructions.udpExample1Title')}</strong><br />
                            {t('meters.instructions.udpPort')} 8888<br />
                            {t('meters.instructions.udpDataKey')} "a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d_power_kwh" {t('meters.instructions.udpAutoGenerated')}<br />
                            {t('meters.instructions.udpLoxoneSends')} {"{\"a1b2c3d4-e5f6-4a7b-8c9d-0e1f2a3b4c5d_power_kwh\": <v>}"}<br /><br />

                            <strong>{t('meters.instructions.udpExample2Title')}</strong><br />
                            {t('meters.instructions.udpPort')} 8888 {t('meters.instructions.udpSamePort')}<br />
                            {t('meters.instructions.udpDataKey')} "f6e5d4c3-b2a1-4098-7654-321fedcba098_power_kwh" {t('meters.instructions.udpAutoGenerated')}<br />
                            {t('meters.instructions.udpLoxoneSends')} {"{\"f6e5d4c3-b2a1-4098-7654-321fedcba098_power_kwh\": <v>}"}
                        </div>
                    </div>

                    {/* Modbus TCP Section */}
                    <h3 style={{
                        fontSize: '18px',
                        fontWeight: '600',
                        marginTop: '20px',
                        marginBottom: '10px',
                        color: 'var(--gray-800)',
                        display: 'flex',
                        alignItems: 'center',
                        gap: '8px'
                    }}>
                        <Zap size={20} color="#0284c7" />
                        {t('meters.instructions.modbusTitle')}
                    </h3>
                    <div style={{
                        backgroundColor: 'var(--sky-100)',
                        padding: '16px',
                        borderRadius: '8px',
                        marginBottom: '16px',
                        border: '2px solid var(--sky-600)'
                    }}>
                        <p style={{
                            display: 'flex',
                            alignItems: 'center',
                            gap: '8px',
                            marginBottom: '12px'
                        }}>
                            <strong>{t('meters.instructions.modbusSubtitle')}</strong>
                        </p>
                        <p style={{ marginBottom: '12px', fontSize: '14px' }}>
                            {t('meters.instructions.modbusDescription')}
                        </p>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px',
                            color: 'var(--sky-900)'
                        }}>
                            {t('meters.instructions.modbusWhatYouNeed')}
                        </h4>
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginBottom: '12px',
                            fontSize: '13px'
                        }}>
                            <ol style={{ marginLeft: '20px', marginTop: '8px', marginBottom: '8px' }}>
                                <li><strong>{t('meters.instructions.modbusNeed1')}</strong> {t('meters.instructions.modbusNeed1Desc')}</li>
                                <li><strong>{t('meters.instructions.modbusNeed2')}</strong> {t('meters.instructions.modbusNeed2Desc')}</li>
                                <li><strong>{t('meters.instructions.modbusNeed3')}</strong> {t('meters.instructions.modbusNeed3Desc')}</li>
                                <li><strong>{t('meters.instructions.modbusNeed4')}</strong> {t('meters.instructions.modbusNeed4Desc')}</li>
                                <li><strong>{t('meters.instructions.modbusNeed5')}</strong> {t('meters.instructions.modbusNeed5Desc')}</li>
                                <li><strong>{t('meters.instructions.modbusNeed6')}</strong> {t('meters.instructions.modbusNeed6Desc')}</li>
                            </ol>
                        </div>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px',
                            color: 'var(--sky-900)'
                        }}>
                            {t('meters.instructions.modbusConfigSteps')}
                        </h4>
                        <ol style={{ marginLeft: '20px', marginTop: '10px' }}>
                            <li>
                                <strong>{t('meters.instructions.modbusStep1Title')}</strong>
                                <ul style={{ marginLeft: '20px', marginTop: '4px' }}>
                                    <li>{t('meters.instructions.modbusStep1a')}</li>
                                    <li>{t('meters.instructions.modbusStep1b')}</li>
                                    <li>{t('meters.instructions.modbusStep1c')}</li>
                                </ul>
                            </li>
                            <li style={{ marginTop: '8px' }}>
                                <strong>{t('meters.instructions.modbusStep2Title')}</strong> {t('meters.instructions.modbusStep2Desc')}
                                <ul style={{ marginLeft: '20px', marginTop: '4px' }}>
                                    <li><strong>FC03</strong> - {t('meters.instructions.modbusFc03Desc')}</li>
                                    <li><strong>FC04</strong> - {t('meters.instructions.modbusFc04Desc')}</li>
                                    <li>FC01 - {t('meters.instructions.modbusFc01Desc')} | FC02 - {t('meters.instructions.modbusFc02Desc')}</li>
                                </ul>
                            </li>
                            <li style={{ marginTop: '8px' }}>
                                <strong>{t('meters.instructions.modbusStep3Title')}</strong> {t('meters.instructions.modbusStep3Desc')}
                                <ul style={{ marginLeft: '20px', marginTop: '4px' }}>
                                    <li><strong>float32</strong> - {t('meters.instructions.modbusFloat32Desc')}</li>
                                    <li>float64 - {t('meters.instructions.modbusFloat64Desc')}</li>
                                    <li>int16/int32 - {t('meters.instructions.modbusIntDesc')}</li>
                                    <li>uint16/uint32 - {t('meters.instructions.modbusUintDesc')}</li>
                                </ul>
                            </li>
                            <li style={{ marginTop: '8px' }}>
                                <strong>{t('meters.instructions.modbusStep4Title')}</strong> {t('meters.instructions.modbusStep4Desc')}
                                <ul style={{ marginLeft: '20px', marginTop: '4px' }}>
                                    <li>{t('meters.instructions.modbusStep4a')}</li>
                                    <li>{t('meters.instructions.modbusStep4b')}</li>
                                    <li>{t('meters.instructions.modbusStep4c')}</li>
                                </ul>
                            </li>
                            <li style={{ marginTop: '8px' }}>
                                <strong>{t('meters.instructions.modbusStep5Title')}</strong> {t('meters.instructions.modbusStep5Desc')}
                                <ul style={{ marginLeft: '20px', marginTop: '4px' }}>
                                    <li>{t('meters.instructions.modbusStep5a')}</li>
                                    <li>{t('meters.instructions.modbusStep5b')}</li>
                                    <li>{t('meters.instructions.modbusStep5c')}</li>
                                </ul>
                            </li>
                        </ol>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px',
                            color: 'var(--sky-900)'
                        }}>
                            {t('meters.instructions.modbusReadingManual')}
                        </h4>
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginBottom: '12px',
                            fontSize: '13px'
                        }}>
                            <table style={{ width: '100%', fontSize: '12px', borderCollapse: 'collapse' }}>
                                <thead>
                                    <tr style={{ backgroundColor: 'var(--sky-50)' }}>
                                        <th style={{ padding: '8px', textAlign: 'left', borderBottom: '2px solid var(--sky-600)' }}>
                                            {t('meters.instructions.modbusManualTerm')}
                                        </th>
                                        <th style={{ padding: '8px', textAlign: 'left', borderBottom: '2px solid var(--sky-600)' }}>
                                            {t('meters.instructions.modbusSystemField')}
                                        </th>
                                    </tr>
                                </thead>
                                <tbody>
                                    <tr>
                                        <td style={{ padding: '8px', borderBottom: '1px solid var(--gray-200)' }}>
                                            <strong>{t('meters.instructions.modbusIoAddress')}</strong>
                                        </td>
                                        <td style={{ padding: '8px', borderBottom: '1px solid var(--gray-200)' }}>
                                            {t('meters.instructions.modbusRegisterAddress')}
                                        </td>
                                    </tr>
                                    <tr>
                                        <td style={{ padding: '8px', borderBottom: '1px solid var(--gray-200)' }}>
                                            <strong>{t('meters.instructions.modbusBefehl')}</strong>
                                        </td>
                                        <td style={{ padding: '8px', borderBottom: '1px solid var(--gray-200)' }}>
                                            {t('meters.instructions.modbusFunctionCode')}
                                        </td>
                                    </tr>
                                    <tr>
                                        <td style={{ padding: '8px', borderBottom: '1px solid var(--gray-200)' }}>
                                            <strong>{t('meters.instructions.modbusDatentyp')}</strong>
                                        </td>
                                        <td style={{ padding: '8px', borderBottom: '1px solid var(--gray-200)' }}>
                                            {t('meters.instructions.modbusDataType')}
                                        </td>
                                    </tr>
                                    <tr>
                                        <td style={{ padding: '8px' }}>
                                            <strong>{t('meters.instructions.modbusWirkenergie')}</strong>
                                        </td>
                                        <td style={{ padding: '8px' }}>
                                            {t('meters.instructions.modbusImportExportRegister')}
                                        </td>
                                    </tr>
                                </tbody>
                            </table>
                        </div>

                        <h4 style={{
                            fontSize: '15px',
                            fontWeight: '600',
                            marginTop: '16px',
                            marginBottom: '8px',
                            color: 'var(--sky-900)'
                        }}>
                            {t('meters.instructions.modbusCommonConfigs')}
                        </h4>
                        <div style={{
                            backgroundColor: 'var(--surface)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginBottom: '12px',
                            fontFamily: 'monospace',
                            fontSize: '12px'
                        }}>
                            <strong>{t('meters.instructions.modbusConfig1Title')}</strong><br />
                            IP: 192.168.1.100:502<br />
                            {t('meters.instructions.modbusUnitId')}: 1<br />
                            {t('meters.instructions.modbusFunction')}: FC03<br />
                            {t('meters.instructions.modbusDataType')}: float32<br />
                            {t('meters.instructions.modbusImportRegister')}: 0<br />
                            {t('meters.instructions.modbusExport')}: {t('meters.instructions.modbusDisabled')}<br /><br />

                            <strong>{t('meters.instructions.modbusConfig2Title')}</strong><br />
                            IP: 192.168.1.100:502<br />
                            {t('meters.instructions.modbusUnitId')}: 1<br />
                            {t('meters.instructions.modbusFunction')}: FC03<br />
                            {t('meters.instructions.modbusDataType')}: float32<br />
                            {t('meters.instructions.modbusImportRegister')}: 0<br />
                            {t('meters.instructions.modbusExportRegister')}: ✓ {t('meters.instructions.modbusEnabled')} → 100<br /><br />

                            <strong>{t('meters.instructions.modbusConfig3Title')}</strong><br />
                            IP: 192.168.1.100:502<br />
                            {t('meters.instructions.modbusUnitId')}: 1<br />
                            {t('meters.instructions.modbusFunction')}: FC04 {t('meters.instructions.modbusDifferent')}<br />
                            {t('meters.instructions.modbusDataType')}: float32<br />
                            {t('meters.instructions.modbusImportRegister')}: 0
                        </div>

                        <div style={{
                            backgroundColor: 'var(--amber-100)',
                            padding: '12px',
                            borderRadius: '6px',
                            marginTop: '12px',
                            fontSize: '13px',
                            border: '1px solid var(--amber-500)'
                        }}>
                            <strong>{t('meters.instructions.modbusImportantNotes')}</strong>
                            <ul style={{ marginLeft: '20px', marginTop: '8px', marginBottom: '0' }}>
                                <li>{t('meters.instructions.modbusNote1')}</li>
                                <li>{t('meters.instructions.modbusNote2')}</li>
                                <li>{t('meters.instructions.modbusNote3')}</li>
                                <li>{t('meters.instructions.modbusNote4')}</li>
                                <li>{t('meters.instructions.modbusNote5')}</li>
                            </ul>
                        </div>
                    </div>

                    {/* Testing Section */}
                    <h3 style={{
                        fontSize: '18px',
                        fontWeight: '600',
                        marginTop: '20px',
                        marginBottom: '10px',
                        color: 'var(--gray-800)',
                        display: 'flex',
                        alignItems: 'center',
                        gap: '8px'
                    }}>
                        <Settings size={20} color="#3b82f6" />
                        {t('meters.instructions.testingTitle')}
                    </h3>
                    <div style={{
                        backgroundColor: 'var(--blue-100)',
                        padding: '16px',
                        borderRadius: '8px',
                        marginBottom: '16px',
                        border: '1px solid var(--blue-500)'
                    }}>
                        <p><strong>{t('meters.instructions.testingIntro')}</strong></p>
                        <ul style={{ marginLeft: '20px', marginTop: '10px' }}>
                            <li>{t('meters.instructions.testingPoint1')}</li>
                            <li>{t('meters.instructions.testingPoint2')}</li>
                            <li>{t('meters.instructions.testingPoint3')}</li>
                            <li>{t('meters.instructions.testingPoint4')}</li>
                        </ul>
                    </div>

                    {/* Troubleshooting Section */}
                    <h3 style={{
                        fontSize: '18px',
                        fontWeight: '600',
                        marginTop: '20px',
                        marginBottom: '10px',
                        color: 'var(--gray-800)',
                        display: 'flex',
                        alignItems: 'center',
                        gap: '8px'
                    }}>
                        <AlertCircle size={20} color="#f59e0b" />
                        {t('meters.instructions.troubleshootingTitle')}
                    </h3>
                    <div style={{
                        backgroundColor: 'var(--amber-100)',
                        padding: '16px',
                        borderRadius: '8px',
                        border: '1px solid var(--amber-500)'
                    }}>
                        <ul style={{ marginLeft: '20px' }}>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingLoxoneLabel')}</strong>{' '}
                                {t('meters.instructions.troubleshootingLoxoneWebSocket')}
                            </li>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingLoxoneLabel')}</strong>{' '}
                                {t('meters.instructions.troubleshootingLoxoneAuth')}
                            </li>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingLoxoneLabel')}</strong>{' '}
                                {t('meters.instructions.troubleshootingLoxoneDevice')}
                            </li>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingSmartmeLabel')}</strong>{' '}
                                {t('meters.instructions.troubleshootingSmartmeApi')}
                            </li>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingSmartmeLabel')}</strong>{' '}
                                {t('meters.instructions.troubleshootingSmartmeAuth')}
                            </li>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingSmartmeLabel')}</strong>{' '}
                                {t('meters.instructions.troubleshootingSmartmeDevice')}
                            </li>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingModbusLabel')}</strong> {t('meters.instructions.troubleshootingModbus1')}{' '}
                                <code style={{
                                    backgroundColor: 'var(--surface)',
                                    padding: '2px 6px',
                                    borderRadius: '4px'
                                }}>
                                    ping YOUR_DEVICE_IP
                                </code>
                            </li>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingModbusLabel')}</strong> {t('meters.instructions.troubleshootingModbus2')}
                            </li>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingModbusLabel')}</strong> {t('meters.instructions.troubleshootingModbus3')}
                            </li>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingModbusLabel')}</strong> {t('meters.instructions.troubleshootingModbus4')}
                            </li>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingMqttLabel')}</strong> {t('meters.instructions.troubleshootingMqttBroker')}{' '}
                                <code style={{
                                    backgroundColor: 'var(--surface)',
                                    padding: '2px 6px',
                                    borderRadius: '4px'
                                }}>
                                    sudo systemctl status mosquitto
                                </code>
                            </li>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingMqttLabel')}</strong> {t('meters.instructions.troubleshootingMqttSubscribe')}{' '}
                                <code style={{
                                    backgroundColor: 'var(--surface)',
                                    padding: '2px 6px',
                                    borderRadius: '4px'
                                }}>
                                    mosquitto_sub -h localhost -t "meters/#"
                                </code>
                            </li>
                            <li>
                                <strong>{t('meters.instructions.troubleshootingMqttLabel')}</strong> {t('meters.instructions.troubleshootingMqttPublish')}{' '}
                                <code style={{
                                    backgroundColor: 'var(--surface)',
                                    padding: '2px 6px',
                                    borderRadius: '4px'
                                }}>
                                    mosquitto_pub -h localhost -t "test" -m "hello"
                                </code>
                            </li>
                            <li>
                                {t('meters.instructions.troubleshootingService')}{' '}
                                <code style={{
                                    backgroundColor: 'var(--surface)',
                                    padding: '2px 6px',
                                    borderRadius: '4px'
                                }}>
                                    sudo systemctl status zev-billing
                                </code>
                            </li>
                            <li>
                                {t('meters.instructions.troubleshootingLogs')}{' '}
                                <code style={{
                                    backgroundColor: 'var(--surface)',
                                    padding: '2px 6px',
                                    borderRadius: '4px'
                                }}>
                                    journalctl -u zev-billing -f
                                </code>
                            </li>
                            <li>
                                {t('meters.instructions.troubleshootingNetwork')}{' '}
                                <code style={{
                                    backgroundColor: 'var(--surface)',
                                    padding: '2px 6px',
                                    borderRadius: '4px'
                                }}>
                                    ping YOUR_LOXONE_IP
                                </code>
                            </li>
                            <li>{t('meters.instructions.troubleshootingMonitor')}</li>
                        </ul>
                    </div>
                </div>

                <button
                    onClick={onClose}
                    style={{
                        width: '100%',
                        marginTop: '24px',
                        padding: '12px',
                        backgroundColor: 'var(--bs-blue)',
                        color: 'white',
                        border: 'none',
                        borderRadius: '6px',
                        fontSize: '14px',
                        fontWeight: '500',
                        cursor: 'pointer'
                    }}
                >
                    {t('common.close')}
                </button>
            </div>
        </div>
    );
}