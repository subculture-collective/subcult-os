// @vitest-environment jsdom
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import { heldReply, refuse, renderAt } from '../test/dom';
import { eventEditorApi, publishedEvent, staffingItem } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

// These run the panel on the event page, which shows its messages.
const read = 'GET /api/events/event-1/staffing';
const create = 'POST /api/events/event-1/staffing';
const update = 'PATCH /api/events/event-1/staffing/staffing-1';
const notifications = 'GET /api/events/event-1/notifications';

async function openBoard(replies: Record<string, unknown> = {}, event = publishedEvent) {
  const server = eventEditorApi(event, 'owner', replies);
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  const board = (await screen.findByText('Staffing board')).closest('section')!;
  return { server, board };
}

it('says it is loading, then shows the items', async () => {
  const reply = heldReply();
  const { board } = await openBoard({ [read]: reply.reply });
  expect(within(board).getByText('Loading staffing board…')).toBeTruthy();
  reply.send([staffingItem]);
  expect(await within(board).findByText('Load in')).toBeTruthy();
  expect(within(board).queryByText('Loading staffing board…')).toBeNull();
});

it('assigns a member or a participant and refreshes the notifications', async () => {
  const { server, board } = await openBoard({ [update]: { ...staffingItem, assignedPersonId: undefined, assignedApplicationId: 'application-1', assigneeName: 'Alex' } });
  const assignee = await within(board).findByLabelText('Assign to');
  await within(board).findByRole('option', { name: /Alex/ });
  await screen.findByText('Notification activity');
  const before = server.sent(notifications).length;
  await userEvent.selectOptions(assignee, 'participant:application-1');
  await userEvent.click(within(board).getByRole('button', { name: 'Assign' }));
  expect(await within(board).findByText('Alex')).toBeTruthy();
  await waitFor(() => expect(server.sent(notifications)).toHaveLength(before + 1));

  server.routes[update] = staffingItem;
  await userEvent.selectOptions(within(board).getByLabelText('Assign to'), 'member:person-2');
  await userEvent.click(within(board).getByRole('button', { name: 'Assign' }));
  await waitFor(() => expect(server.sent(update)).toEqual([{ assignedApplicationId: 'application-1' }, { assignedPersonId: 'person-2' }]));
});

it('asks for an assignee before sending anything', async () => {
  const { server, board } = await openBoard();
  await userEvent.selectOptions(await within(board).findByLabelText('Assign to'), '');
  await userEvent.click(within(board).getByRole('button', { name: 'Assign' }));
  expect(await screen.findByText('Select an assignee', { selector: 'p' })).toBeTruthy();
  expect(server.sent(update)).toEqual([]);
});

it.each([
  ['Clear assignee', { clearAssignee: true }],
  ['Mark completed', { status: 'completed' }],
])('sends the change for "%s"', async (button, sent) => {
  const { server, board } = await openBoard({ [update]: staffingItem });
  await userEvent.click(await within(board).findByRole('button', { name: button }));
  await waitFor(() => expect(server.sent(update)).toEqual([sent]));
});

it('asks before it cancels a shift that people hold, and not when nobody does', async () => {
  const empty = { ...staffingItem, id: 'staffing-2', title: 'Flyers', assignedPersonId: undefined, assigneeName: undefined, status: 'open', filledCount: 0 };
  const cancelEmpty = 'PATCH /api/events/event-1/staffing/staffing-2';
  const { server, board } = await openBoard({ [read]: [staffingItem, empty], [update]: { ...staffingItem, status: 'cancelled' }, [cancelEmpty]: { ...empty, status: 'cancelled' } });
  await userEvent.click(await within(board).findByRole('button', { name: 'Mark cancelled…' }));
  expect(within(board).getByText('Cancel “Load in”? One person loses their place.')).toBeTruthy();
  await userEvent.click(within(board).getByRole('button', { name: 'Keep task' }));
  expect(server.sent(update)).toEqual([]);
  await userEvent.click(within(board).getByRole('button', { name: 'Mark cancelled…' }));
  await userEvent.click(within(within(board).getByRole('group', { name: 'Mark cancelled' })).getByRole('button', { name: 'Mark cancelled' }));
  await waitFor(() => expect(server.sent(update)).toEqual([{ status: 'cancelled' }]));

  const flyers = (await within(board).findByText('Flyers')).closest('article')!;
  await waitFor(() => expect(within(flyers).getByRole('button', { name: 'Mark cancelled' }).hasAttribute('disabled')).toBe(false));
  await userEvent.click(within(flyers).getByRole('button', { name: 'Mark cancelled' }));
  await waitFor(() => expect(server.sent(cancelEmpty)).toEqual([{ status: 'cancelled' }]));
});

it('reads and shows times in the zone of the show', async () => {
  const doors = { ...staffingItem, id: 'staffing-2', title: 'Doors', startsAt: '2026-06-13T09:00:00Z', endsAt: undefined };
  const { server, board } = await openBoard({ [create]: doors }, { ...publishedEvent, timeZone: 'Asia/Tokyo' });
  expect(await within(board).findByText('Jun 14, 2026, 6:00 AM GMT+9 → Jun 14, 2026, 6:30 AM GMT+9')).toBeTruthy();
  expect(within(board).getByText("Times are in the show's time zone, Asia/Tokyo.")).toBeTruthy();
  await userEvent.type(within(board).getByLabelText('Title'), 'Doors');
  fireEvent.change(within(board).getByLabelText('Starts at'), { target: { value: '2026-06-13T18:00' } });
  await userEvent.click(within(board).getByRole('button', { name: 'Add staffing item' }));
  expect(await within(board).findByText('Starts Jun 13, 2026, 6:00 PM GMT+9')).toBeTruthy();
  expect(server.sent(create)).toEqual([expect.objectContaining({ startsAt: '2026-06-13T09:00:00.000Z', endsAt: null })]);
});

