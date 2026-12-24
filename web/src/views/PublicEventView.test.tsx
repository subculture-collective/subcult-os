// @vitest-environment jsdom
import { cleanup, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import type { PublicClosedShowDTO, PublicEventDTO } from '../domain';
import { fakeApi, pageText, refuse, renderAt } from '../test/dom';
import { role } from '../test/eventEditorApi';
import { PublicEventView } from './PublicEventView';

const paid: PublicEventDTO = {
  id: 'event-1', title: 'Night Market', startsAt: '2026-06-13T23:00:00Z', timeZone: 'Pacific/Auckland', movedFrom: null, endsAt: null, publicDescription: 'A late set.', locationDisplay: 'The Hall',
  imageUrl: null, pricingMode: 'fixed', ticketPriceCents: 1800, ticketCurrency: 'usd', refundPolicy: 'The refund rules.', status: 'published', publicSlug: 'night-market',
  publicUrl: '/e/night-market', remainingTickets: 88, isFull: false, reportEmail: null,
};
const closedShow: PublicClosedShowDTO = {
  title: 'Night Market', startsAt: paid.startsAt, timeZone: paid.timeZone, publicSlug: 'night-market',
  moneySummary: {
    currencies: [{
      currency: 'usd', in: [{ category: 'tickets', amountCents: 64000 }],
      out: [{ category: 'performers', amountCents: 48000 }, { category: 'venue', amountCents: 12000 }],
      inCents: 64000, outCents: 60000, remainderCents: 4000,
    }],
    remainder: 'next_show', publishedAt: '2026-06-15T18:00:00Z', outOfDate: true,
  },
};
const free: PublicEventDTO = { ...paid, pricingMode: 'free', ticketPriceCents: 0, refundPolicy: '' };

async function open(event: PublicEventDTO, replies: Record<string, unknown> = {}) {
  const server = fakeApi({ 'GET /api/public/events/night-market': event, 'GET /api/public/events/night-market/roles': [], ...replies });
  renderAt('/e/night-market', <PublicEventView slug="night-market" />);
  await screen.findByRole('heading', { level: 1, name: event.title });
  return server;
}

describe('public event', () => {
  it('sells a paid ticket without naming the provider', async () => {
    await open(paid);
    expect(screen.getByRole('button', { name: 'Buy ticket' })).toBeTruthy();
    for (const shown of ['$18.00', 'No account needed', 'Secure checkout']) expect(pageText()).toContain(shown);
    expect(pageText()).not.toContain('Stripe Checkout');
  });

  it('shows the refund policy right above the button that starts the payment', async () => {
    await open(paid);
    const policy = screen.getByRole('button', { name: 'Buy ticket' }).previousElementSibling;
    expect(policy?.textContent).toBe('RefundsThe refund rules.');
  });

  it('promises nothing about refunds on a free event', async () => {
    await open(free);
    expect(screen.queryByText('Refunds')).toBeNull();
  });

  it('says where to report the page when the site has an address for that', async () => {
    await open(paid);
    expect(screen.queryByRole('link', { name: /Report it/ })).toBeNull();
    cleanup();
    await open({ ...paid, reportEmail: 'report@example.test', publicUrl: 'https://public.test/e/night-market' });
    expect(screen.getByRole('link', { name: 'Report it to report@example.test' }).getAttribute('href'))
      .toBe('mailto:report@example.test?subject=Report%3A%20https%3A%2F%2Fpublic.test%2Fe%2Fnight-market');
  });

  it('says that the date is new, what it was and when the show ends', async () => {
    await open({ ...paid, movedFrom: '2026-05-30T23:00:00Z', endsAt: '2026-06-14T03:30:00Z' });
    for (const said of ['Jun 14, 2026, 11:00 AM GMT+12', 'Ends 3:30 PM GMT+12', 'New date. It was planned for May 31, 2026, 11:00 AM GMT+12.']) expect(pageText()).toContain(said);
    expect(screen.getByRole('link', { name: 'Add to calendar' }).getAttribute('href')).toBe('/api/public/events/event-1/calendar.ics');
  });

  it('names the zone of the viewer for a show without one', async () => {
    await open({ ...paid, timeZone: null });
    const zone = new Intl.DateTimeFormat([], { timeZoneName: 'short' }).formatToParts(new Date(paid.startsAt)).find(({ type }) => type === 'timeZoneName')!.value;
    expect(screen.getByText('Date & time').nextElementSibling?.textContent).toMatch(new RegExp(`^Jun 1[34], 2026, .+ ${zone.replace('+', '\\+')}$`));
  });

  it('says that a show is cancelled and offers nothing', async () => {
    const server = await open({ ...paid, status: 'cancelled', remainingTickets: 0, isFull: true });
    expect(screen.getByRole('heading', { name: 'This show is cancelled' })).toBeTruthy();
    expect(pageText()).toContain('the organizer handles your refund');
    for (const shown of ['Buy ticket', 'Sold out', 'Secure checkout', 'Apply to participate', 'Add to calendar']) expect(pageText()).not.toContain(shown);
    expect(screen.queryByLabelText(/^Display name/)).toBeNull();
    expect(screen.getByText('Lost your ticket?')).toBeTruthy();
    expect(server.sent('GET /api/public/events/night-market/roles')).toHaveLength(0);
    expect(document.title).toBe('Cancelled: Night Market | Subcult OS');
  });

  it('says that a show is postponed and sells nothing until it has a date', async () => {
    const server = await open({ ...paid, status: 'postponed', movedFrom: '2026-05-30T23:00:00Z', endsAt: '2026-06-14T03:30:00Z', remainingTickets: 0, isFull: true });
    expect(screen.getByRole('heading', { name: 'This show is postponed' })).toBeTruthy();
    for (const shown of ['No new date yet', 'It was planned for Jun 14, 2026, 11:00 AM GMT+12.', 'Tickets stay valid for the new date.', 'ask the organizer for a full refund', 'Not on sale']) expect(pageText()).toContain(shown);
    for (const shown of ['Buy ticket', 'Sold out', 'Secure checkout', 'Apply to participate', 'Add to calendar', 'New date.', 'cancelled', 'Ends ']) expect(pageText()).not.toContain(shown);
    expect(screen.getByText('Lost your ticket?')).toBeTruthy();
    expect(server.sent('GET /api/public/events/night-market/roles')).toHaveLength(0);
    expect(document.title).toBe('Postponed: Night Market | Subcult OS');
  });

  it('says that a show is over and sells nothing', async () => {
    const server = await open({ ...paid, status: 'over', movedFrom: '2026-05-30T23:00:00Z', endsAt: '2026-06-14T03:30:00Z', remainingTickets: 0, isFull: true });
    expect(screen.getByRole('heading', { name: 'This show is over' })).toBeTruthy();
    for (const shown of ['Past show', 'Jun 14, 2026, 11:00 AM GMT+12', 'Tickets are no longer on sale.', 'Not on sale']) expect(pageText()).toContain(shown);
    for (const shown of ['Buy ticket', 'Sold out', 'Secure checkout', 'Apply to participate', 'Add to calendar', 'New date.', 'Ends ']) expect(pageText()).not.toContain(shown);
    expect(screen.getByText('Lost your ticket?')).toBeTruthy();
    expect(server.sent('GET /api/public/events/night-market/roles')).toHaveLength(0);
    expect(document.title).toBe('Past show: Night Market | Subcult OS');
  });

  it('emails a lost ticket again and does not say whether there is one', async () => {
    const route = 'POST /api/public/events/night-market/ticket-emails';
    const server = await open({ ...paid, remainingTickets: 0, isFull: true }, { [route]: refuse(500, 'could not send tickets') });
    await userEvent.click(screen.getByText('Lost your ticket?'));
    await userEvent.type(screen.getByLabelText('The email address you used'), 'guest@example.test');
    const send = screen.getByRole('button', { name: 'Email my ticket again' });
    await userEvent.click(send);
    expect((await screen.findByRole('alert')).textContent).toBe('could not send tickets');
    server.routes[route] = { ok: true };
    await userEvent.click(send);
    expect((await screen.findByRole('status')).textContent).toContain('If guest@example.test has a ticket for this show, it is on its way.');
    expect(screen.queryByRole('alert')).toBeNull();
    expect(server.sent(route)).toEqual([{ email: 'guest@example.test' }, { email: 'guest@example.test' }]);
  });

  it('opens an event by its ID and gives its readable address as the canonical one', async () => {
    fakeApi({ 'GET /api/public/events/event-1': { ...paid, id: 'event-1' }, 'GET /api/public/events/event-1/roles': [] });
    renderAt('/e/event-1', <PublicEventView slug="event-1" />);
    expect(await screen.findByRole('button', { name: 'Buy ticket' })).toBeTruthy();
    expect(document.querySelector('link[rel="canonical"]')?.getAttribute('href')).toBe('https://os.subcult.tv/e/night-market');
  });

  it('shows no form or availability for an event under another address', async () => {
    fakeApi({ 'GET /api/public/events/night-market': { ...paid, title: 'Previous event details', publicSlug: 'previous-event' } });
    renderAt('/e/night-market', <PublicEventView slug="night-market" />);
    await screen.findByRole('heading', { name: 'Event unavailable' });
    expect(pageText()).not.toContain('Previous event details');
    expect(document.querySelector('form')).toBeNull();
    expect(pageText()).toContain('Pricing unavailable');
    expect(pageText()).toContain('Availability unavailable');
  });

  it('shows a closed show only through its published money summary', async () => {
    fakeApi({ 'GET /api/public/events/night-market/money-summary': closedShow });
    renderAt('/e/night-market', <PublicEventView slug="night-market" />);
    expect(await screen.findByRole('heading', { level: 1, name: 'Night Market' })).toBeTruthy();
    for (const shown of ['This show is over', 'Money in$640.00 USD', 'Performers$480.00 USD', 'Kept for the next show$40.00 USD', 'totals may be out of date']) expect(pageText()).toContain(shown);
    expect(document.querySelector('form')).toBeNull();
    expect(document.title).toBe('Night Market | Subcult OS');
    expect(document.querySelector('meta[name="robots"]')?.getAttribute('content')).toContain('noindex');
  });

  it('says an event is unavailable when it has neither', async () => {
    fakeApi({});
    renderAt('/e/night-market', <PublicEventView slug="night-market" />);
    expect(await screen.findByRole('heading', { name: 'Event unavailable' })).toBeTruthy();
  });

  it('drops the last event, its guest and its ticket when the address changes', async () => {
    const server = fakeApi({
      'GET /api/public/events/first': { ...free, title: 'First event', publicSlug: 'first' },
      'GET /api/public/events/first/roles': [],
      'POST /api/public/events/first/reservations': { id: 'ticket-1', eventId: 'event-1', email: 'guest@example.test', displayName: null, code: 'OLDCODE1', ticketUrl: '/tickets/OLDCODE1', status: 'reserved', paymentStatus: 'free', amountCents: 0, currency: 'usd', checkedInAt: null },
      'GET /api/public/events/second': refuse(500, 'Current event unavailable'),
    });
    const view = renderAt('/e/first', <PublicEventView slug="first" />);
    await userEvent.type(await screen.findByLabelText(/^Email/), 'guest@example.test');
    await userEvent.click(screen.getByRole('button', { name: /Reserve/ }));
    await screen.findByText('Your ticket is ready');
    expect(server.sent('POST /api/public/events/first/reservations')).toEqual([{ email: 'guest@example.test' }]);
    view.rerender(<PublicEventView slug="second" />);
    await screen.findByText('Current event unavailable');
    for (const old of ['First event', 'guest@example.test', 'OLDC']) expect(pageText()).not.toContain(old);
    expect(document.querySelector('form')).toBeNull();
  });

  it('stops a second purchase while a checkout needs checking, and keeps its ticket link', async () => {
    const server = await open(paid, {
      'POST /api/public/events/night-market/paid-reservations': refuse(409, 'checkout needs reconciliation', { checkoutStatus: 'reconciliation_required', ticketUrl: '/tickets/pending' }),
    });
    await userEvent.type(screen.getByLabelText(/^Email/), 'guest@example.test');
    await userEvent.click(screen.getByRole('button', { name: 'Buy ticket' }));
    expect((await screen.findByRole('link', { name: 'Open ticket status' })).getAttribute('href')).toBe('/tickets/pending');
    expect(pageText()).toContain('This checkout needs reconciliation.');
    for (const control of [screen.getByLabelText(/^Email/), screen.getByLabelText(/^Display name/), screen.getByRole('button', { name: 'Buy ticket' })]) {
      expect(control).toHaveProperty('disabled', true);
    }
    expect(server.sent('POST /api/public/events/night-market/paid-reservations')).toHaveLength(1);
  });

  it('closes the form when sold out', async () => {
    await open({ ...free, remainingTickets: 0, isFull: true });
    expect(screen.getByRole('button', { name: 'Sold out' })).toHaveProperty('disabled', true);
    expect(pageText()).toContain('Sold out. Ask the host about returns or future dates.');
  });

  it('takes a role application beside the ticket form', async () => {
    const server = await open(paid, {
      'GET /api/public/events/night-market/roles': [role],
      'POST /api/public/events/night-market/role-applications': (body: object) => ({ id: 'application-1', eventId: 'event-1', status: 'submitted', ...body }),
    });
    await userEvent.type(await screen.findByLabelText(/^Applicant name/), 'Alex');
    await userEvent.type(screen.getByLabelText(/^Applicant email/), 'alex@example.com');
    expect(pageText()).toContain('Applying for a role does not affect your ticket.');
    expect(screen.getByRole('button', { name: 'Buy ticket' })).toBeTruthy();
    await userEvent.click(screen.getByRole('button', { name: 'Submit application' }));
    expect(await screen.findByText(/Application submitted for Performer/)).toBeTruthy();
    expect(server.sent('POST /api/public/events/night-market/role-applications')).toEqual([{ roleId: 'role-1', applicantName: 'Alex', applicantEmail: 'alex@example.com', message: '' }]);
  });
});
