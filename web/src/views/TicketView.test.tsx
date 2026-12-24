// @vitest-environment jsdom
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import QRCode from 'qrcode';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { TicketDTO } from '../domain';
import { fakeApi, heldReply, pageText, refuse, renderAt } from '../test/dom';
import { TicketView } from './TicketView';

const ticket: TicketDTO = {
  id: 'ticket-1', eventId: 'event-1', email: 'guest@example.test', displayName: 'Guest', code: 'ABCD1234', ticketUrl: '/tickets/ABCD1234',
  status: 'reserved', paymentStatus: 'free', amountCents: 0, currency: 'usd', checkedInAt: null, eventCancelled: false, eventPostponed: false, refundFailed: false, paidBackOutside: false, refundPolicy: '',
  show: { title: 'Night Market', startsAt: '2026-06-13T23:00:00Z', timeZone: 'Pacific/Auckland', movedFrom: null, locationDisplay: 'Echo Hall', publicUrl: 'https://os.example.test/e/night-market' },
};

// The real one draws on a canvas, which jsdom does not have.
beforeEach(() => { vi.spyOn(QRCode, 'toDataURL').mockImplementation((async (code: string) => `data:image/png,${code}`) as never); });

async function open(replies: Record<string, unknown> = {}) {
  const server = fakeApi({ 'GET /api/tickets/ABCD1234': ticket, ...replies });
  const view = renderAt('/tickets/ABCD1234', <TicketView code="ABCD1234" />);
  await screen.findByRole('heading', { name: 'Night Market' });
  return { server, view };
}

