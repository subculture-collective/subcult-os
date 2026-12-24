// @vitest-environment jsdom
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import type { EventDTO, WorkspaceRole } from '../domain';
import { toInputValue, viewerTimeZone } from '../modules/showTime/showTime';
import { fakeApi, heldReply, refuse, renderAt } from '../test/dom';
import { application, archive, cancellationEmail, cancelledEvent, closedEvent, event, eventEditorApi, eventEmailPath, moveEmail, notification, postponedEvent, postponementEmail, publishedEvent, report, settlement, staffingItem, workspace } from '../test/eventEditorApi';
import { EventEditorView } from './EventEditorView';

async function open(shown: EventDTO, viewer: WorkspaceRole, replies: Record<string, unknown> = {}) {
  const server = eventEditorApi(shown, viewer, replies);
  renderAt('/events/event-1?workspaceId=workspace-1', <EventEditorView eventId="event-1" />);
  await screen.findByRole('heading', { level: 1, name: shown.title });
  return server;
}

/** The section of the page that contains this heading or label, once it has loaded. */
async function panel(label: string | RegExp) {
  const section = (await screen.findByText(label)).closest('section');
  if (!section) throw new Error(`${String(label)} is not in a section`);
  await waitFor(() => expect(section.textContent).not.toContain('Loading'));
  return section;
}

function details() {
  return screen.getByRole('group', { name: 'Event details' });
}

function text(element: HTMLElement = document.body) {
  return element.textContent ?? '';
}

describe('a new event', () => {
  it('starts from a workspace', () => {
    fakeApi({});
    renderAt('/events/new', <EventEditorView eventId="new" />);
    expect(text()).toContain('Events start inside a workspace');
  });

  it('allows paid pricing once the workspace shows a finance role', async () => {
    const reply = heldReply();
    fakeApi({ 'GET /api/workspaces/workspace-1': reply.reply });
    renderAt('/events/new?workspaceId=workspace-1', <EventEditorView eventId="new" />);
    expect(text()).toContain('Publish checklist');
    expect(text()).toContain('USD only');
    expect(text()).toContain('Fixed paid pricing requires an owner or finance workspace role. Free events can still be created.');
    expect(screen.getByRole('radio', { name: /Fixed paid ticket/ })).toHaveProperty('disabled', true);
    expect(screen.getByRole('radio', { name: /Free reservation/ })).toHaveProperty('disabled', false);
    expect(screen.getByLabelText<HTMLSelectElement>('Time zone')).toMatchObject({ value: viewerTimeZone(), required: true, disabled: false });

    reply.send(workspace('owner'));
    await waitFor(() => expect(screen.getByRole('radio', { name: /Fixed paid ticket/ }).closest('fieldset')).toHaveProperty('disabled', false));
    expect(screen.getByRole('radio', { name: /Fixed paid ticket/ })).toHaveProperty('disabled', false);
  });
});

