-- #275: set while the person who runs the site keeps a workspace blocked. The workspace
-- reads the reason.
alter table workspaces add column blocked_reason text check (blocked_reason = btrim(blocked_reason) and char_length(blocked_reason) between 1 and 500);
