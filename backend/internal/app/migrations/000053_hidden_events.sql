-- #262: set while the person who runs the site keeps the event's public page hidden. The
-- workspace reads the reason on the event page.
alter table events add column hidden_reason text check (hidden_reason = btrim(hidden_reason) and char_length(hidden_reason) between 1 and 500);
