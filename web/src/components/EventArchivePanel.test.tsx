// @vitest-environment jsdom
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import { heldReply, refuse, renderAt } from '../test/dom';
import { archive, closedEvent, event, eventEditorApi } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

// These run the panel on the event page, which shows its messages.
const read = 'GET /api/events/event-1/archive';
const addNote = 'POST /api/events/event-1/archive/notes';
const seed = 'POST /api/events/event-1/archive/seed-draft';
const noteLabel = 'Write a note for the next closeout';

function open(replies: Record<string, unknown> = {}) {
  const server = eventEditorApi(closedEvent, 'owner', replies);
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  return server;
}

async function openArchive(replies: Record<string, unknown> = {}) {
  const server = open(replies);
  const panel = (await screen.findByText('Move doors earlier.')).closest('section')!;
  await within(panel).findByLabelText(noteLabel);
  return { server, panel };
}

it('says it is loading, then shows the lessons', async () => {
  const reply = heldReply();
  open({ [read]: reply.reply });
  expect(await screen.findByText('Loading private archive…')).toBeTruthy();
  reply.send(archive);
  expect(await screen.findByText('Move doors earlier.')).toBeTruthy();
});

it('adds a lesson and clears the field', async () => {
  const lesson = { ...archive.notes[0], id: 'note-2', body: 'Bring more floats.' };
  const { server, panel } = await openArchive({ [addNote]: { ...archive, noteCount: 2, notes: [...archive.notes, lesson] } });
  await userEvent.type(within(panel).getByLabelText(noteLabel), ' Bring more floats. ');
  await userEvent.click(within(panel).getByRole('button', { name: 'Add lesson' }));
  expect(await within(panel).findByText('2 notes')).toBeTruthy();
  expect(within(panel).getByLabelText(noteLabel)).toHaveProperty('value', '');
  expect(server.sent(addNote)).toEqual([{ body: 'Bring more floats.' }]);
});

it('keeps the lesson after a failed save', async () => {
  const { panel } = await openArchive({ [addNote]: refuse(500, 'could not add note') });
  await userEvent.type(within(panel).getByLabelText(noteLabel), 'Bring more floats.');
  await userEvent.click(within(panel).getByRole('button', { name: 'Add lesson' }));
  expect(await screen.findByText('could not add note')).toBeTruthy();
  expect(within(panel).getByLabelText(noteLabel)).toHaveProperty('value', 'Bring more floats.');
});

it('links the next draft once it is seeded', async () => {
  const { panel } = await openArchive({ [seed]: { ...event, id: 'event-2', title: 'Next Market' } });
  await userEvent.click(within(panel).getByRole('button', { name: 'Seed next draft' }));
  expect(await screen.findByText('Seeded next draft: Next Market')).toBeTruthy();
  expect(within(panel).getByRole('link', { name: 'Open seeded draft' }).getAttribute('href')).toBe('/events/event-2?workspaceId=workspace-1');
});

it('drops the archive when a change shows that access was lost', async () => {
  const { server, panel } = await openArchive({ [seed]: refuse(403, 'forbidden') });
  server.routes[read] = refuse(403, 'forbidden');
  await userEvent.click(within(panel).getByRole('button', { name: 'Seed next draft' }));
  await waitFor(() => expect(screen.queryByText('Private archive')).toBeNull());
  expect(screen.queryByText('Move doors earlier.')).toBeNull();
});
