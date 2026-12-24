import type { EventWritePayload } from '@/api/staff';
import type { EventDTO, PricingMode } from '@/api/types';
import { isDraftEvent } from '@/events/eventLifecycle';
import { fromInputValue, phoneTimeZone, toInputValue } from '@/modules/showTime/showTime';

export type EventEditImageAsset = {
	uri: string;
};

export type EventEditImagePickerResult<TAsset extends EventEditImageAsset = EventEditImageAsset> = {
	canceled: boolean;
	assets?: TAsset[] | null;
};

export type EventEditFormState = {
	title: string;
	startsAt: string;
	startsAtSource?: string;
	/** The saved end of a draft. The phone has no field for it, so it moves with the start. */
	endsAtSource?: string;
	/** Whether the open shifts go along when the start of a saved event moves. */
	moveShifts: boolean;
	/** Where the start is typed. Empty for an event without a zone, which uses the phone's. */
	timeZone: string;
	publicDescription: string;
	locationDisplay: string;
	imageUrl: string;
	ticketAllocation: string;
	pricingMode: PricingMode;
	ticketPriceDollars: string;
	ticketCurrency: string;
};

export type EventEditImageSelection<TAsset extends EventEditImageAsset = EventEditImageAsset> = {
	selectedImage: TAsset;
	imageUrl: string;
	notice: string;
};

export function createDefaultStartsAtInput() {
	const date = new Date(Date.now() + 7 * 24 * 60 * 60 * 1000);
	date.setMinutes(0, 0, 0);
	return toInputValue(date.toISOString(), null);
}

export function createEmptyEventEditForm(): EventEditFormState {
	return {
		title: '',
		startsAt: createDefaultStartsAtInput(),
		moveShifts: true,
		timeZone: phoneTimeZone(),
		publicDescription: '',
		locationDisplay: '',
		imageUrl: '',
		ticketAllocation: '50',
		pricingMode: 'free',
		ticketPriceDollars: '0.00',
		ticketCurrency: 'USD',
	};
}

export function createEventEditFormFromEvent(event: EventDTO): EventEditFormState {
	return {
		title: event.title,
		startsAt: toInputValue(event.startsAt, event.timeZone),
		startsAtSource: event.startsAt,
		endsAtSource: (isDraftEvent(event.status) && event.endsAt) || undefined,
		moveShifts: true,
		timeZone: event.timeZone ?? '',
		publicDescription: event.publicDescription,
		locationDisplay: event.locationDisplay,
		imageUrl: event.imageUrl ?? '',
		ticketAllocation: String(event.ticketAllocation),
		pricingMode: event.pricingMode,
		ticketPriceDollars: (event.ticketPriceCents / 100).toFixed(2),
		ticketCurrency: event.ticketCurrency || 'USD',
	};
}

// Phone keypads type the decimal mark of the phone's region, so 12,50 is 12.50.
// Anything else, such as 1,200, is refused instead of guessed.
function centsFromPrice(value: string): number | null {
	const match = value.trim().match(/^(\d*)(?:[.,](\d{0,2}))?$/);
	if (!match || !(match[1] || match[2])) return null;
	const cents = Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'));
	return Number.isSafeInteger(cents) ? cents : null;
}

function readStart(form: EventEditFormState) {
	const source = form.startsAtSource;
	const hydratedInput = source ? toInputValue(source, form.timeZone) : '';
	// Unchanged local minute text must not reselect a DST offset or truncate
	// the server's seconds/fractions during an unrelated edit.
	return source && hydratedInput && hydratedInput === form.startsAt ? source : fromInputValue(form.startsAt, form.timeZone);
}

/** By how many milliseconds saving the form moves the start of a saved event. */
export function startMovesBy(form: EventEditFormState): number {
	const startsAt = readStart(form);
	return (startsAt && form.startsAtSource && Date.parse(startsAt) - Date.parse(form.startsAtSource)) || 0;
}

