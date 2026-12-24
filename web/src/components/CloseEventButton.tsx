import { useState } from 'react';
import type { EventDTO } from '../domain';
import { isCancelledEvent } from '../modules/eventLifecycle/eventLifecycle';
import { formatShowTime } from '../modules/showTime/showTime';
import { ConfirmAction } from '../ui/ConfirmAction';

function Question({ event }: { event: EventDTO }) {
  // The page can be open for hours, so the time is read when the question appears.
  const [now] = useState(() => Date.now());
  const paid = event.pricingMode !== 'free';
  if (isCancelledEvent(event.status)) {
    return <p>Close {event.title}? Its report keeps the numbers from now{paid ? ', so refund your guests first' : ''}. You cannot undo this.</p>;
  }
  return (
    <>
      {now < Date.parse(event.startsAt) ? (
        <p className="text-status-warning">This show has not started. It starts {formatShowTime(event.startsAt, event.timeZone)}. If it does not go on, postpone or cancel it instead.</p>
      ) : event.endsAt && now < Date.parse(event.endsAt) ? (
        <p className="text-status-warning">This show is not over. It ends {formatShowTime(event.endsAt, event.timeZone)}.</p>
      ) : null}
      <p>
        End the night for {event.title}? Ticket sales stop, the door admits nobody else, and the report keeps the numbers from now{paid ? ', even if you refund a guest later' : ''}. You cannot undo this.
      </p>
    </>
  );
}

/** Closes a published show, or a cancelled one, once its owner has confirmed it. */
export function CloseEventButton({ event, disabled, onClose }: { event: EventDTO; disabled: boolean; onClose: () => void }) {
  const cancelled = isCancelledEvent(event.status);
  return (
    <ConfirmAction
      action={cancelled ? 'Close the event' : 'End of night'} keep={cancelled ? 'Not yet' : 'Keep the show open'}
      opening={cancelled ? 'secondary' : 'primary'} className="door-action w-full justify-start"
      question={<Question event={event} />} disabled={disabled} onConfirm={onClose}
    />
  );
}
