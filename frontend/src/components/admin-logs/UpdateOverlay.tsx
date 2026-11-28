import { AlertTriangle, X } from 'lucide-react';
import { useTranslation } from '../../i18n';

interface UpdateOverlayProps {
  show: boolean;
  progress: number;
  message?: string;
  error?: string;
  onDismissError?: () => void;
}

export const UpdateOverlay = ({ show, progress, message, error, onDismissError }: UpdateOverlayProps) => {
  const { t } = useTranslation();

  if (!show) return null;

  const hasError = !!error;

  return (
    <div style={{
      position: 'fixed',
      top: 0,
      left: 0,
      right: 0,
      bottom: 0,
      backgroundColor: 'rgba(0, 0, 0, 0.85)',
      zIndex: 9999,
      display: 'flex',
      alignItems: 'center',
      justifyContent: 'center',
      backdropFilter: 'blur(4px)'
    }}>
      <div style={{
        backgroundColor: 'var(--surface)',
        borderRadius: '20px',
        padding: '48px',
        maxWidth: '500px',
        width: '90%',
        boxShadow: '0 20px 60px rgba(0, 0, 0, 0.4)',
        textAlign: 'center',
        position: 'relative'
      }}>
        {hasError ? (
          <>
            {onDismissError && (
              <button
                onClick={onDismissError}
                style={{
                  position: 'absolute',
                  top: '16px',
                  right: '16px',
                  background: 'none',
                  border: 'none',
                  cursor: 'pointer',
                  padding: '4px',
                  color: 'var(--gray-400)'
                }}
              >
                <X size={20} />
              </button>
            )}
            <div style={{
              width: '80px',
              height: '80px',
              margin: '0 auto 24px',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              backgroundColor: 'rgba(239, 68, 68, 0.1)',
              borderRadius: '50%'
            }}>
              <AlertTriangle size={40} style={{ color: 'var(--red-500)' }} />
            </div>

            <h2 style={{
              fontSize: '24px',
              fontWeight: '700',
              marginBottom: '12px',
              color: 'var(--red-500)'
            }}>
              {t('logs.updateFailed')}
            </h2>

            <div style={{
              backgroundColor: 'var(--red-50)',
              border: '1px solid var(--red-200)',
              borderRadius: '12px',
              padding: '16px',
              marginBottom: '24px',
              textAlign: 'left'
            }}>
              <pre style={{
                fontSize: '12px',
                color: 'var(--red-800)',
                whiteSpace: 'pre-wrap',
                wordBreak: 'break-word',
                margin: 0,
                fontFamily: 'monospace',
                maxHeight: '200px',
                overflow: 'auto'
              }}>
                {error}
              </pre>
            </div>

            {onDismissError && (
              <button
                onClick={onDismissError}
                style={{
                  padding: '10px 24px',
                  backgroundColor: 'var(--red-500)',
                  color: 'white',
                  border: 'none',
                  borderRadius: '8px',
                  fontSize: '14px',
                  fontWeight: '600',
                  cursor: 'pointer'
                }}
              >
                {t('common.close') || 'Close'}
              </button>
            )}
          </>
        ) : (
          <>
            <div style={{
              width: '80px',
              height: '80px',
              margin: '0 auto 24px',
              border: '4px solid var(--gray-200)',
              borderTop: '4px solid var(--brand)',
              borderRadius: '50%',
              animation: 'spin 1s linear infinite'
            }}></div>

            <h2 style={{
              fontSize: '24px',
              fontWeight: '700',
              marginBottom: '12px',
              color: 'var(--gray-800)'
            }}>
              {t('logs.updatingSystem')}
            </h2>

            <p style={{
              fontSize: '14px',
              color: 'var(--gray-500)',
              marginBottom: '32px',
              minHeight: '20px'
            }}>
              {message || t('logs.updateInProgress')}
            </p>

            <div style={{
              width: '100%',
              height: '12px',
              backgroundColor: 'var(--gray-200)',
              borderRadius: '6px',
              overflow: 'hidden',
              marginBottom: '16px'
            }}>
              <div style={{
                width: `${progress}%`,
                height: '100%',
                backgroundColor: 'var(--brand)',
                transition: 'width 0.3s ease',
                borderRadius: '6px'
              }}></div>
            </div>

            <p style={{
              fontSize: '16px',
              fontWeight: '600',
              color: 'var(--brand)'
            }}>
              {progress}%
            </p>

            <p style={{
              fontSize: '12px',
              color: 'var(--gray-400)',
              marginTop: '16px'
            }}>
              {t('logs.doNotCloseWindow')}
            </p>
          </>
        )}
      </div>
    </div>
  );
};