describe('event details', () => {
  it('says why the public page is hidden, and links to it nowhere', async () => {
    await open({ ...publishedEvent, publicUrl: null, hiddenReason: 'It copies another show.' }, 'owner');
    for (const said of ['have hidden the public page', 'Reason: It copies another show.', 'Tickets that guests already have stay valid']) expect(text()).toContain(said);
    expect(text()).not.toContain('The public page is up');
    expect(screen.queryByRole('link', { name: /public page/i })).toBeNull();
    expect(await screen.findByRole('link', { name: 'Door' })).toBeTruthy();
  });

  it.each([
    [event, 'Publish public page', 'Save your changes before publishing.'],
    [publishedEvent, 'End of night…', 'Save your changes before ending the night.'],
  ])('requires saved edits before a lifecycle change', async (shown, action, warning) => {
    await open(shown, 'owner');
    expect(await screen.findByRole('button', { name: action })).toHaveProperty('disabled', false);
    await userEvent.type(within(details()).getByLabelText('Title'), ' late');
    expect(screen.getByRole('button', { name: action })).toHaveProperty('disabled', true);
    expect(text()).toContain(warning);
  });

  it.each<['owner' | 'organizer' | 'door' | 'crew', 'draft' | 'live', string[]]>([
    ['owner', 'draft', ['Door', 'Open Door', 'Publish public page']],
    ['organizer', 'draft', []],
    ['crew', 'draft', []],
    ['owner', 'live', ['Door', 'Open Door', 'End of night…']],
    ['door', 'live', ['Door', 'Open Door']],
    ['organizer', 'live', []],
    ['crew', 'live', []],
  ])('offers the %s of a %s show what the server lets them do', async (viewer, state, offered) => {
    await open(state === 'draft' ? event : publishedEvent, viewer);
    // The page names something for each role once it knows the role.
    await screen.findAllByText({ owner: 'Volunteer door links', organizer: 'Availability polls', door: 'Owners and organizers edit event details.', crew: 'Owners and organizers edit event details.' }[viewer]);
    const names = [...document.querySelectorAll('a, button')].map((control) => control.textContent);
    const limited = ['Door', 'Open Door', 'Publish public page', 'End of night…'];
    expect(limited.filter((name) => names.includes(name))).toEqual(offered);
    await waitFor(() => expect(document.title).toBe('Night Market | Subcult OS'));
  });

  it('locks the details while saving, then shows the saved event', async () => {
    const reply = heldReply();
    const server = await open(event, 'owner', { 'PATCH /api/events/event-1': reply.reply });
    await userEvent.type(within(details()).getByLabelText('Title'), ' late');
    await userEvent.click(within(details()).getByRole('button', { name: /^Save/ }));
    expect(details()).toHaveProperty('disabled', true);
    expect(server.sent('PATCH /api/events/event-1')).toEqual([expect.objectContaining({ title: 'Night Market late' })]);

    reply.send({ ...event, title: 'Night Market late' });
    expect(await screen.findByRole('heading', { level: 1, name: 'Night Market late' })).toBeTruthy();
    expect(details()).toHaveProperty('disabled', false);
  });

  it('locks the details while publishing', async () => {
    const reply = heldReply();
    await open(event, 'owner', { 'POST /api/events/event-1/publish': reply.reply });
    await userEvent.click(await screen.findByRole('button', { name: 'Publish public page' }));
    expect(details()).toHaveProperty('disabled', true);
    reply.send(publishedEvent);
    expect(await screen.findByRole('button', { name: 'End of night…' })).toBeTruthy();
    expect(details()).toHaveProperty('disabled', false);
  });

  it('moves a show only after its owner confirms the new time', async () => {
    vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-06-10T12:00:00Z') });
    try {
      const move = 'POST /api/events/event-1/move';
      const shown = { ...publishedEvent, endsAt: '2026-06-14T03:00:00Z', reservedCount: 26 };
      const moved = { ...shown, startsAt: '2026-06-20T23:00:00.000Z', endsAt: '2026-06-21T03:00:00.000Z' };
      const path = eventEmailPath('move');
      const untold = { guests: { ...moveEmail.guests, toSend: 26 }, crew: moveEmail.crew };
      let emails = moveEmail;
      const server = await open(shown, 'owner', {
        [move]: () => { emails = untold; return moved; },
        [`GET ${path}`]: () => emails,
        [`POST ${path}`]: { ...untold, guests: { ...untold.guests, toSend: 0, waiting: 26 } },
      });
      const section = await panel('Move the show');
      expect(within(details()).getByLabelText<HTMLInputElement>('Starts at').disabled).toBe(true);
      const start = within(section).getByLabelText<HTMLInputElement>('New start');
      const ask = () => userEvent.click(within(section).getByRole('button', { name: 'Move the show…' }));
      await ask();
      expect(screen.queryByRole('heading', { name: 'Tell your guests and crew' })).toBeNull();
      expect(text(section)).toContain('The show is already at this time.');
      fireEvent.change(start, { target: { value: toInputValue('2026-06-01T23:00:00Z', null) } });
      await ask();
      expect(text(section)).toContain('Choose a start in the future.');

      fireEvent.change(start, { target: { value: toInputValue('2026-06-20T23:00:00Z', null) } });
      expect(within(section).getByLabelText<HTMLInputElement>('New end (optional)').value).toBe(toInputValue('2026-06-21T03:00:00Z', null));
      await ask();
      const question = within(section).getByRole('group', { name: 'Move the show' });
      for (const said of ['Move Night Market from', 'Tickets stay valid.', 'Open shifts move by the same amount of time.', 'Nobody is emailed until you ask for it, and nobody is refunded.']) expect(text(question)).toContain(said);
      await userEvent.click(within(question).getByRole('button', { name: 'Keep the date' }));
      expect(server.sent(move)).toHaveLength(0);

      await ask();
      await userEvent.click(within(section).getByRole('button', { name: 'Move the show' }));
      await waitFor(() => expect(text()).toContain('The show moved to'));
      expect(server.sent(move)).toEqual([{ startsAt: moved.startsAt, endsAt: moved.endsAt, moveShifts: true }]);
      expect(within(details()).getByLabelText<HTMLInputElement>('Starts at').value).toBe(toInputValue(moved.startsAt, null));

      await userEvent.click(await screen.findByRole('button', { name: 'Email 26 guests…' }));
      expect(text(screen.getByRole('group', { name: 'Email about the new time' }))).toContain('Your ticket is still valid.');
      expect(server.sent(`POST ${path}`)).toHaveLength(0);
      await userEvent.click(screen.getByRole('button', { name: 'Send 26 emails' }));
      expect(text(await panel('Guests:'))).toContain('Guests: 26 waiting to be sent.');
      expect(server.sent(`POST ${path}`)).toHaveLength(1);
    } finally {
      vi.useRealTimers();
    }
  });

  it('moves a show at the clock of the place it moves to', async () => {
    vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-06-10T12:00:00Z') });
    try {
      const move = 'POST /api/events/event-1/move';
      const shown: EventDTO = { ...publishedEvent, startsAt: '2026-06-14T00:00:00Z', endsAt: '2026-06-14T04:00:00Z', timeZone: 'America/New_York' };
      const moved: EventDTO = { ...shown, startsAt: '2026-06-14T01:00:00.000Z', endsAt: '2026-06-14T05:00:00.000Z', timeZone: 'America/Chicago' };
      const server = await open(shown, 'owner', { [move]: moved, [`GET ${eventEmailPath('move')}`]: moveEmail });
      expect(within(details()).getByLabelText<HTMLSelectElement>('Time zone')).toMatchObject({ value: 'America/New_York', disabled: true });
      expect(text(details())).toContain('An owner can change the time zone by moving the show on this page.');

      const section = await panel('Move the show');
      const field = (label: string) => within(section).getByLabelText<HTMLInputElement>(label);
      expect([field('New start').value, field('New end (optional)').value]).toEqual(['2026-06-13T20:00', '2026-06-14T00:00']);
      await userEvent.selectOptions(field('Time zone'), 'America/Chicago');
      expect([field('New start').value, field('New end (optional)').value]).toEqual(['2026-06-13T20:00', '2026-06-14T00:00']);
      await userEvent.click(within(section).getByRole('button', { name: 'Move the show…' }));
      expect(text(section)).toContain('from Jun 13, 2026, 8:00 PM EDT to Jun 13, 2026, 8:00 PM CDT, until Jun 14, 2026, 12:00 AM CDT?');
      await userEvent.click(within(section).getByRole('button', { name: 'Move the show' }));
      expect(await screen.findByText('The show moved to Jun 13, 2026, 8:00 PM CDT.')).toBeTruthy();
      expect(server.sent(move)).toEqual([{ startsAt: moved.startsAt, endsAt: moved.endsAt, timeZone: 'America/Chicago', moveShifts: true }]);
    } finally {
      vi.useRealTimers();
    }
  });

  it('offers to move the shifts of a draft with its start', async () => {
    const save = 'PATCH /api/events/event-1';
    const moved: EventDTO = { ...event, startsAt: '2026-06-20T23:00:00.000Z' };
    const server = await open(event, 'owner', { [save]: moved });
    const start = within(details()).getByLabelText<HTMLInputElement>('Starts at');
    const offer = () => within(details()).queryByRole<HTMLInputElement>('checkbox', { name: /^Move open shifts and tasks/ });
    const choose = (at: string) => fireEvent.change(start, { target: { value: toInputValue(at, event.timeZone) } });
    const submit = () => userEvent.click(within(details()).getByRole('button', { name: /^Save/ }));
    expect(offer()).toBeNull();
    choose(moved.startsAt);
    expect(offer()?.checked).toBe(true);
    await submit();
    await waitFor(() => expect(offer()).toBeNull());
    choose(event.startsAt);
    await userEvent.click(offer()!);
    await submit();
    await waitFor(() => expect(server.sent(save)).toHaveLength(2));
    expect(server.sent(save)).toEqual([expect.objectContaining({ startsAt: moved.startsAt, moveShifts: true }), expect.objectContaining({ moveShifts: false })]);
  });

  it('offers to move the shifts to the date of a poll option', async () => {
    const save = 'PATCH /api/events/event-1';
    const option = (id: string, startsAt: string) => ({ id, startsAt, endsAt: null, timezone: 'America/Chicago' });
    const poll = { id: 'poll-1', prompt: 'Which night?', status: 'open', showNames: false, closesAt: null, chosenOptionId: null, totals: {}, options: [option('option-1', '2026-06-20T23:00:00Z'), option('option-2', '2026-06-21T23:00:00Z')] };
    const server = await open(event, 'organizer', { 'GET /api/events/event-1/polls': [poll], [save]: { ...event, startsAt: '2026-06-21T23:00:00Z' } });
    const section = await panel(/^Ask crew and performers/);
    const offer = await within(section).findByRole<HTMLInputElement>('checkbox', { name: /^Move open shifts and tasks/ });
    expect(offer.checked).toBe(true);
    await userEvent.click(offer);
    await userEvent.click(within(section).getByRole('button', { name: 'Use option 2' }));
    await waitFor(() => expect(server.sent(save)).toEqual([{ pollOptionId: 'option-2', moveShifts: false }]));
  });

  it('gives an event from before time zones its first one without moving it', async () => {
    const saved: EventDTO = { ...publishedEvent, timeZone: 'Asia/Tokyo' };
    const server = await open(publishedEvent, 'owner', { 'PATCH /api/events/event-1': saved });
    const zone = () => within(details()).getByLabelText<HTMLSelectElement>('Time zone');
    expect(zone()).toMatchObject({ value: '', required: false, disabled: false });
    expect(text(details())).toContain('Choosing it does not move the show.');
    await userEvent.selectOptions(zone(), 'Asia/Tokyo');
    expect(within(details()).getByLabelText<HTMLInputElement>('Starts at').value).toBe(toInputValue(publishedEvent.startsAt, 'Asia/Tokyo'));
    await userEvent.click(within(details()).getByRole('button', { name: /^Save/ }));
    await waitFor(() => expect(zone().disabled).toBe(true));
    const [sent] = server.sent('PATCH /api/events/event-1') as [Record<string, unknown>];
    expect(sent.timeZone).toBe('Asia/Tokyo');
    expect(Date.parse(String(sent.startsAt ?? publishedEvent.startsAt))).toBe(Date.parse(publishedEvent.startsAt));
  });

  it('postpones a show, then puts it back on for the date it had, and offers an email each time', async () => {
    vi.useFakeTimers({ toFake: ['Date'], now: new Date('2026-06-10T12:00:00Z') });
    try {
      const [postpone, move] = ['POST /api/events/event-1/postpone', 'POST /api/events/event-1/move'];
      const shown = { ...publishedEvent, reservedCount: 26 };
      const told = `POST ${eventEmailPath('postponement')}`;
      const { guests, crew } = postponementEmail;
      const server = await open(shown, 'owner', {
        [postpone]: postponedEvent, [move]: shown,
        [told]: { guests: { ...guests, toSend: 0, waiting: 26 }, crew: { ...crew, toSend: 0, waiting: 1 } },
        [`GET ${eventEmailPath('move')}`]: { ...moveEmail, guests: { ...moveEmail.guests, toSend: 26 } },
      });
      await userEvent.click(await screen.findByRole('button', { name: 'Postpone the show…' }));
      const question = screen.getByRole('group', { name: 'Postpone the show' });
      for (const said of ['Postpone Night Market?', 'the door admits nobody until you set a date', 'Nobody is emailed or refunded until you ask for it']) expect(text(question)).toContain(said);
      await userEvent.click(within(question).getByRole('button', { name: 'Keep the date' }));
      expect(server.sent(postpone)).toHaveLength(0);

      await userEvent.click(screen.getByRole('button', { name: 'Postpone the show…' }));
      await userEvent.click(screen.getByRole('button', { name: 'Postpone the show' }));
      expect(await screen.findByText('The show is postponed. Tell your guests.')).toBeTruthy();
      expect(server.sent(postpone)).toHaveLength(1);
      expect(text(screen.getByRole('heading', { name: 'This show is postponed' }).closest('section')!)).toContain('refund them under Paid tickets');
      for (const gone of ['Postpone the show…', 'Move the show…', 'End of night…']) expect(screen.queryByRole('button', { name: gone })).toBeNull();
      for (const gone of ['Door', 'Open Door']) expect(screen.queryByRole('link', { name: gone })).toBeNull();
      expect(screen.getByRole('button', { name: 'Cancel the show…' })).toBeTruthy();
      expect(within(details()).getByLabelText<HTMLInputElement>('Starts at').disabled).toBe(true);

      await panel('Nobody has been emailed about the postponement yet.');
      await userEvent.click(screen.getByRole('button', { name: 'Email 26 guests and 1 crew member…' }));
      const emails = screen.getByRole('group', { name: 'Email about the postponement' });
      for (const said of ['Postponed: Night Market', 'Your ticket stays valid for the new date.', 'You are not needed on that date.']) expect(text(emails)).toContain(said);
      expect(server.sent(told)).toHaveLength(0);
      await userEvent.click(within(emails).getByRole('button', { name: 'Send 27 emails' }));
      expect(text(await panel('Guests:'))).toContain('Guests: 26 waiting to be sent.');
      expect(server.sent(told)).toHaveLength(1);

      const section = await panel('Set the new date');
      await userEvent.click(within(section).getByRole('button', { name: 'Set the new date…' }));
      for (const said of ['Put Night Market back on for', 'Tickets stay valid and go on sale again.', 'Nobody is emailed until you ask for it, and nobody is refunded.']) expect(text(section)).toContain(said);
      expect(text(section)).not.toContain('what the date was before');
      await userEvent.click(within(section).getByRole('button', { name: 'Set the new date' }));
      expect(await screen.findByText(/^The show is back on for /)).toBeTruthy();
      expect(server.sent(move)).toEqual([{ startsAt: shown.startsAt, endsAt: shown.endsAt, moveShifts: true }]);
      expect(screen.getByRole('button', { name: 'End of night…' })).toBeTruthy();
      await panel('Nobody has been emailed about the new time yet.');
    } finally {
      vi.useRealTimers();
    }
  });

  const day = 24 * 60 * 60 * 1000;
  it.each([
    ['has not started', day, 2 * day, 'This show has not started. It starts '],
    ['is not over', -day, day, 'This show is not over. It ends '],
    ['is over', -2 * day, -day, null],
    ['has no end time', -day, null, null],
  ])('asks before it ends the night of a show that %s', async (_, startsIn, endsIn, warning) => {
    const close = 'POST /api/events/event-1/end-of-night';
    const at = (offset: number) => new Date(Date.now() + offset).toISOString();
    const server = await open({ ...publishedEvent, startsAt: at(startsIn), endsAt: endsIn === null ? null : at(endsIn) }, 'owner', { [close]: refuse(409, 'pending paid tickets') });
    await userEvent.click(await screen.findByRole('button', { name: 'End of night…' }));
    const question = screen.getByRole('group', { name: 'End of night' });
    expect(text(question)).toContain('End the night for Night Market? Ticket sales stop, the door admits nobody else, and the report keeps the numbers from now, even if you refund a guest later. You cannot undo this.');
    if (warning) expect(text(question)).toContain(warning);
    else expect(text(question)).not.toContain('This show');
    await userEvent.click(within(question).getByRole('button', { name: 'Keep the show open' }));
    expect(server.sent(close)).toHaveLength(0);

    await userEvent.click(screen.getByRole('button', { name: 'End of night…' }));
    await userEvent.click(screen.getByRole('button', { name: 'End of night' }));
    expect(await screen.findByText('pending paid tickets')).toBeTruthy();
    expect(server.sent(close)).toHaveLength(1);
  });

  it('asks before it closes a cancelled show', async () => {
    await open(cancelledEvent, 'owner');
    await userEvent.click(await screen.findByRole('button', { name: 'Close the event…' }));
    expect(text(screen.getByRole('group', { name: 'Close the event' }))).toContain('Close Night Market? Its report keeps the numbers from now, so refund your guests first. You cannot undo this.');
  });

  it('leaves the date of a postponed show to its owner', async () => {
    await open(postponedEvent, 'organizer');
    expect(text((await screen.findByRole('heading', { name: 'This show is postponed' })).closest('section')!)).toContain('An owner can set the new date or cancel the show.');
    for (const gone of ['Set the new date…', 'Cancel the show…']) expect(screen.queryByRole('button', { name: gone })).toBeNull();
  });

  it('cancels a show only after its owner confirms it', async () => {
    const cancel = 'POST /api/events/event-1/cancel';
    const server = await open(publishedEvent, 'owner', { [cancel]: cancelledEvent });
    await userEvent.click(await screen.findByRole('button', { name: 'Cancel the show…' }));
    const question = screen.getByRole('group', { name: 'Cancel the show' });
    for (const said of ['Cancel Night Market? You cannot undo this.', 'Nobody is emailed or refunded until you ask for it']) expect(text(question)).toContain(said);
    await userEvent.click(within(question).getByRole('button', { name: 'Keep the show' }));
    expect(server.sent(cancel)).toHaveLength(0);

    await userEvent.click(screen.getByRole('button', { name: 'Cancel the show…' }));
    await userEvent.click(screen.getByRole('button', { name: 'Cancel the show' }));
    expect(await screen.findByText('The show is cancelled. Tell your guests.')).toBeTruthy();
    expect(server.sent(cancel)).toHaveLength(1);
    expect(text(screen.getByRole('heading', { name: 'This show is cancelled' }).closest('section')!)).toContain('Refund guests under Paid tickets');
    expect(screen.getByRole('button', { name: 'Close the event…' })).toBeTruthy();
    for (const gone of ['Cancel the show…', 'End of night…']) expect(screen.queryByRole('button', { name: gone })).toBeNull();
    for (const gone of ['Door', 'Open Door']) expect(screen.queryByRole('link', { name: gone })).toBeNull();
  });

  it('asks only people who handle money to refund the guests of a cancelled show', async () => {
    await open(cancelledEvent, 'organizer');
    const steps = (await screen.findByRole('heading', { name: 'This show is cancelled' })).closest('section')!;
    expect(text(steps)).toContain('Guests are told when an owner emails them');
    expect(text(steps)).not.toContain('Refund guests');
    expect(screen.queryByRole('heading', { name: 'Tell your guests and crew' })).toBeNull();
  });

  it('emails guests and crew only after the owner has read the messages', async () => {
    const path = eventEmailPath('cancellation');
    const { guests, crew } = cancellationEmail;
    const queued = { guests: { ...guests, toSend: 0, waiting: 26 }, crew: { ...crew, toSend: 0, waiting: 1 } };
    const delivered = { guests: { ...queued.guests, waiting: 0, sent: 25, failed: ['gone@example.com'] }, crew: { ...queued.crew, waiting: 0, sent: 1 } };
    let reply: unknown = cancellationEmail;
    const server = await open(cancelledEvent, 'owner', { [`GET ${path}`]: () => reply, [`POST ${path}`]: queued });
    await panel('Nobody has been emailed about the cancellation yet.');
    await userEvent.click(screen.getByRole('button', { name: 'Email 26 guests and 1 crew member…' }));
    const question = () => screen.getByRole('group', { name: 'Email about the cancellation' });
    for (const said of ['Cancelled: Night Market', '[link to their ticket]', 'no longer needed']) expect(text(question())).toContain(said);
    await userEvent.click(within(question()).getByRole('button', { name: 'Do not send' }));
    expect(server.sent(`POST ${path}`)).toHaveLength(0);

    await userEvent.click(screen.getByRole('button', { name: 'Email 26 guests and 1 crew member…' }));
    await userEvent.click(within(question()).getByRole('button', { name: 'Send 27 emails' }));
    const state = await panel('Guests:');
    expect(text(state)).toContain('Guests: 26 waiting to be sent.');
    expect(text(state)).toContain('Crew: 1 waiting to be sent.');
    expect(within(state).queryByRole('button', { name: /^Email/ })).toBeNull();
    expect(text()).toContain('The emails are on their way.');

    reply = delivered;
    await userEvent.click(within(state).getByRole('button', { name: 'Check again' }));
    await waitFor(() => expect(text(state)).toContain('Guests: 25 sent, 1 may not have arrived.Tell these people another way: gone@example.com'));
    expect(server.sent(`POST ${path}`)).toHaveLength(1);
  });

  it.each([
    [{ toSend: 0 }, 'Nobody has a ticket or is on the crew'],
    [{ toSend: 0, held: 3 }, 'Guests: 3 not sent, because this site does not send email.'],
    [{ toSend: 2, sent: 3 }, 'Guests: 3 sent, 2 not emailed yet.'],
  ])('says who was told about the cancellation %#', async (guests, said) => {
    await open(cancelledEvent, 'owner', { [`GET ${eventEmailPath('cancellation')}`]: { guests: { ...cancellationEmail.guests, ...guests }, crew: { ...cancellationEmail.crew, toSend: 0 } } });
    await waitFor(() => expect(text(screen.getByRole('heading', { name: 'Tell your guests and crew' }).closest('section')!)).toContain(said));
  });

  it('says that a closed show was cancelled, and offers it no public money summary', async () => {
    const server = await open({ ...closedEvent, cancelledAt: cancelledEvent.cancelledAt }, 'owner');
    expect(await screen.findByText('Cancelled, then closed out. The report is on this page.')).toBeTruthy();
    await screen.findByText('Settlement summary');
    expect(server.sent('GET /api/events/event-1/money-summary')).toHaveLength(0);
  });

  it.each<[EventDTO, WorkspaceRole]>([[event, 'owner'], [publishedEvent, 'organizer'], [publishedEvent, 'finance'], [closedEvent, 'owner']])('does not offer to cancel %#', async (shown, viewer) => {
    const server = await open(shown, viewer);
    await waitFor(() => expect(server.sent('GET /api/workspaces/workspace-1')).not.toHaveLength(0));
    expect(screen.queryByRole('button', { name: 'Cancel the show…' })).toBeNull();
  });

  it('locks pricing once tickets exist', async () => {
    await open({ ...publishedEvent, reservedCount: 1, ticketPriceCents: 1500 }, 'owner');
    expect(text()).toContain('Pricing is locked once tickets exist or after the event closes.');
    expect(text()).toContain('$15.00 USD');
  });

  it('lets finance change the refund note while tickets sell', async () => {
    const server = await open({ ...publishedEvent, reservedCount: 1 }, 'owner', { 'PATCH /api/events/event-1': { ...publishedEvent, refundNote: 'Write to us.', refundPolicy: 'The refund rules. Write to us.' } });
    expect(text()).toContain('What guests read before they pay' + 'The refund rules.');
    const note = screen.getByLabelText('Your refund note (optional)');
    await waitFor(() => expect(note).toHaveProperty('disabled', false));
    await userEvent.type(note, 'Write to us.');
    await userEvent.click(within(details()).getByRole('button', { name: /^Save/ }));
    expect(await screen.findByText('The refund rules. Write to us.')).toBeTruthy();
    expect(server.sent('PATCH /api/events/event-1')).toEqual([expect.objectContaining({ refundNote: 'Write to us.' })]);
  });

  it.each<[EventDTO, WorkspaceRole]>([[publishedEvent, 'organizer'], [closedEvent, 'owner']])('keeps the refund note as it is %#', async (shown, viewer) => {
    const server = await open(shown, viewer);
    await waitFor(() => expect(server.sent('GET /api/workspaces/workspace-1')).not.toHaveLength(0));
    expect(screen.getByLabelText('Your refund note (optional)')).toHaveProperty('disabled', true);
  });

  it('asks for no refund note on a free event', async () => {
    await open({ ...event, pricingMode: 'free', ticketPriceCents: 0, refundPolicy: '' }, 'owner');
    expect(screen.queryByLabelText('Your refund note (optional)')).toBeNull();
  });
});

