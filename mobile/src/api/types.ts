import type { EventDTO, EventRoleApplicationDTO } from './api-types.gen';

export type * from './api-types.gen';

export type PricingMode = EventDTO['pricingMode'];
export type EventStatus = EventDTO['status'];
export type EventRoleApplicationStatus = EventRoleApplicationDTO['status'];
