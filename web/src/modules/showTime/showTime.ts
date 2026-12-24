/** The IANA zone of the event. Events from before it was stored have none. */
type TimeZone = string | null | undefined;

const day = 24 * 60 * 60 * 1000;

/** Where the times of an event without a zone are shown and typed. */
export function viewerTimeZone() {
  return Intl.DateTimeFormat().resolvedOptions().timeZone;
}

/** The zones to choose from. The browser's list leaves out UTC. */
export function timeZones() {
  return [...(Intl.supportedValuesOf?.('timeZone') ?? []), 'UTC'];
}

/** Goes with the date and time fields of a form that reads them in the zone. */
export function typedTimesNote(timeZone: TimeZone) {
  return `Times are in ${timeZone ? "the show's time zone" : "this browser's time zone"}, ${(timeZone || viewerTimeZone()).replaceAll('_', ' ')}.`;
}

function format(value: string, timeZone: TimeZone, options: Intl.DateTimeFormatOptions) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  const inFull: Intl.DateTimeFormatOptions = { year: 'numeric', day: 'numeric', hour: 'numeric', minute: '2-digit', timeZoneName: 'short', ...options };
  try {
    return new Intl.DateTimeFormat([], { ...inFull, timeZone: timeZone || undefined }).format(date);
  } catch {
    // This browser does not know the zone. The text names the zone that it uses instead.
    return new Intl.DateTimeFormat([], inFull).format(date);
  }
}

/** When a show is, in its own zone, which the text names. */
export function formatShowTime(value: string, timeZone: TimeZone) {
  return format(value, timeZone, { month: 'short' });
}

export function formatShowTimeInFull(value: string, timeZone: TimeZone) {
  return format(value, timeZone, { weekday: 'long', month: 'long' });
}

/** When a show ends. Within a day of the start, the time alone says it. */
export function formatShowEnd(show: { startsAt: string; endsAt: string; timeZone?: TimeZone }) {
  const sameNight = Date.parse(show.endsAt) - Date.parse(show.startsAt) < day;
  return format(show.endsAt, show.timeZone, sameNight ? { year: undefined, day: undefined } : { month: 'short' });
}

/** Where a show is in time. One without an end is over half a day after its start. */
export function showPhase(show: { startsAt: string; endsAt?: string | null }, now = Date.now()) {
  if (now < Date.parse(show.startsAt)) return 'before';
  return now < (show.endsAt ? Date.parse(show.endsAt) : Date.parse(show.startsAt) + day / 2) ? 'on' : 'over';
}

/** What the clocks in the zone say, to the minute, as the time in UTC that reads the same. */
function clockTime(instant: number, timeZone: TimeZone) {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone: timeZone || undefined, hourCycle: 'h23', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric',
  }).formatToParts(instant);
  const [year, month, date, hour, minute] = ['year', 'month', 'day', 'hour', 'minute'].map((type) => Number(parts.find((part) => part.type === type)?.value));
  return Date.UTC(year, month - 1, date, hour, minute);
}

/** The value of a date and time field that shows this instant in the zone. */
export function toInputValue(value: string, timeZone: TimeZone) {
  const instant = Date.parse(value);
  return Number.isNaN(instant) ? '' : new Date(clockTime(instant, timeZone)).toISOString().slice(0, 16);
}

/**
 * The instant that was typed in a date and time field for the zone. A time that the clocks
 * pass twice is the first one, and one that they skip is refused.
 */
export function fromInputValue(value: string, timeZone: TimeZone) {
  const typed = Date.parse(`${value}Z`);
  if (Number.isNaN(typed)) throw new Error('Choose a valid local date and time.');
  // Clocks change at most once in these two days, so the zone is either still or already at its offset.
  for (const near of [typed - day, typed + day]) {
    const instant = typed - (clockTime(near, timeZone) - near);
    if (clockTime(instant, timeZone) === typed) return new Date(instant).toISOString();
  }
  throw new Error('This local time does not exist because the clock changes. Choose another time.');
}

/** The instant in a date and time field. The field holds no seconds, so one that was not changed keeps the saved time. */
export function readInputValue(value: string, saved: string | null | undefined, timeZone: TimeZone) {
  return saved && value === toInputValue(saved, timeZone) ? saved : fromInputValue(value, timeZone);
}

/** The end, as the value of a field, that keeps a show as long as it was saved when it gets this start. */
export function sameLengthEnd({ startsAt, endsAt }: { startsAt: string; endsAt?: string | null }, start: string, timeZone: TimeZone) {
  if (!endsAt) return '';
  try {
    const moved = Date.parse(readInputValue(start, startsAt, timeZone)) + Date.parse(endsAt) - Date.parse(startsAt);
    return toInputValue(new Date(moved).toISOString(), timeZone);
  } catch {
    return toInputValue(endsAt, timeZone);
  }
}

/** The calendar file of a show. A phone offers to add it when somebody opens this address. */
export function showCalendarPath(eventId: string) {
  return `/api/public/events/${encodeURIComponent(eventId)}/calendar.ics`;
}