describe('role applications and participants', () => {
  it('lets an owner review an application', async () => {
    const server = await open(publishedEvent, 'owner', {
      'PATCH /api/events/event-1/role-applications/application-1': { ...application, status: 'accepted', access: 'invited' },
    });
    const review = await panel('Private review');
    await panel('Notification activity');
    const before = { notices: server.sent('GET /api/events/event-1/notifications').length, participants: server.sent('GET /api/events/event-1/participants').length };
    for (const shown of ['Performer', 'Alex', 'Bring a keyboard.']) expect(text(review)).toContain(shown);
    await userEvent.selectOptions(within(review).getByLabelText('Status'), 'accepted');
    await userEvent.click(within(review).getByRole('button', { name: 'Update status' }));
    expect(await screen.findByText(`Application updated. The email to ${application.applicantEmail} invites them to the workspace.`)).toBeTruthy();
    expect(server.sent('PATCH /api/events/event-1/role-applications/application-1')).toEqual([{ status: 'accepted', invite: true }]);
    // A review can queue a notification and change the roster.
    await waitFor(() => expect(server.sent('GET /api/events/event-1/notifications')).toHaveLength(before.notices + 1));
    await waitFor(() => expect(server.sent('GET /api/events/event-1/participants')).toHaveLength(before.participants + 1));
  });

  it('keeps the message out of the participant roster', async () => {
    await open(publishedEvent, 'owner');
    const roster = await panel('Participant roster');
    for (const shown of ['Accepted participants', 'Performer', 'Alex', 'Confirmed']) expect(text(roster)).toContain(shown);
    expect(text(roster)).not.toContain('Bring a keyboard.');
  });
});

