-- Give a published event an address people can read, such as "night-market".
-- The event's ID keeps working in every public link (see publicEventMatch).
-- A title with no Latin letters or digits, or one that looks like an ID, keeps
-- the ID as its address, so an address can never be mistaken for another
-- event's ID. When the address is taken, the start of the event's ID is added.
create or replace function event_public_slug(event_id uuid, title text) returns text
language plpgsql volatile as $$
declare
  slug text;
begin
  slug := lower(regexp_replace(normalize(title, NFKD), '[\u0300-\u036f''’]', '', 'g'));
  slug := trim(both '-' from regexp_replace(slug, '[^a-z0-9]+', '-', 'g'));
  if length(slug) > 60 then
    slug := regexp_replace(left(slug, 61), '-[^-]*$', '');
    slug := left(slug, 60);
  end if;
  if slug = '' or slug ~ '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$' then
    return event_id::text;
  end if;
  -- Two events with the same title can be published at the same moment.
  perform pg_advisory_xact_lock(hashtext('event_public_slug:' || slug));
  if exists (select 1 from events e where e.public_slug = slug and e.id <> event_id) then
    slug := slug || '-' || left(event_id::text, 8);
  end if;
  return slug;
end
$$;

-- One statement per event: each must see the addresses given before it.
do $$
declare
  published record;
begin
  for published in
    select id, title from events
    where status = 'published' and public_slug = id::text
    order by published_at, id
  loop
    update events set public_slug = event_public_slug(published.id, published.title) where id = published.id;
  end loop;
end
$$;