describe('ticket', () => {
  it('says which show it is for, when and where', async () => {
    await open();
    for (const said of ['Sunday, June 14, 2026 at 11:00 AM GMT+12', 'Echo Hall']) expect(pageText()).toContain(said);
  });

  it.each<[TicketDTO['paymentStatus'], number, string, string]>([
    ['free', 0, 'Free ticket', 'No payment needed'],
    ['paid', 1800, 'Paid ticket', '$18.00'],
    ['pending', 1800, 'Payment pending', 'Checkout may still be processing'],
    ['cancelled', 1800, 'Payment cancelled', 'Payment was cancelled. It is not valid for entry.'],
    ['cancelled', 0, 'Ticket cancelled', 'This ticket was cancelled. It is not valid for entry.'],
    ['refunded', 1800, 'Payment refunded', 'This ticket is no longer valid for entry'],
  ])('explains a %s ticket', async (paymentStatus, amountCents, banner, summary) => {
    await open({ 'GET /api/tickets/ABCD1234': { ...ticket, paymentStatus, amountCents } });
    expect(pageText()).toContain(banner);
    expect(pageText()).toContain(summary);
    expect(await screen.findByAltText('QR code for ticket ABCD1234')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'About the show' }).getAttribute('href')).toBe('https://os.example.test/e/night-market');
    expect(screen.queryByRole('link', { name: 'Add to calendar' }) !== null).toBe(paymentStatus === 'free' || paymentStatus === 'paid');
    if (paymentStatus === 'free' || paymentStatus === 'paid') {
      expect(pageText()).toContain('Bring to door');
      return;
    }
    if (paymentStatus === 'pending') {
      expect(pageText()).toContain('Not ready for entry');
    } else {
      for (const said of ['No longer valid', 'Not valid for entry', 'This ticket no longer gets you in. Contact the organizer']) expect(pageText()).toContain(said);
      for (const claim of ['Reserved', 'Payment is not confirmed', 'Not ready for entry']) expect(pageText()).not.toContain(claim);
    }
    for (const claim of ['Reserved and ready', 'Bring to door', 'Access granted', 'Show this QR code or ticket code at the door.']) expect(pageText()).not.toContain(claim);
  });

  it('offers the calendar only for a show with a date and a page', async () => {
    const { server } = await open();
    const calendar = () => screen.queryByRole('link', { name: 'Add to calendar' })?.getAttribute('href');
    expect(calendar()).toBe('/api/public/events/event-1/calendar.ics');
    for (const link of ['Door', 'Workspace']) expect(screen.queryByRole('link', { name: link })).toBeNull();
    for (const off of [{ eventPostponed: true }, { eventCancelled: true }, { show: { ...ticket.show!, publicUrl: null } }] as Partial<TicketDTO>[]) {
      server.routes['GET /api/tickets/ABCD1234'] = ticket;
      await userEvent.click(screen.getByRole('button', { name: 'Refresh ticket status' }));
      await waitFor(() => expect(calendar()).toBeTruthy());
      server.routes['GET /api/tickets/ABCD1234'] = { ...ticket, ...off };
      await userEvent.click(screen.getByRole('button', { name: 'Refresh ticket status' }));
      await waitFor(() => expect(calendar()).toBeUndefined());
    }
    expect(screen.queryByRole('link', { name: 'About the show' })).toBeNull();
  });

  it('tells a guest with a valid ticket that the date changed', async () => {
    const moved: TicketDTO = { ...ticket, show: { ...ticket.show!, movedFrom: '2026-05-30T23:00:00Z' } };
    const { server } = await open({ 'GET /api/tickets/ABCD1234': moved });
    expect(pageText()).toContain('This show was planned for Sunday, May 31, 2026 at 11:00 AM GMT+12. It is now on Sunday, June 14, 2026 at 11:00 AM GMT+12, and your ticket is still valid.');
    expect(pageText()).not.toContain('refund');

    const reload = async (loaded: TicketDTO) => {
      server.routes['GET /api/tickets/ABCD1234'] = loaded;
      await userEvent.click(screen.getByRole('button', { name: 'Refresh ticket status' }));
    };
    await reload({ ...moved, paymentStatus: 'paid', amountCents: 1800 });
    await waitFor(() => expect(pageText()).toContain('ask the organizer for a full refund before the show starts'));
    for (const over of [{ paymentStatus: 'refunded' }, { eventCancelled: true }] as Partial<TicketDTO>[]) {
      await reload({ ...moved, ...over });
      await waitFor(() => expect(pageText()).not.toContain('The date changed.'));
    }
  });

  it.each<[TicketDTO['paymentStatus'], boolean, boolean]>([
    ['free', true, false],
    ['paid', true, true],
    ['refunded', false, false],
  ])('tells a guest with a %s ticket that the show is postponed', async (paymentStatus, valid, refund) => {
    await open({ 'GET /api/tickets/ABCD1234': { ...ticket, paymentStatus, amountCents: paymentStatus === 'free' ? 0 : 1800, eventPostponed: true, show: { ...ticket.show!, movedFrom: '2026-05-30T23:00:00Z' } } });
    expect(pageText()).toContain('Postponed. It was planned for Sunday, June 14, 2026 at 11:00 AM GMT+12');
    for (const said of ['Your ticket stays valid', 'Show postponed', 'it gets you in on the new date']) expect(pageText().includes(said)).toBe(valid);
    expect(pageText().includes('If you do not want to wait, ask the organizer for a full refund.')).toBe(refund);
    for (const claim of ['Bring to door', 'The date changed.', 'Show this QR code or ticket code at the door.']) expect(pageText()).not.toContain(claim);
  });

  it.each<[TicketDTO['paymentStatus'], string]>([
    ['free', 'This show is cancelled.'],
    ['paid', 'This show is cancelled. Your payment has not been refunded yet.'],
    ['refunded', 'This show is cancelled. Your payment has been refunded.'],
  ])('tells a guest with a %s ticket that the show is cancelled', async (paymentStatus, alert) => {
    await open({ 'GET /api/tickets/ABCD1234': { ...ticket, paymentStatus, amountCents: paymentStatus === 'free' ? 0 : 1800, eventCancelled: true } });
    expect(screen.getByRole('alert').textContent?.trim()).toBe(alert);
    expect(pageText()).toContain('This ticket no longer gets you in.');
    for (const claim of ['Reserved and ready', 'Bring to door', 'Access granted', 'Show this QR code or ticket code at the door.']) expect(pageText()).not.toContain(claim);
  });

  it('tells a guest whose card did not take the refund to ask for the money', async () => {
    await open({ 'GET /api/tickets/ABCD1234': { ...ticket, paymentStatus: 'refunded', amountCents: 1800, eventCancelled: true, refundFailed: true } });
    expect(screen.getByRole('alert').textContent).toBe('This show is cancelled. The refund did not reach your card. Ask the organizer to pay you back another way.');
    for (const said of ['Refund failed', 'Payment: refund failed']) expect(pageText()).toContain(said);
    for (const claim of ['has been refunded', 'was refunded', 'Payment refunded']) expect(pageText()).not.toContain(claim);
  });

  it('says that the organizer, not Stripe, paid a guest back', async () => {
    const paidBack = { ...ticket, paymentStatus: 'refunded', amountCents: 1800, paidBackOutside: true };
    const server = (await open({ 'GET /api/tickets/ABCD1234': paidBack })).server;
    for (const said of ['Paid back by the organizer', 'but not to your card. If you do not have the money, contact them. This ticket is not valid for entry.', 'Payment: paid back by the organizer']) expect(pageText()).toContain(said);
    for (const claim of ['has been refunded', 'was refunded', 'Payment refunded']) expect(pageText()).not.toContain(claim);

    server.routes['GET /api/tickets/ABCD1234'] = { ...paidBack, eventCancelled: true };
    await userEvent.click(screen.getByRole('button', { name: 'Refresh ticket status' }));
    expect((await screen.findByRole('alert')).textContent).toBe('This show is cancelled. The organizer says they paid you back, but not to your card. If you do not have the money, contact them.');
  });

  it('keeps the refund policy the ticket was sold under', async () => {
    await open({ 'GET /api/tickets/ABCD1234': { ...ticket, paymentStatus: 'paid', amountCents: 1800, refundPolicy: 'The refund rules.' } });
    expect(screen.getByText('Refunds').parentElement?.textContent).toBe('RefundsThe refund rules.');
  });

  it('falls back to the code when the QR image cannot be made', async () => {
    vi.mocked(QRCode.toDataURL).mockImplementation((async () => { throw new Error('no canvas'); }) as never);
    await open();
    expect(await screen.findByText('QR unavailable. Show the ticket code below for manual entry.')).toBeTruthy();
    expect(pageText()).not.toContain('Preparing QR');
  });

  it('does not show the last ticket or its QR image under another code', async () => {
    const held = heldReply<TicketDTO>();
    const { view } = await open({ 'GET /api/tickets/WXYZ5678': held.reply });
    await screen.findByAltText('QR code for ticket ABCD1234');
    vi.mocked(QRCode.toDataURL).mockImplementation((() => new Promise(() => undefined)) as never);
    view.rerender(<TicketView code="WXYZ5678" />);
    await waitFor(() => expect(pageText()).not.toContain('ABCD1234'));
    held.send({ ...ticket, code: 'WXYZ5678' });
    await screen.findByRole('heading', { name: 'Night Market' });
    expect(pageText()).toContain('Preparing QR');
    expect(document.querySelector('img[alt^="QR code"]')).toBeNull();
  });

  it('offers a retry when the first load fails', async () => {
    const server = fakeApi({ 'GET /api/tickets/ABCD1234': refuse(503, 'Synthetic outage') });
    renderAt('/tickets/ABCD1234', <TicketView code="ABCD1234" />);
    expect((await screen.findByRole('alert')).textContent).toBe('Synthetic outage');
    server.routes['GET /api/tickets/ABCD1234'] = ticket;
    await userEvent.click(screen.getByRole('button', { name: 'Retry ticket' }));
    expect(await screen.findByRole('heading', { name: 'Night Market' })).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('labels the loaded ticket as old when a refresh fails', async () => {
    const { server } = await open();
    server.routes['GET /api/tickets/ABCD1234'] = refuse(503, 'Synthetic outage');
    await userEvent.click(screen.getByRole('button', { name: 'Refresh ticket status' }));
    expect((await screen.findByRole('alert')).textContent).toContain('Showing the last loaded ticket');
    expect(screen.getByRole('heading', { name: 'Night Market' })).toBeTruthy();
  });

  describe('giving a free ticket back', () => {
    const route = 'POST /api/tickets/ABCD1234/give-back';
    const coming: TicketDTO = { ...ticket, show: { ...ticket.show!, startsAt: '2099-06-13T23:00:00Z' } };
    const offer = () => screen.queryByRole('button', { name: 'Give my ticket back…' });

    it('asks first, and says so when it did not work', async () => {
      const { server } = await open({ 'GET /api/tickets/ABCD1234': coming, [route]: refuse(409, 'This show is over.') });
      await userEvent.click(offer()!);
      expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Keep my ticket' }));
      await userEvent.click(screen.getByRole('button', { name: 'Keep my ticket' }));
      expect(server.sent(route)).toHaveLength(0);

      await userEvent.click(offer()!);
      await userEvent.click(screen.getByRole('button', { name: 'Give it back' }));
      expect((await screen.findByRole('alert')).textContent).toBe('This show is over.');
      expect(pageText()).toContain('Bring to door');

      server.routes[route] = { ...coming, paymentStatus: 'cancelled' };
      await userEvent.click(screen.getByRole('button', { name: 'Give it back' }));
      const done = await screen.findByText(/You gave your ticket back/);
      await waitFor(() => expect(document.activeElement).toBe(done));
      expect(pageText()).toContain('This ticket was cancelled. It is not valid for entry.');
      for (const gone of ['Bring to door', 'Add to calendar', 'Can’t come?']) expect(pageText()).not.toContain(gone);
    });

    it.each<[string, Partial<TicketDTO>, boolean]>([
      ['a free ticket', {}, true],
      ['a postponed show, whatever its old date', { eventPostponed: true, show: ticket.show }, true],
      ['a show that has started', { show: ticket.show }, false],
      ['a paid ticket', { paymentStatus: 'paid', amountCents: 1800 }, false],
      ['a ticket used at the door', { status: 'checked_in' }, false],
      ['a cancelled show', { eventCancelled: true }, false],
    ])('for %s', async (_, changed, offered) => {
      await open({ 'GET /api/tickets/ABCD1234': { ...coming, ...changed } });
      expect(offer() !== null).toBe(offered);
    });
  });
});
