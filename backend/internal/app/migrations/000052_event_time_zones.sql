-- #256: the IANA time zone of the place where the show happens, so that everyone reads its
-- times there. Events from before this have none, and theirs is not guessed.
alter table events add column time_zone text check (char_length(time_zone) between 1 and 64);
