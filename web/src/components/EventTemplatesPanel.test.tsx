// @vitest-environment jsdom
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import { heldReply, refuse, renderAt } from '../test/dom';
import { event, eventEditorApi, publishedEvent, template } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

// These run the panel on the event page, which shows its messages.
const read = 'GET /api/workspaces/workspace-1/event-templates';
const save = 'POST /api/workspaces/workspace-1/event-templates';
const apply = 'POST /api/events/event-1/apply-template';

async function openPanel(replies: Record<string, unknown> = {}, shown = event) {
  const server = eventEditorApi(shown, 'owner', replies);
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  const panel = (await screen.findByText('Private template tools')).closest('section')!;
  return { server, panel };
}

it('says it is loading, then offers the first template', async () => {
  const reply = heldReply();
  const { panel } = await openPanel({ [read]: reply.reply });
  expect(within(panel).getByText('Loading templates…')).toBeTruthy();
  reply.send([template]);
  await waitFor(() => expect(within(panel).getByLabelText('Template')).toHaveProperty('value', 'template-1'));
});

it('fills the event form from an applied template', async () => {
  const { server, panel } = await openPanel({ [apply]: { ...event, title: 'Monthly Market' } });
  await waitFor(() => expect(within(panel).getByRole('button', { name: 'Apply template' })).toHaveProperty('disabled', false));
  await userEvent.click(within(panel).getByRole('button', { name: 'Apply template' }));
  expect(await screen.findByText('Template applied')).toBeTruthy();
  expect(screen.getByDisplayValue('Monthly Market')).toBeTruthy();
  expect(server.sent(apply)).toEqual([{ templateId: 'template-1' }]);
});

it('leaves the event form alone when a template cannot be applied', async () => {
  const { panel } = await openPanel({ [apply]: refuse(500, 'could not apply template') });
  await waitFor(() => expect(within(panel).getByRole('button', { name: 'Apply template' })).toHaveProperty('disabled', false));
  await userEvent.click(within(panel).getByRole('button', { name: 'Apply template' }));
  expect(await screen.findByText('could not apply template')).toBeTruthy();
  expect(screen.getByDisplayValue(event.title)).toBeTruthy();
});

it('saves the form as it stands, and keeps the chosen template', async () => {
  const { server, panel } = await openPanel({ [save]: { ...template, id: 'template-2', name: 'Autumn Market template' } });
  await within(panel).findByRole('option', { name: /Monthly Market/ });
  const title = screen.getByDisplayValue(event.title);
  await userEvent.clear(title);
  await userEvent.type(title, 'Autumn Market');
  await userEvent.click(within(panel).getByRole('button', { name: 'Save as template' }));
  expect(await screen.findByText('Saved Autumn Market template as a template')).toBeTruthy();
  expect(within(panel).getByRole('option', { name: /Autumn Market template/ })).toBeTruthy();
  expect(within(panel).getByLabelText('Template')).toHaveProperty('value', 'template-1');
  expect(server.sent(save)).toEqual([expect.objectContaining({ name: 'Autumn Market template', title: 'Autumn Market' })]);
});

it('only saves templates once the event is published', async () => {
  const { server, panel } = await openPanel({}, publishedEvent);
  expect(within(panel).getByRole('button', { name: 'Save as template' })).toBeTruthy();
  expect(within(panel).queryByLabelText('Template')).toBeNull();
  expect(server.sent(read)).toEqual([]);
});

it('drops the templates when a change shows that access was lost', async () => {
  const { server, panel } = await openPanel({ [apply]: refuse(403, 'forbidden') });
  await waitFor(() => expect(within(panel).getByRole('button', { name: 'Apply template' })).toHaveProperty('disabled', false));
  server.routes[read] = refuse(403, 'forbidden');
  await userEvent.click(within(panel).getByRole('button', { name: 'Apply template' }));
  await waitFor(() => expect(screen.queryByText('Private template tools')).toBeNull());
});
