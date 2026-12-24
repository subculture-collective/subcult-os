// @vitest-environment jsdom
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import type { EventDTO, WorkspaceRole } from '../domain';
import { refuse, renderAt } from '../test/dom';
import { closedEvent, eventEditorApi, publishedEvent } from '../test/eventEditorApi';
import { EventEditorView } from '../views/EventEditorView';

const upload = 'POST /api/events/event-1/image';
const edit = 'PATCH /api/events/event-1';
const bare: EventDTO = { ...publishedEvent, canUploadImage: true };
const shown: EventDTO = { ...bare, imageUrl: 'https://media.example/a.png' };
const flyer = new File(['a flyer'], 'flyer.png', { type: 'image/png' });

function open(replies: Record<string, unknown> = {}, viewer: WorkspaceRole = 'owner', event = bare) {
  const server = eventEditorApi(event, viewer, replies);
  renderAt('/events/event-1', <EventEditorView eventId="event-1" />);
  return server;
}

it('uploads, replaces and removes the picture', async () => {
  const server = open({ [upload]: shown, [edit]: bare });
  await userEvent.upload(await screen.findByLabelText('Choose a picture'), flyer);
  expect(await screen.findByText('The picture is saved')).toBeTruthy();
  expect(server.sent(upload)).toHaveLength(1);
  expect(screen.getByAltText('The picture of this show').getAttribute('src')).toBe(shown.imageUrl);
  expect(screen.getByLabelText('Replace picture')).toBeTruthy();
  await userEvent.click(screen.getByRole('button', { name: 'Remove picture' }));
  expect(await screen.findByText('The picture is removed')).toBeTruthy();
  expect(server.sent(edit)).toEqual([{ imageUrl: '' }]);
  expect(screen.queryByAltText('The picture of this show')).toBeNull();
});

it('says why a file was refused', async () => {
  open({ [upload]: refuse(400, 'The picture must be a JPEG, PNG, WebP or GIF file.') });
  await userEvent.upload(await screen.findByLabelText('Choose a picture'), flyer);
  expect(await screen.findByText('The picture must be a JPEG, PNG, WebP or GIF file.')).toBeTruthy();
});

it.each<[string, WorkspaceRole, EventDTO]>([
  ['this server stores no pictures', 'owner', { ...bare, canUploadImage: false }],
  ['the event is closed', 'owner', { ...closedEvent, canUploadImage: true }],
  ['the member does not edit events', 'crew', bare],
])('offers nothing when %s', async (_why, viewer, event) => {
  open({}, viewer, event);
  await screen.findByRole('heading', { level: 1 });
  expect(screen.queryByRole('heading', { name: 'Picture' })).toBeNull();
});