describe('staffing board', () => {
  const controls = ['Add staffing item', 'Assign to', 'Clear assignee', 'Mark completed', 'Mark cancelled'];

  it('gives an owner the controls', async () => {
    await open(publishedEvent, 'owner');
    const board = await panel('Staffing board');
    await within(board).findByText('Load in');
    for (const control of controls) expect(text(board)).toContain(control);
  });

  it('shows a member the board without the controls', async () => {
    await open(publishedEvent, 'member');
    const board = await panel('Staffing board');
    await within(board).findByText('Load in');
    for (const count of ['Open', 'Assigned', 'Completed', 'Cancelled']) expect(text(board)).toContain(count);
    for (const control of controls) expect(text(board)).not.toContain(control);
  });

  it('adds an item and clears the form', async () => {
    const server = await open(publishedEvent, 'owner', {
      'POST /api/events/event-1/staffing': { ...staffingItem, id: 'staffing-2', title: 'Sound check' },
    });
    const board = await panel('Staffing board');
    const title = within(board).getByLabelText('Title');
    await userEvent.type(title, 'Sound check');
    await userEvent.click(within(board).getByRole('button', { name: 'Add staffing item' }));
    expect(await within(board).findByText('Sound check')).toBeTruthy();
    expect(title).toHaveProperty('value', '');
    expect(server.sent('POST /api/events/event-1/staffing')).toEqual([expect.objectContaining({ title: 'Sound check', kind: 'task' })]);
  });
});

