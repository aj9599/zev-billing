import { useEffect, useState } from 'react';
import { Eye, Download, Trash2, CheckCircle2, Circle } from 'lucide-react';
import CardMenu from '../../../ui/CardMenu';
import type { Invoice, User } from '../../../../types';
import { useTranslation } from '../../../../i18n';
import { formatDate, getStatusColor, paymentBadge, invoiceStatusLabel } from '../../utils/billingUtils';
import { api } from '../../../../api/client';
import { notify } from '../../../../utils/toast';

interface InvoiceCardProps {
  invoice: Invoice;
  user: User | undefined;
  onView: (id: number) => void;
  onDownload: (invoice: Invoice) => void;
  onDelete: (id: number) => void;
}

export default function InvoiceCard({
  invoice,
  user,
  onView,
  onDownload,
  onDelete
}: InvoiceCardProps) {
  const { t } = useTranslation();
  const statusColors = getStatusColor(invoice.status);
  const isArchived = !user?.is_active;
  const userName = user ? `${user.first_name} ${user.last_name}` : '-';

  const [paymentStatus, setPaymentStatus] = useState(invoice.payment_status || 'unpaid');
  const [savingPayment, setSavingPayment] = useState(false);
  // Follow changes made elsewhere (e.g. in the invoice view) after a refresh.
  useEffect(() => { setPaymentStatus(invoice.payment_status || 'unpaid'); }, [invoice.payment_status]);
  const pay = paymentBadge(paymentStatus, invoice.period_end, t);
  const isPaid = paymentStatus === 'paid';

  const togglePayment = async () => {
    const next = isPaid ? 'unpaid' : 'paid';
    setSavingPayment(true);
    const prev = paymentStatus;
    setPaymentStatus(next); // optimistic
    try {
      await api.updateInvoicePayment(invoice.id, next);
      notify.success(next === 'paid' ? t('billing.markedPaid') : t('billing.markedUnpaid'));
    } catch (err: any) {
      setPaymentStatus(prev);
      notify.error(t('billing.paymentUpdateFailed') + (err?.message ? ': ' + err.message : ''));
    } finally {
      setSavingPayment(false);
    }
  };

  return (
    <article
      aria-label={`Invoice ${invoice.invoice_number}`}
      style={{
        backgroundColor: isArchived ? 'var(--gray-50)' : 'var(--surface)',
        borderRadius: '12px',
        padding: '16px',
        marginBottom: '10px',
        border: '1px solid var(--gray-200)',
        boxShadow: '0 1px 3px rgba(0,0,0,0.06)',
        width: '100%',
        boxSizing: 'border-box'
      }}
    >
      <div style={{ marginBottom: '12px', position: 'relative' }}>
        <div style={{ position: 'absolute', top: 0, right: 0 }}>
          <CardMenu items={[
            { key: 'pdf', label: t('billing.pdfBtn'), icon: <Download size={15} />, onClick: () => onDownload(invoice) },
            { key: 'delete', label: t('billing.deleteBtn'), icon: <Trash2 size={15} />, onClick: () => onDelete(invoice.id), danger: true },
          ]} />
        </div>
        <div style={{
          fontSize: '12px',
          fontFamily: 'monospace',
          color: 'var(--gray-400)',
          marginBottom: '4px',
          paddingRight: '52px'
        }}>
          {invoice.invoice_number}
        </div>

        <h3 style={{
          fontSize: '16px',
          fontWeight: '600',
          marginBottom: '8px',
          paddingRight: '52px',
          color: 'var(--gray-800)'
        }}>
          {userName}
          {isArchived && (
            <span style={{
              color: 'var(--gray-400)',
              fontSize: '11px',
              marginLeft: '6px'
            }}>
              ({t('billing.archived')})
            </span>
          )}
        </h3>

        <div style={{
          fontSize: '13px',
          color: 'var(--gray-500)',
          marginBottom: '4px'
        }}>
          <time dateTime={invoice.period_start}>
            {formatDate(invoice.period_start)}
          </time>
          {' – '}
          <time dateTime={invoice.period_end}>
            {formatDate(invoice.period_end)}
          </time>
        </div>

        <div style={{
          fontSize: '18px',
          fontWeight: '700',
          color: 'var(--gray-800)',
          marginBottom: '8px'
        }}>
          {invoice.currency} {invoice.total_amount.toFixed(2)}
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: '8px', marginBottom: '8px' }}>
          <span style={{
            display: 'inline-block',
            padding: '3px 12px',
            borderRadius: '20px',
            fontSize: '11px',
            fontWeight: '700',
            backgroundColor: statusColors.bg,
            color: statusColors.color
          }}>
            {invoiceStatusLabel(invoice.status, t)}
          </span>
          <span style={{
            display: 'inline-block',
            padding: '3px 10px',
            borderRadius: '20px',
            fontSize: '11px',
            fontWeight: '700',
            backgroundColor: pay.bg,
            color: pay.color,
            marginLeft: '6px'
          }}>
            {pay.label}
          </span>
        </div>

        <div style={{ fontSize: '12px', color: 'var(--gray-400)' }}>
          {t('billing.generated')}: <time dateTime={invoice.generated_at}>
            {formatDate(invoice.generated_at)}
          </time>
        </div>
      </div>

      <button
        onClick={togglePayment}
        disabled={savingPayment}
        style={{
          width: '100%',
          marginBottom: '8px',
          height: '40px',
          borderRadius: '9px',
          border: isPaid ? '1px solid rgba(16,185,129,0.3)' : '1px solid var(--gray-200)',
          backgroundColor: isPaid ? 'rgba(16,185,129,0.1)' : 'var(--surface)',
          color: isPaid ? 'var(--emerald-600)' : 'var(--gray-500)',
          fontSize: '14px',
          fontWeight: 600,
          cursor: savingPayment ? 'not-allowed' : 'pointer',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          gap: '6px'
        }}
      >
        {isPaid ? <CheckCircle2 size={14} /> : <Circle size={14} />}
        {isPaid ? t('billing.markUnpaid') : t('billing.markPaid')}
      </button>

      <button
        onClick={() => onView(invoice.id)}
        title={t('billing.viewBtn')}
        style={{
          width: '100%',
          height: '40px',
          backgroundColor: 'var(--surface)',
          color: 'var(--gray-700)',
          border: '1px solid var(--gray-200)',
          borderRadius: '9px',
          fontSize: '14px',
          fontWeight: '600',
          cursor: 'pointer',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          gap: '6px'
        }}
      >
        <Eye size={15} />
        <span>{t('billing.viewBtn')}</span>
      </button>
    </article>
  );
}
