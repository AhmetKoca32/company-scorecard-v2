-- Scorecard header (spec 0004): the organization's time zone, and organizations readable by the
-- runtime role inside its own tenant only (docs/decisions/0005, which amends 0004 on this table).

-- IANA name; empty means the default (Europe/Istanbul), and so does a name the service cannot load.
alter table organizations
  add column timezone text check (char_length(timezone) between 1 and 64);

alter table organizations enable row level security;
create policy organizations_tenant on organizations
  for select using (id = public.app_tenant_id());

-- Column by column on purpose: a column added later is not readable until a migration grants it.
grant select (id, name, timezone) on organizations to scorecard_app;