describe('commitments', () => {
  it('gives an owner the controls', async () => {
    await open(publishedEvent, 'owner');
    const list = await panel('Event commitments');
    await within(list).findByText('Confirm projector');
    for (const shown of ['Owner assigned', 'Add commitment', 'Mark done', 'Reopen', 'Cancel']) expect(text(list)).toContain(shown);
  });

  it('shows a member the list without the controls', async () => {
    await open(publishedEvent, 'member');
    const list = await panel('Event commitments');
    await within(list).findByText('Confirm projector');
    for (const control of ['Add commitment', 'Mark done', 'Reopen']) expect(text(list)).not.toContain(control);
  });
});

describe('templates', () => {
  it('offers templates on a draft', async () => {
    await open(event, 'owner');
    await screen.findByRole('option', { name: /Monthly Market/ });
    for (const shown of ['Event templates', 'Apply template', 'Save as template', 'Template private notes']) expect(text()).toContain(shown);
  });

  it.each([['published', publishedEvent, 'owner'], ['seen by a member', event, 'member']] as const)('does not offer them on an event %s', async (_, shown, viewer) => {
    await open(shown, viewer);
    await panel('Event commitments');
    expect(text()).not.toContain('Apply template');
  });
});

describe('activity', () => {
  it('shows an organizer notices and reminders without other private text', async () => {
    const second = { ...notification, id: 'notification-2', recipientEmail: 'morgan@example.com', notificationType: 'staffing.assignment', subject: 'Assigned to Load in' };
    await open(closedEvent, 'organizer', { 'GET /api/events/event-1/notifications': [notification, second] });
    const activity = await panel('Notification activity');
    await within(activity).findByText(/2 queued notifications/);
    for (const shown of ['alex@example.com', 'Role application accepted', 'Application accepted for Performer', 'Staffing assignment', 'morgan@example.com']) expect(text(activity)).toContain(shown);
    for (const hidden of ['Bring a keyboard.', 'Bring the banner.', 'Move doors earlier.', 'Counted short at closeout']) expect(text(activity)).not.toContain(hidden);
    const reminders = await panel('Reminder activity');
    expect(await within(reminders).findByText('Reminder subject')).toBeTruthy();
    expect(text(reminders)).toContain('Reminder preview');
  });
});

