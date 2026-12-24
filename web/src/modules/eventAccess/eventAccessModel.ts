import type { AccessInformationRevisionDTO, EventAccessTopic } from '../../domain';
import { readInputValue } from '../showTime/showTime';

export const accessTopics: Array<{ topic: EventAccessTopic; label: string }> = [
  { topic: 'entry', label: 'Step-free entry' }, { topic: 'bathrooms', label: 'Step-free bathrooms' },
  { topic: 'seating', label: 'Seating' }, { topic: 'sensory', label: 'Sensory conditions' },
  { topic: 'transit', label: 'Transit' }, { topic: 'contact', label: 'Access contact' },
];
export const accessValueLabels = { unknown: 'Unknown', yes: 'Yes', no: 'No', available: 'Available', limited: 'Limited', not_available: 'Not available', known: 'Information recorded' };
export const accessSourceLabels = { unknown: 'No source recorded', organizer_assertion: 'Organizer assertion', event_observation: 'Event-specific observation', venue_observation: 'Venue observation', external_reference: 'External reference' };
export function accessValues(topic: EventAccessTopic): Array<AccessInformationRevisionDTO['value']> {
  return topic === 'entry' || topic === 'bathrooms' ? ['unknown', 'yes', 'no'] : topic === 'seating' ? ['unknown', 'available', 'limited', 'not_available'] : ['unknown', 'known'];
}
/** The time in a review field. A review has no place of its own, so people type the time where they are. */
export function accessTimestamp(value: string, saved?: string): string | null {
  return value ? readInputValue(value, saved, undefined) : null;
}
export function accessExpiry(entry: AccessInformationRevisionDTO, now: number) {
  return Boolean(entry.expiresAt && Date.parse(entry.expiresAt) <= now);
}
export function unknownAccessEntry(topic: EventAccessTopic, scope: 'event' | 'venue' = 'event'): AccessInformationRevisionDTO {
  return { evaluatedAt: '', topic, scope, revision: 0, value: 'unknown', effectiveValue: 'unknown', needsReview: true, details: '', sourceKind: 'unknown', sourceReference: '', correctionReason: '' };
}
export type AccessRetry = { payload: string; key: string };
export function nextAccessRetry(current: AccessRetry | null, payload: string, createKey: () => string): AccessRetry {
  return current?.payload === payload ? current : { payload, key: createKey() };
}
