// @vitest-environment jsdom
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { PublicDiscoveryOccurrenceDTO, PublicEventSummaryDTO } from '../domain';
import { fakeApi, heldReply, pageText, refuse, renderAt } from '../test/dom';
import { DiscoverView, DiscoveryOccurrencesSection } from './DiscoverView';

const market: PublicEventSummaryDTO = {
  id: 'event-1', title: 'Night Market', startsAt: '2026-06-14T23:00:00Z', timeZone: 'Pacific/Auckland', publicDescription: 'Late set with food and music.', locationDisplay: 'The Hall',
  workspaceName: 'Signal Collective', pricingMode: 'fixed', ticketPriceCents: 1800, ticketCurrency: 'usd', remainingTickets: 12, isFull: false,
  applicationsOpen: true, status: 'published', publicSlug: 'night-market', publicUrl: '/e/night-market',
};
const jam: PublicEventSummaryDTO = {
  ...market, id: 'event-2', title: 'Community Jam', pricingMode: 'free', ticketPriceCents: 0, remainingTickets: 0, isFull: true, applicationsOpen: false, publicSlug: 'community-jam', publicUrl: '/e/community-jam',
};

function occurrence(overrides: Partial<PublicDiscoveryOccurrenceDTO> = {}): PublicDiscoveryOccurrenceDTO {
  return {
    uri: 'uri-a', source: { did: 'did:plc:abc', uri: 'at://did:plc:abc/tv.subcult.event.occurrence/1' }, name: 'Alpha Night',
    startsAt: '2026-10-01T20:00:00Z', status: 'scheduled', projectionStatus: 'active', handoff: { kind: 'none', reason: 'no_mapping' }, ...overrides,
  };
}

describe('published events', () => {
  function open(replies: Record<string, unknown>, url = '/discover') {
    const server = fakeApi({ 'GET /api/public/discovery/occurrences': [], ...replies });
    renderAt(url, <DiscoverView />);
    return server;
  }

  it('lists each event with its price and what is left', async () => {
    open({ 'GET /api/public/events': [market, jam] });
    expect(pageText()).toContain('Loading published events…');
    await screen.findByRole('heading', { name: 'Night Market' });
    for (const shown of ['Hosted by', 'Signal Collective', '$18.00', '12 tickets left', 'Applications open', 'Community Jam', 'Free', 'Sold out', 'The Hall', 'Jun 15, 2026, 11:00 AM GMT+12']) expect(pageText()).toContain(shown);
    expect(screen.getAllByRole('link', { name: 'View event' }).map((link) => link.getAttribute('href'))).toEqual(['/e/night-market', '/e/community-jam']);
  });

  it('links to sign in', async () => {
    open({ 'GET /api/public/events': [] });
    expect(screen.getByRole('link', { name: 'Sign in' }).getAttribute('href')).toBe('/login');
    await waitFor(() => expect(pageText()).toContain('Nothing on the board.'));
  });

  it('links to the workspace instead when signed in', async () => {
    open({ 'GET /api/public/events': [], 'GET /api/me': { id: 'person-1', workspaces: [] } });
    expect((await screen.findByRole('link', { name: 'Workspace' })).getAttribute('href')).toBe('/workspace');
    expect(screen.queryByRole('link', { name: 'Sign in' })).toBeNull();
  });

  it('says when nothing is published', async () => {
    open({ 'GET /api/public/events': [] });
    await waitFor(() => expect(pageText()).toContain('Nothing on the board. Events run on Subcult OS are listed here.'));
  });

  it('searches from the address and resets', async () => {
    open({ 'GET /api/public/events?q=market': [], 'GET /api/public/events': [market] }, '/discover?q=market');
    expect(screen.getByLabelText('Search published events')).toHaveProperty('value', 'market');
    await waitFor(() => expect(pageText()).toContain('No published events matched “market”. Try another search.'));
    await userEvent.click(screen.getByRole('button', { name: 'Reset' }));
    expect(await screen.findByRole('heading', { name: 'Night Market' })).toBeTruthy();
    expect(window.location.search).toBe('');
  });

  it('shows why events could not be loaded', async () => {
    open({ 'GET /api/public/events': refuse(500, 'Network down') });
    await waitFor(() => expect(pageText()).toContain('Could not load published events: Network down'));
  });
});