describe('closeout', () => {
  it('shows the report and a finalized settlement', async () => {
    await open(closedEvent, 'owner', {
      'GET /api/events/event-1/settlement': { ...settlement, status: 'finalized', finalizedAt: '2026-06-14T03:30:00Z', finalizedByPersonId: 'person-1' },
    });
    const summary = await panel('Report summary');
    for (const shown of [report.title, 'Settlement summary', '$30.00 USD', 'Paid tickets', '12', 'Pending tickets', 'Cancelled tickets', 'Free tickets', 'Reserved total', '24']) expect(text(summary)).toContain(shown);
    const closeout = await panel('Settlement closeout');
    for (const shown of ['Download settlement CSV', 'Gross revenue', '$30.00 USD', '-$2.50 USD', '$27.50 USD', 'finalized (locked)', 'Adjustments are locked after settlement finalization.', 'Cash drawer', 'Counted short at closeout']) expect(text(closeout)).toContain(shown);
    expect(text(closeout)).not.toContain('Finalize settlement');
  });

  it('hides the report and settlement when finance access is refused', async () => {
    await open(closedEvent, 'organizer', {
      'GET /api/events/event-1/report': refuse(403, 'forbidden'),
      'GET /api/events/event-1/settlement': refuse(403, 'forbidden'),
    });
    expect(await screen.findByText('Financial closeout details require an owner or finance workspace role.')).toBeTruthy();
    expect(text()).not.toContain('Settlement closeout');
    expect(text()).not.toContain('Report summary');
  });
});

