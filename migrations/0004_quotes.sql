-- Customers and quotes (spec 0005). Every table carries organization_id and its own policy.
--
-- Foreign keys between tenant tables are composite on purpose: PostgreSQL checks a foreign key
-- without row-level security, so a key on the id alone would accept another organization's row.

alter table users add constraint users_org_id_key unique (organization_id, id);

create table customers (
  id uuid primary key,
  organization_id uuid not null references organizations (id),
  title text not null check (char_length(title) between 1 and 200),
  -- SHA-256 of the folded title (quotes/infra/titlekey.go): a fixed size, whatever the title holds.
  title_key bytea not null check (octet_length(title_key) = 32),
  contact_name text not null check (char_length(contact_name) <= 200),
  email text not null check (char_length(email) <= 254),
  phone text not null check (char_length(phone) <= 50),
  tags text[] not null check (cardinality(tags) <= 10),
  created_by uuid not null,
  request_key uuid not null,
  created_at timestamptz not null,
  constraint customers_org_id_key unique (organization_id, id),
  constraint customers_title_unique unique (organization_id, title_key),
  constraint customers_request_unique unique (organization_id, created_by, request_key),
  constraint customers_created_by_fk foreign key (organization_id, created_by) references users (organization_id, id)
);

create table quotes (
  id uuid primary key,
  organization_id uuid not null references organizations (id),
  customer_id uuid not null,
  title text not null check (char_length(title) between 1 and 200),
  -- The visible id is TKF-<year>-<seq>, both on the organization's calendar.
  year integer not null check (year between 2000 and 9999),
  seq integer not null check (seq >= 1),
  -- The quote life cycle adds the other states with its own migration.
  status text not null check (status in ('draft')),
  responsible_id uuid not null,
  created_by uuid not null,
  request_key uuid not null,
  created_at timestamptz not null,
  constraint quotes_org_id_key unique (organization_id, id),
  constraint quotes_number_unique unique (organization_id, year, seq),
  constraint quotes_request_unique unique (organization_id, created_by, request_key),
  constraint quotes_customer_fk foreign key (organization_id, customer_id) references customers (organization_id, id),
  constraint quotes_created_by_fk foreign key (organization_id, created_by) references users (organization_id, id),
  constraint quotes_responsible_fk foreign key (organization_id, responsible_id) references users (organization_id, id)
);

-- The revision chain R0, R1, ...; the last one is in force (docs/domain.md BR-2). Append-only (I-2).
create table quote_revisions (
  organization_id uuid not null references organizations (id),
  quote_id uuid not null,
  rev integer not null check (rev >= 0),
  amount_kurus bigint not null check (amount_kurus between 100 and 99999999900 and amount_kurus % 100 = 0),
  valid_until date not null,
  created_by uuid not null,
  created_at timestamptz not null,
  primary key (quote_id, rev),
  constraint quote_revisions_quote_fk foreign key (organization_id, quote_id) references quotes (organization_id, id),
  constraint quote_revisions_created_by_fk foreign key (organization_id, created_by) references users (organization_id, id)
);

create function quote_revisions_append_only() returns trigger language plpgsql as $$
begin
  raise exception 'quote_revisions is append-only';
end;
$$;
create trigger quote_revisions_no_change before update or delete on quote_revisions
  for each row execute function quote_revisions_append_only();
create trigger quote_revisions_no_truncate before truncate on quote_revisions
  for each statement execute function quote_revisions_append_only();

-- The last number given in a year. Its row lock puts concurrent openings in line.
create table quote_counters (
  organization_id uuid not null references organizations (id),
  year integer not null,
  last_seq integer not null check (last_seq >= 1),
  primary key (organization_id, year)
);

alter table customers enable row level security;
create policy customers_tenant on customers
  using (organization_id = public.app_tenant_id()) with check (organization_id = public.app_tenant_id());
alter table quotes enable row level security;
create policy quotes_tenant on quotes
  using (organization_id = public.app_tenant_id()) with check (organization_id = public.app_tenant_id());
alter table quote_revisions enable row level security;
create policy quote_revisions_tenant on quote_revisions
  using (organization_id = public.app_tenant_id()) with check (organization_id = public.app_tenant_id());
alter table quote_counters enable row level security;
create policy quote_counters_tenant on quote_counters
  using (organization_id = public.app_tenant_id()) with check (organization_id = public.app_tenant_id());

grant select, insert on customers, quotes, quote_revisions to scorecard_app;
grant select, insert, update on quote_counters to scorecard_app;