it('keeps the form after a failed save', async () => {
  const { board } = await openBoard({ [create]: refuse(500, 'could not create staffing item') });
  await within(board).findByText('Load in');
  await userEvent.type(within(board).getByLabelText('Title'), 'Sound check');
  await userEvent.click(within(board).getByRole('button', { name: 'Add staffing item' }));
  expect(await screen.findByText('could not create staffing item')).toBeTruthy();
  expect(within(board).getByLabelText('Title')).toHaveProperty('value', 'Sound check');
});

it('drops the board when a change shows that access was lost', async () => {
  const { server, board } = await openBoard({ [update]: refuse(403, 'forbidden') });
  await within(board).findByText('Load in');
  server.routes[read] = refuse(403, 'forbidden');
  await userEvent.click(within(board).getByRole('button', { name: 'Mark completed' }));
  await waitFor(() => expect(screen.queryByText('Staffing board')).toBeNull());
  expect(screen.getByText('You do not have access to this.')).toBeTruthy();
});

it('changes an item, and says first who is told about a new time', async () => {
  const future = { ...staffingItem, startsAt: '2100-06-13T21:00:00Z', endsAt: '2100-06-13T21:30:00Z', participantRequirements: 'Gloves' };
  const saved = { ...future, title: 'Load in and set up', startsAt: '2100-06-13T22:00:00Z', endsAt: undefined, participantRequirements: '' };
  const { server, board } = await openBoard({ [read]: [future], [update]: refuse(500, 'could not save') }, { ...publishedEvent, timeZone: 'Asia/Tokyo' });
  const item = within(await within(board).findByRole('article', { name: 'Load in' }));
  expect(item.getByText('Participant requirements: Gloves')).toBeTruthy();
  await userEvent.click(item.getByRole('button', { name: 'Edit' }));
  const form = within(item.getByRole('form', { name: 'Edit Load in' }));
  expect(document.activeElement).toBe(form.getByLabelText('Title'));
  expect(form.getByLabelText('Starts at')).toHaveProperty('value', '2100-06-14T06:00');
  expect(form.queryByLabelText('Kind')).toBeNull();

  await userEvent.type(form.getByLabelText('Title'), ' and set up');
  expect(form.getByRole('status').textContent).toBe('');
  fireEvent.change(form.getByLabelText('Ends at'), { target: { value: '2100-06-14T05:00' } });
  await userEvent.click(form.getByRole('button', { name: 'Save changes' }));
  expect(await screen.findByText('The end is before the start.')).toBeTruthy();
  expect(server.sent(update)).toEqual([]);

  fireEvent.change(form.getByLabelText('Starts at'), { target: { value: '2100-06-14T07:00' } });
  fireEvent.change(form.getByLabelText('Ends at'), { target: { value: '' } });
  await userEvent.clear(form.getByLabelText(/^Participant requirements/));
  expect(form.getByRole('status').textContent).toBe('The person on it gets an email about the new time.');
  await userEvent.click(form.getByRole('button', { name: 'Save changes' }));
  expect(await screen.findByText('could not save')).toBeTruthy();
  expect(form.getByLabelText('Title')).toHaveProperty('value', 'Load in and set up');

  server.routes[update] = saved;
  await userEvent.click(form.getByRole('button', { name: 'Save changes' }));
  const after = within(await within(board).findByRole('article', { name: 'Load in and set up' }));
  const change = { title: 'Load in and set up', notes: 'Bring the banner.', participantRequirements: '', startsAt: '2100-06-13T22:00:00.000Z', clearEndsAt: true };
  expect(server.sent(update)).toEqual([change, change]);
  expect(after.queryByRole('form', { name: /^Edit/ })).toBeNull();
  expect(document.activeElement).toBe(after.getByRole('button', { name: 'Edit' }));
});

it('leaves an item as it was when somebody stops editing', async () => {
  const { server, board } = await openBoard();
  await userEvent.click(await within(board).findByRole('button', { name: 'Edit' }));
  await userEvent.type(within(board).getByRole('form', { name: 'Edit Load in' }).querySelector('input')!, 'x');
  await userEvent.click(within(board).getByRole('button', { name: 'Stop editing' }));
  expect(within(board).getByRole('article', { name: 'Load in' })).toBeTruthy();
  expect(document.activeElement).toBe(within(board).getByRole('button', { name: 'Edit' }));
  expect(server.sent(update)).toEqual([]);
});

it.each([
  ['completed', { capacity: 1, filledCount: 1 }, 'assigned', true],
  ['cancelled', { capacity: 3, filledCount: 1 }, 'open', false],
])('opens a %s item again', async (status, places, reopened, canCancel) => {
  const { server, board } = await openBoard({ [read]: [{ ...staffingItem, status, ...places }], [update]: { ...staffingItem, status: reopened } });
  const again = await within(board).findByRole('button', { name: 'Open again' });
  expect(within(board).queryByRole('button', { name: 'Mark completed' })).toBeNull();
  expect(within(board).queryByRole('button', { name: /^Mark cancelled/ }) !== null).toBe(canCancel);
  await userEvent.click(again);
  await waitFor(() => expect(server.sent(update)).toEqual([{ status: reopened }]));
});