export function buildEventEditPayload(form: EventEditFormState): EventWritePayload | null {
	const startsAt = readStart(form);
	const movesBy = startMovesBy(form);
	const ticketAllocation = Number.parseInt(form.ticketAllocation, 10);
	if (!startsAt || Number.isNaN(ticketAllocation)) return null;
	const ticketPriceCents = form.pricingMode === 'free' ? 0 : centsFromPrice(form.ticketPriceDollars || '0');
	if (ticketPriceCents === null) return null;
	return {
		title: form.title.trim(),
		startsAt,
		...(movesBy && form.endsAtSource ? { endsAt: new Date(Date.parse(form.endsAtSource) + movesBy).toISOString() } : {}),
		...(movesBy ? { moveShifts: form.moveShifts } : {}),
		...(form.timeZone ? { timeZone: form.timeZone } : {}),
		publicDescription: form.publicDescription.trim(),
		locationDisplay: form.locationDisplay.trim(),
		// The server takes a picture only as an upload. An empty address removes the one it has.
		...(form.imageUrl ? {} : { imageUrl: '' }),
		ticketAllocation,
		pricingMode: form.pricingMode,
		ticketPriceCents,
		ticketCurrency: form.ticketCurrency.trim().toUpperCase() || 'USD',
	};
}

export function requireEventEditPayload(form: EventEditFormState): EventWritePayload {
	const payload = buildEventEditPayload(form);
	if (!payload) throw new Error('Check the date, capacity, and price fields.');
	if (!payload.title || !payload.publicDescription || !payload.locationDisplay) throw new Error('Title, description, and location are required.');
	if (payload.ticketAllocation <= 0) throw new Error('Capacity must be greater than zero to publish.');
	return payload;
}

export function eventEditReadinessWarnings(form: EventEditFormState, event: EventDTO | null) {
	const warnings: string[] = [];
	const payload = buildEventEditPayload(form);
	if (!payload?.title) warnings.push('Add an event title.');
	if (!payload?.startsAt) warnings.push('Use a valid start date/time.');
	if (!payload?.locationDisplay) warnings.push('Add a public location.');
	if (!payload?.publicDescription) warnings.push('Add an attendee-facing description.');
	if (!payload || payload.ticketAllocation <= 0) warnings.push('Set ticket capacity greater than zero.');
	if (payload?.pricingMode === 'fixed' && payload.ticketPriceCents <= 0) warnings.push('Set a paid ticket price greater than zero.');
	if (!form.imageUrl.trim() && !event?.imageUrl) warnings.push('Add a hero image for the public page.');
	return warnings;
}

export function eventEditPreviewText(form: EventEditFormState) {
	const payload = buildEventEditPayload(form);
	return payload ? `${payload.ticketAllocation} tickets · ${payload.pricingMode === 'free' ? 'Free' : `$${(payload.ticketPriceCents / 100).toFixed(2)}`} · ${payload.ticketCurrency}` : 'Complete ticket fields to preview.';
}

export function eventEditPublishHintTitle(warnings: string[]) {
	return warnings.length === 0 ? 'Ready to publish' : 'Before publishing';
}

export function eventEditPublishHintBody(warnings: string[]) {
	return warnings.length === 0 ? ['This event has the fields the rehearsal needs.'] : warnings.map((warning) => `• ${warning}`);
}

export function isEventEditSaveDisabled(saving: boolean, publishing: boolean) {
	return saving || publishing;
}

export function isEventEditPublishDisabled(editing: boolean, canPublish: boolean, saving: boolean, publishing: boolean) {
	return saving || publishing || (editing && !canPublish);
}

export function eventEditSaveButtonLabel(saving: boolean) {
	return saving ? 'Saving…' : 'Save draft';
}

export function eventEditPublishButtonLabel(editing: boolean, canPublish: boolean, publishing: boolean) {
	return publishing ? 'Publishing…' : canPublish || !editing ? 'Save & publish' : 'Published';
}

export function eventEditImageSelectionFromResult<TAsset extends EventEditImageAsset>(result: EventEditImagePickerResult<TAsset>): EventEditImageSelection<TAsset> | null {
	const selectedImage = result.assets?.[0];
	if (result.canceled || !selectedImage) return null;
	return {
		selectedImage,
		imageUrl: selectedImage.uri,
		notice: 'Image selected. Save the event to upload it.',
	};
}
