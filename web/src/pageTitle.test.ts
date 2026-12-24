import { expect, it } from 'vitest';
import { pageTitle } from './pageTitle';

it.each([
  ['/', 'Workspace'],
  ['/workspace', 'Workspace'],
  ['/workspace/workspace-1/members', 'Members'],
  ['/workspace/workspace-1/announcements', 'Announcements'],
  ['/workspace/workspace-1/announcement-channels', 'Announcement channels'],
  ['/workspace/workspace-1/places/place-1/access-info', 'Access information'],
  ['/events/new', 'New event'],
  ['/events/event-1', 'Event'],
  ['/events/event-1/access-info', 'Access information'],
  ['/events/event-1/door-links', 'Volunteer door links'],
  ['/door/event-1', 'Door'],
  ['/door-link/event-1', 'Door'],
  ['/e/night-market', null],
  ['/login', null],
])('names %s', (path, title) => {
  expect(pageTitle(path)).toBe(title);
});
