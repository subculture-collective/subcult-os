import { useEffect, useRef, useState } from 'react';
import QRCode from 'qrcode';
import { TicketStub } from '../ui/TicketStub';
import { GiveBackTicket } from '../components/GiveBackTicket';
import { api } from '../api';
import type { TicketDTO } from '../domain';
import {
  publicCardClass,
  publicEyebrowClass,
  publicFieldLabelClass,
  publicMutedTextClass,
  publicPageInnerClass,
  publicPageShellClass,
  publicPrimaryButtonClass,
  publicSecondaryButtonClass,
  publicStatusPillClass,
} from '../modules/publicUi/publicUi';
import { formatShowTimeInFull, showCalendarPath } from '../modules/showTime/showTime';
import {
  cancelledShowPaymentCopy,
  formatTicketCode,
  ticketJourneyCodeCopy,
  ticketJourneyDisplayName,
  ticketJourneyPaymentBadge,
  ticketJourneyPaymentLabel,
  ticketJourneyPaymentSummary,
  ticketJourneyStatusBadge,
  ticketJourneyStatusCopy,
  ticketJourneyStatusLabel,
  ticketPaymentAllowsAdmission,
  ticketPaymentEnded,
} from '../modules/tickets/ticketJourney';

function formatHumanTime(value: string | null) {
  if (!value) {
    return 'Not checked in yet';
  }

  const timestamp = new Date(value);

  if (Number.isNaN(timestamp.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(timestamp);
}

function ticketStatusTone(ticket: TicketDTO) {
  if (ticket.eventCancelled) return 'danger';
  if (!ticketPaymentAllowsAdmission(ticket.paymentStatus)) return ticketPaymentEnded(ticket.paymentStatus) ? 'danger' : 'warning';
  return ticket.status === 'checked_in' ? 'success' : 'warning';
}

function ticketPaymentTone(paymentStatus: TicketDTO['paymentStatus']) {
  switch (paymentStatus) {
    case 'free':
    case 'paid':
      return 'success';
    case 'cancelled':
    case 'refunded':
      return 'danger';
    case 'pending':
    default:
      return 'warning';
  }
}

function ticketArrivalNotes({ paymentStatus, eventCancelled, eventPostponed }: TicketDTO) {
  if (eventCancelled) return `The show is cancelled, so there is no door to come to.${paymentStatus === 'paid' ? ' The organizer handles your refund. This page shows when it has been made.' : ''}`;
  if (paymentStatus === 'pending') return 'Payment is still pending. Refresh after checkout completes; the door will only accept paid/free tickets.';
  if (ticketPaymentEnded(paymentStatus)) return 'This ticket no longer gets you in. Contact the organizer if you need help.';
  if (!ticketPaymentAllowsAdmission(paymentStatus)) return 'This ticket is not ready for entry. Contact the organizer if you need help with payment.';
  if (eventPostponed) return 'There is no date to come yet. Keep this ticket: it gets you in on the new date.';
  return 'Show this QR code or ticket code at the door. Staff scanners read the ticket code embedded in the QR pass.';
}

export function TicketView({ code }: { code: string }) {
	const [ticket, setTicket] = useState<TicketDTO | null>(null);
	const [qr, setQr] = useState<{ code: string; dataUrl: string } | null>(null);
	const [loading, setLoading] = useState(true);
	const [error, setError] = useState<string | null>(null);
	const [refreshTick, setRefreshTick] = useState(0);
	const [qrFailedCode, setQrFailedCode] = useState<string | null>(null);
	const loadedCode = useRef<string | null>(null);

  useEffect(() => {
    let cancelled = false;

	async function load() {
		setLoading(true);
		setError(null);
		if (loadedCode.current !== code) {
			setTicket(null);
			setQr(null);
			setQrFailedCode(null);
		}

      try {
        const loaded = await api<TicketDTO>(`/api/tickets/${encodeURIComponent(code)}`);
        if (!cancelled) {
          loadedCode.current = code;
          setTicket(loaded);
        }
      } catch (caught) {
        if (!cancelled) {
          setError(caught instanceof Error ? caught.message : 'Unable to load ticket');
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    }

    void load();

    return () => {
      cancelled = true;
    };
  }, [code, refreshTick]);

  useEffect(() => {
    let cancelled = false;

	async function buildQr() {
		setQrFailedCode(null);
		if (!ticket?.code) {
			setQr(null);
			return;
		}

		const qrCode = ticket.code;
		setQr(null);

		try {
			const generated = await QRCode.toDataURL(qrCode, {
				color: { dark: '#171717', light: '#ffffff' },
				errorCorrectionLevel: 'M',
				margin: 1,
				scale: 8,
        });

		if (!cancelled) {
			setQr({ code: qrCode, dataUrl: generated });
		}
	} catch {
		if (!cancelled) {
			setQr(null);
			setQrFailedCode(qrCode);
		}
	}
    }

    void buildQr();

    return () => {
      cancelled = true;
    };
	}, [ticket?.code]);

  return (
    <main className={publicPageShellClass}>
      <section className={`${publicPageInnerClass} max-w-2xl`}>
        <div className="flex items-center justify-between gap-3">
          <div>
            <p className={publicEyebrowClass}>Ticket</p>
            <h1 className="mt-2 text-3xl font-bold text-fg-primary sm:text-4xl">Your ticket</h1>
          </div>
          <a className={publicSecondaryButtonClass} href="/discover">
            Discover
          </a>
        </div>

        <div className="space-y-4">
          <p className={`${publicMutedTextClass} leading-6`}>Your reservation is on this page. Keep it open or save the code for the door.</p>

          {loading ? <div className={`${publicCardClass} ${publicMutedTextClass}`}>Loading ticket…</div> : null}
          {error ? <div role="alert" className="border border-status-danger/20 bg-status-surface-danger px-4 py-3 text-sm font-bold text-status-danger">
            <p>{error}</p>
            {ticket ? <p className="mt-2">Showing the last loaded ticket. Its payment and check-in status may have changed.</p> : null}
          </div> : null}
          <button className={publicSecondaryButtonClass} type="button" disabled={loading} onClick={() => setRefreshTick((value) => value + 1)}>
            {loading ? 'Refreshing ticket…' : error ? 'Retry ticket' : 'Refresh ticket status'}
          </button>

          {ticket ? (
            <>
              {ticket.eventCancelled ? (
                <p role="alert" className="border border-status-danger/20 bg-status-surface-danger px-4 py-3 text-sm font-bold text-status-danger">
                  This show is cancelled. {cancelledShowPaymentCopy(ticket)}
                </p>
              ) : null}
              {ticket.eventPostponed && ticketPaymentAllowsAdmission(ticket.paymentStatus) ? (
                <p role="status" className="border border-status-warning/20 bg-status-surface-warning px-4 py-3 text-sm font-bold leading-6 text-status-warning">
                  This show is postponed and has no new date yet. Your ticket stays valid, and this page shows the new date once there is one.
                  {ticket.paymentStatus === 'paid' ? ' If you do not want to wait, ask the organizer for a full refund.' : ''}
                </p>
              ) : null}
              {ticket.show?.movedFrom && !ticket.eventCancelled && !ticket.eventPostponed && ticketPaymentAllowsAdmission(ticket.paymentStatus) ? (
                <p role="status" className="border border-status-warning/20 bg-status-surface-warning px-4 py-3 text-sm font-bold leading-6 text-status-warning">
                  The date changed. This show was planned for {formatShowTimeInFull(ticket.show.movedFrom, ticket.show.timeZone)}. It is now on {formatShowTimeInFull(ticket.show.startsAt, ticket.show.timeZone)}, and your ticket is still valid.
                  {ticket.paymentStatus === 'paid' ? ' If you cannot come, ask the organizer for a full refund before the show starts.' : ''}
                </p>
              ) : null}
              <div className="overflow-hidden rounded-hero border border-stroke-subtle bg-surface-panel">
                <TicketStub kicker="Subcult OS / Admit one" className="rounded-b-none">
                  <div className="mt-4 flex flex-wrap items-start justify-between gap-3">
                    <h2 className="font-display text-3xl uppercase leading-none [overflow-wrap:anywhere] sm:text-4xl">{ticket.show?.title ?? `Ticket ${ticket.code}`}</h2>
                    <span className={`${publicStatusPillClass(ticketStatusTone(ticket))} shrink-0`}>{ticketJourneyStatusBadge(ticket)}</span>
                  </div>
                  <div className="mb-4 mt-2 space-y-1 text-sm [overflow-wrap:anywhere]">
                    {ticket.show ? (
                      <>
                        <p className="font-bold">{ticket.eventPostponed ? `Postponed. It was planned for ${formatShowTimeInFull(ticket.show.startsAt, ticket.show.timeZone)}` : formatShowTimeInFull(ticket.show.startsAt, ticket.show.timeZone)}</p>
                        <p>{ticket.show.locationDisplay}</p>
                      </>
                    ) : null}
                    <p>{ticketJourneyDisplayName(ticket)}</p>
                  </div>
                </TicketStub>

                <div className="ticket-perforation" aria-hidden="true" />

                <div className="grid gap-3 px-6 pt-5 text-sm font-semibold text-fg-secondary sm:grid-cols-2">
                  <p>Payment: {ticket.refundFailed ? 'refund failed' : ticket.paidBackOutside ? 'paid back by the organizer' : ticket.paymentStatus}</p>
                  <p>Status: {ticketPaymentEnded(ticket.paymentStatus) ? 'no longer valid' : ticket.status}</p>
                </div>

                <div className="p-6">
                <div className="flex flex-col items-center text-center">
				<div className="flex h-56 w-56 items-center justify-center border border-stroke-subtle bg-surface-panel p-4" aria-label="Ticket QR code">
					{qr?.code === ticket.code ? (
						<img className="h-full w-full" src={qr.dataUrl} alt={`QR code for ticket ${ticket.code}`} />
					) : qrFailedCode === ticket.code ? (
                      <span role="status" className="text-sm font-bold text-fg-secondary">QR unavailable. Show the ticket code below for manual entry.</span>
                    ) : (
                      <span className="text-xs font-bold uppercase tracking-[0.2em] text-fg-muted">Preparing QR</span>
                    )}
                  </div>
                  <p className="mt-4 max-w-full break-all text-center font-mono text-sm tracking-[0.12em] text-fg-secondary">{ticket.code}</p>
                  <p className="mt-2 text-sm text-fg-muted">{ticketJourneyCodeCopy(ticket)}</p>
                </div>
                </div>
              </div>

              {ticket.show?.publicUrl ? (
                <div className="flex flex-wrap gap-2">
                  {ticketPaymentAllowsAdmission(ticket.paymentStatus) && !ticket.eventCancelled && !ticket.eventPostponed ? (
                    <a className={publicPrimaryButtonClass} href={showCalendarPath(ticket.eventId)}>Add to calendar</a>
                  ) : null}
                  <a className={publicSecondaryButtonClass} href={ticket.show.publicUrl}>About the show</a>
                </div>
              ) : null}

              <div className="grid gap-4 sm:grid-cols-2">
                <div className={publicCardClass}>
                  <div className="flex items-start justify-between gap-3">
                    <div>
                      <p className={publicEyebrowClass}>Payment status</p>
                      <p className="mt-2 text-2xl font-bold tracking-[-0.03em] text-fg-primary">{ticketJourneyPaymentLabel(ticket)}</p>
                    </div>
                    <span className={publicStatusPillClass(ticketPaymentTone(ticket.paymentStatus))}>{ticketJourneyPaymentBadge(ticket)}</span>
                  </div>

                  <p className="mt-3 text-sm leading-6 text-fg-secondary">{ticketJourneyPaymentSummary(ticket)}</p>
                  {ticket.refundPolicy ? (
                    <div className="mt-3 text-sm leading-6 text-fg-secondary">
                      <p className="font-semibold text-fg-primary">Refunds</p>
                      <p className="whitespace-pre-wrap [overflow-wrap:anywhere]">{ticket.refundPolicy}</p>
                    </div>
                  ) : null}
                </div>

                <div className={publicCardClass}>
                  <div className="flex items-start justify-between gap-3">
                    <div>
                      <p className={publicEyebrowClass}>Status</p>
                      <p className="mt-2 text-2xl font-bold tracking-[-0.03em] text-fg-primary">{ticketPaymentEnded(ticket.paymentStatus) ? 'No longer valid' : ticketJourneyStatusLabel(ticket.status)}</p>
                    </div>
                    <span className={publicStatusPillClass(ticketStatusTone(ticket))}>{ticketJourneyStatusBadge(ticket)}</span>
                  </div>

                  <p className="mt-3 text-sm leading-6 text-fg-secondary">
                    {ticketJourneyStatusCopy(ticket, formatHumanTime(ticket.checkedInAt))}
                  </p>
                </div>
              </div>

              <div className={publicCardClass}>
                <p className="text-xl font-bold tracking-[-0.03em] text-fg-primary">Arrival notes</p>
                <p className="mt-2 text-sm leading-6 text-fg-secondary">{ticketArrivalNotes(ticket)}</p>
                <div className="mt-5 grid gap-3 sm:grid-cols-2">
                  <div className="border border-stroke-subtle bg-surface-inset p-4">
                    <p className={publicFieldLabelClass}>Name</p>
                    <p className="mt-2 text-sm font-bold text-fg-primary">{ticketJourneyDisplayName(ticket)}</p>
                  </div>
                  <div className="border border-stroke-subtle bg-surface-inset p-4">
                    <p className={publicFieldLabelClass}>Email</p>
                    <p className="mt-2 break-words text-sm font-bold text-fg-primary">{ticket.email}</p>
                  </div>
                  <div className="border border-stroke-subtle bg-surface-inset p-4">
                    <p className={publicFieldLabelClass}>Checked in</p>
                    <p className="mt-2 text-sm font-bold text-fg-primary">{formatHumanTime(ticket.checkedInAt)}</p>
                  </div>
                  <div className="border border-stroke-subtle bg-surface-inset p-4">
                    <p className={publicFieldLabelClass}>Ticket code</p>
                    <p className="mt-2 text-sm font-bold text-fg-primary">{formatTicketCode(ticket.code)}</p>
                  </div>
                </div>
              </div>

              <GiveBackTicket key={ticket.id} ticket={ticket} onChange={setTicket} />
            </>
          ) : null}
        </div>
      </section>
    </main>
  );
}
