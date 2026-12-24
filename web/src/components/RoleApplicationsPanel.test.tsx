// @vitest-environment jsdom
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import { heldReply, refuse, renderAt } from '../test/dom';
import { application, eventEditorApi, publishedEvent } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

// These run the panel on the event page, which shows its messages. A successful
// review is in EventEditorView.test.tsx, with the panels it refreshes.
const read = 'GET /api/events/event-1/role-applications';
const review = 'PATCH /api/events/event-1/role-applications/application-1';

function open(replies: Record<string, unknown> = {}) {
  const server = eventEditorApi(publishedEvent, 'owner', replies);
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  return server;
}

async function accept() {
  const panel = (await screen.findByText('Private review')).closest('section')!;
  await userEvent.selectOptions(within(panel).getByLabelText('Status'), 'accepted');
  await userEvent.click(within(panel).getByRole('button', { name: 'Update status' }));
  return panel;
}

it('appears once the applications have loaded', async () => {
  const reply = heldReply();
  open({ [read]: reply.reply });
  await screen.findByText('Staffing board');
  expect(screen.queryByText('Private review')).toBeNull();
  reply.send([application]);
  expect(await screen.findByText('Bring a keyboard.')).toBeTruthy();
});

it('keeps the chosen status after a failed review', async () => {
  open({ [review]: refuse(500, 'could not review application') });
  const panel = await accept();
  expect(await screen.findByText('could not review application')).toBeTruthy();
  expect(within(panel).getByLabelText('Status')).toHaveProperty('value', 'accepted');
  expect(within(panel).getByText('Submitted', { selector: 'span' })).toBeTruthy();
});

it('drops the applications when a review shows that access was lost', async () => {
  const server = open({ [review]: refuse(403, 'forbidden') });
  await screen.findByText('Private review');
  server.routes[read] = refuse(403, 'forbidden');
  await accept();
  await waitFor(() => expect(screen.queryByText('Private review')).toBeNull());
  expect(screen.queryByText('Bring a keyboard.')).toBeNull();
  expect(screen.getByText('You do not have access to this.')).toBeTruthy();
});

it('invites an accepted applicant only when that is wanted and needed', async () => {
  const accepted = (body: object) => ({ ...application, ...body, access: 'invited' });
  const server = open({ [review]: accepted });
  const panel = (await screen.findByText('Private review')).closest('section')!;
  const invite = () => within(panel).queryByRole('checkbox');
  expect(panel.textContent).toContain('not in this workspace');
  expect(invite()).toBeNull();
  await userEvent.selectOptions(within(panel).getByLabelText('Status'), 'accepted');
  expect(invite()).toHaveProperty('checked', true);
  await userEvent.click(invite()!);
  await userEvent.click(within(panel).getByRole('button', { name: 'Update status' }));
  await waitFor(() => expect(server.sent(review)).toEqual([{ status: 'accepted' }]));
  // Someone who was invited already does not get a second invitation by default.
  await waitFor(() => expect(panel.textContent).toContain('invited to this workspace'));
  expect(within(panel).getByLabelText(/Send the workspace invitation again/)).toHaveProperty('checked', false);
});

it('does not offer to invite a member', async () => {
  open({ [read]: [{ ...application, status: 'accepted', access: 'member' }] });
  const panel = (await screen.findByText('Private review')).closest('section')!;
  expect(panel.textContent).toContain('in this workspace');
  expect(within(panel).queryByRole('checkbox')).toBeNull();
});
