// @vitest-environment jsdom
import { screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import App from './App';
import { fakeApi, heldReply, pageText, renderAt } from './test/dom';

// Each view has its own tests. These check which address opens which view, as it
// looks before the server has answered.
function open(url: string) {
  const pending = heldReply().reply;
  fakeApi(new Proxy({}, { has: () => true, get: () => pending }));
  renderAt(url, <App />);
}

describe('App routes', () => {
  it.each([
    ['/', ['Operator home', 'What is on, who is working it', 'Public discovery']],
    ['/workspace?workspaceId=workspace-1', ['Workspace access', 'You can work in more than one workspace. Switch here.']],
    ['/workspace/workspace-1/lifecycle-intents', ['Lifecycle intents']],
    ['/login', ['Operator access', 'Sign in', 'Back on shift.', '8+ characters']],
    ['/signup', ['New account', 'Create account']],
    ['/discover', ['What’s on', 'Search published events', 'Loading published events…']],
    ['/participant', ['Your event work']],
    ['/invite/test-token', ['Accept your invite', 'Checking invitation…', 'test…oken', 'Next steps', 'Sign in', 'Create account']],
    ['/door/event-1', ['Guest List', 'Door Mode', 'A full ticket code returns one guest']],
    ['/door', ['Guest List', 'Event ID: Missing']],
    ['/tickets/ticket-123', ['Your ticket', 'Your reservation is on this page']],
  ])('opens %s', (url, copy) => {
    open(url);
    for (const shown of copy) expect(pageText()).toContain(shown);
  });

  it.each(['/e/night-market', '/public/events/night-market'])('opens the public event at %s without a form or a price', (url) => {
    open(url);
    for (const shown of ['Pricing unavailable', 'Loading event…', 'No account needed', 'Discover more events']) expect(pageText()).toContain(shown);
    expect(pageText()).not.toContain('free ticket');
    expect(document.querySelector('form')).toBeNull();
  });

  it('opens the archive approvals without a form or a ledger until access is known', () => {
    open('/events/event-1/public-archive');
    for (const shown of ['Approved for a future public archive', 'private owner ledger', 'Loading approvals', 'Back to event archive and editor']) expect(pageText()).toContain(shown);
    expect(document.querySelector('form')).toBeNull();
    expect(pageText()).not.toContain('Approval ledger');
  });

  it.each([['/login', '/login', '/signup'], ['/signup', '/signup', '/login']])('marks the current account page at %s', (url, current, other) => {
    open(url);
    const links = [...screen.getByRole('navigation', { name: 'Account' }).querySelectorAll('a')];
    expect(links.find((link) => link.getAttribute('href') === current)?.getAttribute('aria-current')).toBe('page');
    expect(links.find((link) => link.getAttribute('href') === other)?.hasAttribute('aria-current')).toBe(false);
  });

  it('keeps the page to return to after signing in', () => {
    open('/login?next=/invite/test-token');
    expect(document.querySelector('a[href*="?next=%2Finvite%2Ftest-token"]')).not.toBeNull();
    expect(pageText()).toContain('Accepting an invitation? Sign in or create an account with the invited email.');
  });
});