// jsdom has no modal dialogs, so focus containment and Escape need a real browser.
describe('shared cultural events', () => {
  beforeEach(() => {
    HTMLDialogElement.prototype.showModal = vi.fn(function (this: HTMLDialogElement) { this.open = true; });
    HTMLDialogElement.prototype.close = vi.fn(function (this: HTMLDialogElement) { this.open = false; });
  });

  async function open(...list: PublicDiscoveryOccurrenceDTO[]) {
    fakeApi({ 'GET /api/public/discovery/occurrences': list });
    renderAt('/discover', <DiscoveryOccurrencesSection />);
    await waitFor(() => expect(screen.getByRole('status').textContent).toContain('found.'));
  }

  it('keeps the date, state and place of a show outside the name of its button', async () => {
    await open(occurrence({ status: 'cancelled', location: { name: 'Alpha venue' } }));
    const item = within(screen.getByRole('listitem'));
    expect(item.getByRole('heading', { name: 'Alpha Night' })).toBeTruthy();
    // A screen reader reads nothing inside a button but its name.
    for (const shown of [/Oct 1, 2026/, /cancelled/i, /Alpha venue/]) expect(item.getByText(shown).closest('button, [role="button"]')).toBeNull();
  });

  const card = (name = 'Alpha Night') => screen.getByRole('button', { name });

  it('announces loading, then how many were found', async () => {
    const held = heldReply<PublicDiscoveryOccurrenceDTO[]>();
    fakeApi({ 'GET /api/public/discovery/occurrences': held.reply });
    renderAt('/discover', <DiscoveryOccurrencesSection />);
    const status = screen.getByRole('status');
    expect(status.getAttribute('aria-atomic')).toBe('true');
    expect(status.textContent).toContain('Loading discovery occurrences');
    held.send([occurrence()]);
    await waitFor(() => expect(status.textContent).toBe('1 cultural occurrence found.'));
  });

  it('says when none are shared', async () => {
    await open();
    expect(screen.getByRole('status').textContent).toBe('0 cultural occurrences found.');
    expect(pageText()).toContain('No cultural events shared yet');
  });

  it('announces a failed load', async () => {
    fakeApi({ 'GET /api/public/discovery/occurrences': refuse(500, 'Network down') });
    renderAt('/discover', <DiscoveryOccurrencesSection />);
    await waitFor(() => expect(screen.getByRole('status').textContent).toBe('Could not load discovery occurrences: Network down'));
  });

  it('lays cards out in one column on a narrow screen', async () => {
    await open(occurrence(), occurrence({ uri: 'uri-b', name: 'Beta Night' }));
    const list = screen.getByRole('list');
    expect(within(list).getAllByRole('button')).toHaveLength(2);
    expect(list.className).toContain('grid-cols-1');
    expect(list.className).toContain('sm:grid-cols-2');
  });

  it.each(['{Enter}', ' '])('opens details with the keyboard (%j) and returns focus on close', async (key) => {
    await open(occurrence());
    card().focus();
    await userEvent.keyboard('x');
    expect(document.querySelector('dialog')).toBeNull();
    await userEvent.keyboard(key);
    const dialog = screen.getByRole('dialog', { name: 'Alpha Night' });
    await userEvent.click(within(dialog).getByRole('button', { name: 'Close' }));
    expect(document.querySelector('dialog')).toBeNull();
    expect(document.activeElement).toBe(card());
  });

  it('closes details when the browser cancels the dialog', async () => {
    await open(occurrence());
    await userEvent.click(card());
    const cancel = new Event('cancel', { cancelable: true });
    screen.getByRole('dialog').dispatchEvent(cancel);
    expect(cancel.defaultPrevented).toBe(true);
    await waitFor(() => expect(document.querySelector('dialog')).toBeNull());
  });

  it('links a bookable event to its reservation page', async () => {
    await open(occurrence({ handoff: { kind: 'local', eventSlug: 'alpha-night' } }));
    await userEvent.click(card());
    expect(within(screen.getByRole('dialog')).getByRole('link', { name: /Reserve/ }).getAttribute('href')).toBe('/e/alpha-night');
  });

  it.each([
    ['no page is linked', occurrence(), 'No reservation destination has been linked for this occurrence yet.'],
    ['the source removed it', occurrence({ projectionStatus: 'deleted', handoff: { kind: 'local', eventSlug: 'alpha-night' } }), 'This occurrence is no longer available from its source.'],
  ])('offers no reservation when %s', async (_reason, shown, copy) => {
    await open(shown);
    await userEvent.click(card());
    expect(screen.getByRole('dialog').textContent).toContain(copy);
    expect(screen.queryByRole('link')).toBeNull();
  });

  it('plots only events with public coordinates, each as a named control', async () => {
    await open(
      occurrence({ timezone: 'America/Chicago', location: { name: 'Alpha venue', latitude: '41', longitude: '-87' } }),
      occurrence({ uri: 'uri-b', name: 'Beta Night', timezone: 'Asia/Tokyo', location: { name: 'Beta venue', latitude: '35', longitude: '139' } }),
      occurrence({ uri: 'uri-c', name: 'Gamma Night' }),
    );
    const points = within(screen.getByRole('group', { name: /Coordinate plot/ })).getAllByRole('button').map((point) => point.getAttribute('aria-label') ?? '');
    expect(points).toHaveLength(2);
    expect(points[0]).toContain('View Alpha Night:');
    expect(points[0]).toContain('America/Chicago');
    expect(points[1]).toContain('View Beta Night:');
    expect(points[1]).toContain('Asia/Tokyo');
  });
});
