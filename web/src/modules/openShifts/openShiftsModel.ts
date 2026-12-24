import type { ParticipantOpenShiftDTO } from '../../domain';
import { formatShowTime } from '../showTime/showTime';

export type OpenShiftAction = 'claim' | 'full' | 'release' | 'contact-organizer' | 'organizer-managed';

/** The one action a participant can take on a shift right now. */
export function openShiftAction(shift: ParticipantOpenShiftDTO): OpenShiftAction {
	if (shift.claimed && shift.organizerManaged) return 'organizer-managed';
	if (shift.claimed) return shift.canRelease ? 'release' : 'contact-organizer';
	return shift.remainingPlaces > 0 ? 'claim' : 'full';
}

export function remainingPlacesLabel(count: number) {
	if (count <= 0) return 'No places left';
	return count === 1 ? '1 place left' : `${count} places left`;
}

export function replaceOpenShift(shifts: ParticipantOpenShiftDTO[] | null, updated: ParticipantOpenShiftDTO) {
	if (!shifts) return shifts;
	return shifts.map((shift) => (shift.staffingItemId === updated.staffingItemId ? updated : shift));
}

export function formatShiftTime(value: string | null | undefined, timeZone: string | null) {
	return value ? formatShowTime(value, timeZone) : 'Time to be confirmed';
}
