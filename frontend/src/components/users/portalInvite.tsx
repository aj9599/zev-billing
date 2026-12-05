import { Send, CheckCircle2 } from 'lucide-react';
import type { User as UserType } from '../../types';

// Tenant portal invitations: the owner mails a tenant the link to the tenant
// portal and the steps to sign up there, from the ⋯ menu or when creating the
// tenant.

/** Why invitations cannot be sent, as a sentence for the owner. */
export function inviteReasonText(reason: string | undefined, t: (k: string) => string): string {
  switch (reason) {
    case 'not_paired': return t('users.portalInvite.notPaired');
    case 'remote_off': return t('users.portalInvite.remoteOff');
    case 'mail_not_ready': return t('users.portalInvite.mailNotReady');
    case 'no_email': return t('users.portalInvite.noEmail');
    case 'no_access': return t('users.portalInvite.noAccess');
    case 'not_tenant': return t('users.portalInvite.notTenant');
    default: return t('users.portalInvite.failed');
  }
}

/** Turns an error of api.sendPortalInvite into a sentence for the owner. */
export function inviteErrorText(err: unknown, t: (k: string) => string): string {
  const raw = err instanceof Error ? err.message : String(err);
  try {
    const j = JSON.parse(raw);
    if (j.reason === 'send_failed') return `${t('users.portalInvite.failed')} ${j.error || ''}`.trim();
    return inviteReasonText(j.reason, t);
  } catch {
    return `${t('users.portalInvite.failed')} ${raw}`.trim();
  }
}

function shortDate(iso?: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  return isNaN(d.getTime()) ? '' : d.toLocaleDateString('de-CH');
}

export function isInvited(user: UserType): boolean {
  return !!user.portal_invited_at;
}

/** Small chip next to the e-mail: tenant uses the portal / was invited. */
export function PortalStatusChip({ user, t }: { user: UserType; t: (k: string) => string }) {
  if (user.user_type !== 'regular') return null;
  const base: React.CSSProperties = {
    display: 'inline-flex', alignItems: 'center', gap: '4px',
    padding: '2px 7px', borderRadius: '6px', fontSize: '11px', fontWeight: 600,
    whiteSpace: 'nowrap',
  };
  if (user.portal_last_login) {
    return (
      <span title={`${t('users.portalInvite.lastLogin')} ${shortDate(user.portal_last_login)}`}
        style={{ ...base, backgroundColor: 'var(--green-50)', color: 'var(--green-700)' }}>
        <CheckCircle2 size={11} /> {t('users.portalInvite.active')}
      </span>
    );
  }
  if (user.portal_invited_at) {
    return (
      <span title={t('users.portalInvite.invitedHint')}
        style={{ ...base, backgroundColor: 'var(--gray-100)', color: 'var(--gray-600)' }}>
        <Send size={11} /> {t('users.portalInvite.invitedOn')} {shortDate(user.portal_invited_at)}
      </span>
    );
  }
  return null;
}
