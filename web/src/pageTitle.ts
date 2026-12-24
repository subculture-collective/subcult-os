import { useEffect } from 'react';

// Sign-in and the public pages of an event set their own titles.
const titles: [RegExp, string | null][] = [
  [/^\/(login|signup|auth|e\/.*|public\/events\/.*|design-system)$/, null],
  [/^\/verify-email$/, 'Verify your email'],
  [/^\/recover$/, 'Recover your account'],
  [/^\/recover-password$/, 'Choose a new password'],
  [/^\/consent\/confirm$/, 'Confirm announcement emails'],
  [/^\/consent\/withdraw$/, 'Unsubscribe from announcements'],
  [/^\/discover$/, 'Public discovery'],
  [/^\/participant$/, 'Your event work'],
  [/^\/poll\//, 'Availability poll'],
  [/^\/tickets\//, 'Your ticket'],
  [/^\/door(-link)?(\/|$)/, 'Door'],
  [/^\/invite\//, 'Invitation'],
  [/^\/events\/new$/, 'New event'],
  [/^\/events\/.*\/input-list$/, 'Input list'],
  [/^\/events\/.*\/door-links$/, 'Volunteer door links'],
  [/^\/events\/.*\/public-archive$/, 'Public archive'],
  [/\/access-info$/, 'Access information'],
  [/^\/events\//, 'Event'],
  [/^\/workspace\/.*\/members$/, 'Members'],
  [/^\/workspace\/.*\/announcements$/, 'Announcements'],
  [/^\/workspace\/.*\/announcement-channels$/, 'Announcement channels'],
  [/^\/workspace\/.*\/venue-access$/, 'Venue access information'],
  [/^\/workspace\/.*\/cultural-imports$/, 'Import occurrences'],
  [/^\/workspace\/.*\/lifecycle-intents$/, 'Lifecycle worklist'],
];

export function pageTitle(pathname: string) {
  const found = titles.find(([path]) => path.test(pathname));
  return found ? found[1] : 'Workspace';
}

/** Names the browser tab. A page that shows one thing passes its name once it has loaded. */
export function usePageTitle(title: string | null | undefined) {
  useEffect(() => {
    if (title) document.title = `${title} | Subcult OS`;
  }, [title]);
}
