-- #227: guests read the refund policy before they pay. The first rules are the same for
-- every event (refund_policy.go); refund_note is what the organizer adds. A paid ticket
-- keeps the text its guest was shown, whatever the organizer or a later release changes.
-- Tickets sold before this have none.
alter table events add column refund_note text not null default ''
  constraint events_refund_note_check check (char_length(refund_note) <= 500);
alter table tickets add column refund_policy text not null default '';