describe('archive', () => {
  it('shows the record and offers the next draft', async () => {
    await open(closedEvent, 'owner');
    const record = await panel('Private archive');
    for (const shown of ['Created', 'Updated', 'report-1', 'settlement-1', 'Participant record', 'Blair', 'Role PerformerAccepted', 'Staffing record', 'Door shift',
      'Unresolved staffing. Check it before planning the next draft.', 'Back to workspace archive', 'Private notes stay in the archive. The next draft starts clean.',
      'Use these notes while planning the next event.', 'Seed next draft', 'Move doors earlier.']) expect(text(record)).toContain(shown);
    expect(text(record)).not.toContain('alex@example.com');
  });

  it('links a draft that was already seeded', async () => {
    await open(closedEvent, 'owner', { 'GET /api/events/event-1/archive': { ...archive, seededEventId: 'event-2', noteCount: 0, notes: [] } });
    const record = await panel('Private archive');
    expect(within(record).getByRole('link', { name: 'Open seeded draft' }).getAttribute('href')).toBe('/events/event-2?workspaceId=workspace-1');
    expect(text(record)).toContain('Capture one lesson before seeding the next draft.');
    expect(text(record)).not.toContain('Seed next draft');
    expect(record.querySelector('a[href*="/workspace?workspaceId=workspace-1"]')).toBeTruthy();
  });

  it('gives a member no archive actions', async () => {
    await open(closedEvent, 'member');
    const record = await panel('Private archive');
    expect(text(record)).not.toContain('Seed next draft');
    expect(text(record)).not.toContain('Add lesson');
  });
});
