/** The IANA zone of the event. Events from before it was stored have none. */
type TimeZone = string | null | undefined;

const day = 24 * 60 * 60 * 1000;

/** The zone of this phone, or nothing when the phone does not say. */
export function phoneTimeZone() {
	return Intl.DateTimeFormat().resolvedOptions().timeZone || '';
}

function format(value: string, timeZone: TimeZone, options: Intl.DateTimeFormatOptions) {
	const date = new Date(value);
	if (Number.isNaN(date.getTime())) return value;
	try {
		return new Intl.DateTimeFormat([], { ...options, timeZone: timeZone || undefined }).format(date);
	} catch {
		// This phone does not know the zone. The text names the zone that it uses instead.
		return new Intl.DateTimeFormat([], options).format(date);
	}
}

/** When a show is, in its own zone, which the text names. */
export function formatShowTime(value: string, timeZone: TimeZone) {
	return format(value, timeZone, { year: 'numeric', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit', timeZoneName: 'short' });
}

export function formatShowDay(value: string, timeZone: TimeZone) {
	return format(value, timeZone, { month: 'short', day: 'numeric' });
}

/** The time of day in the zone of the show, which the text names. */
export function formatShowHour(value: string, timeZone: TimeZone) {
	return Number.isNaN(Date.parse(value)) ? '' : format(value, timeZone, { hour: 'numeric', minute: '2-digit', timeZoneName: 'short' });
}

/** The time of day in the zone of the show, for a list under a text that names the zone. */
export function formatShowClock(value: string, timeZone: TimeZone) {
	return format(value, timeZone, { hour: 'numeric', minute: '2-digit' });
}

/**
 * What the clocks in the zone say, to the minute, as the time in UTC that reads the same.
 * It reads the text, because formatToParts is not in the JavaScript engine of every phone.
 */
function clockTime(instant: number, timeZone: TimeZone) {
	const text = new Intl.DateTimeFormat('en-US', {
		timeZone: timeZone || undefined, year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric',
	}).format(instant);
	const [, month, date, year, hour, minute, half] = text.match(/^(\d+)\/(\d+)\/(\d+),?\s+(\d+):(\d+)\s*([AP]M)?$/) ?? [];
	return Date.UTC(Number(year), Number(month) - 1, Number(date), half ? (Number(hour) % 12) + (half === 'PM' ? 12 : 0) : Number(hour) % 24, Number(minute));
}

/** The text of a date and time field that shows this instant in the zone. */
export function toInputValue(value: string, timeZone: TimeZone) {
	const instant = Date.parse(value);
	return Number.isNaN(instant) ? '' : new Date(clockTime(instant, timeZone)).toISOString().slice(0, 16).replace('T', ' ');
}

/**
 * The instant that was typed in a date and time field for the zone, or null for one that does
 * not exist. A time that the clocks pass twice is the first one.
 */
export function fromInputValue(value: string, timeZone: TimeZone) {
	const typed = Date.parse(`${value.trim().replace(' ', 'T')}Z`);
	if (Number.isNaN(typed)) return null;
	// Clocks change at most once in these two days, so the zone is either still or already at its offset.
	for (const near of [typed - day, typed + day]) {
		const instant = typed - (clockTime(near, timeZone) - near);
		if (clockTime(instant, timeZone) === typed) return new Date(instant).toISOString();
	}
	return null;
}
