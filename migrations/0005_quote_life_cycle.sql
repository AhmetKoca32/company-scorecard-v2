-- The quote life cycle (spec 0007): six states, noted revisions, and an append-only record of every change.

alter table quotes drop constraint quotes_status_check;
alter table quotes add constraint quotes_status_check
  check (status in ('draft', 'sent', 'revising', 'won', 'lost', 'abandoned'));
-- One more with every change. A user acts on the version the screen showed; a change of another version
-- is refused, so two people cannot both change the same state.
alter table quotes add column version integer not null default 0 check (version >= 0);

-- Whoever updates, the owner included: a concluded quote stays as it is, and every change counts.
create function quotes_guard_change() returns trigger language plpgsql as $$
begin
  if old.status in ('won', 'lost', 'abandoned') then
    raise exception 'a concluded quote cannot change';
  end if;
  if new.version <> old.version + 1 then
    raise exception 'a change of a quote raises its version by one';
  end if;
  return new;
end;
$$;
create trigger quotes_guard_change before update on quotes
  for each row execute function quotes_guard_change();

-- R0 has no note, every later revision has one. "is not null" is written out: a check that comes to
-- NULL accepts the row.
alter table quote_revisions add column note text;
alter table quote_revisions add constraint quote_revisions_note_check
  check ((rev = 0 and note is null) or (rev > 0 and note is not null and char_length(note) between 1 and 500));

-- One row for every marking, revision and conclusion: what quotes.version counted. Append-only (I-2).
create table quote_changes (
  organization_id uuid not null references organizations (id),
  quote_id uuid not null,
  version integer not null check (version >= 1),
  -- A conclusion is named by its outcome.
  operation text not null check (operation in ('send', 'revise', 'won', 'lost', 'abandoned')),
  from_status text not null check (from_status in ('draft', 'sent', 'revising')),
  to_status text not null check (to_status in ('draft', 'sent', 'revising', 'won', 'lost', 'abandoned')),
  -- The revision in force after the change.
  rev integer not null check (rev >= 0),
  reason text check (reason is null or reason in ('price', 'competitor', 'timing', 'other')),
  note text check (note is null or char_length(note) between 1 and 500),
  actor_id uuid not null,
  request_key uuid not null,
  created_at timestamptz not null,
  primary key (quote_id, version),
  constraint quote_changes_request_unique unique (quote_id, actor_id, request_key),
  constraint quote_changes_quote_fk foreign key (organization_id, quote_id) references quotes (organization_id, id),
  constraint quote_changes_actor_fk foreign key (organization_id, actor_id) references users (organization_id, id),
  constraint quote_changes_outcome_check check
    ((operation in ('won', 'lost', 'abandoned') and to_status = operation) or
     (operation in ('send', 'revise') and to_status in ('draft', 'sent', 'revising') and note is null)),
  constraint quote_changes_lost_needs_reason check ((operation = 'lost') = (reason is not null)),
  constraint quote_changes_other_needs_note check (reason is null or reason <> 'other' or note is not null)
);
create index quote_changes_concluded on quote_changes (organization_id, created_at)
  where operation in ('won', 'lost', 'abandoned');

create function quote_changes_append_only() returns trigger language plpgsql as $$
begin
  raise exception 'quote_changes is append-only';
end;
$$;
create trigger quote_changes_no_change before update or delete on quote_changes
  for each row execute function quote_changes_append_only();
create trigger quote_changes_no_truncate before truncate on quote_changes
  for each statement execute function quote_changes_append_only();

alter table quote_changes enable row level security;
create policy quote_changes_tenant on quote_changes
  using (organization_id = public.app_tenant_id()) with check (organization_id = public.app_tenant_id());

grant select, insert on quote_changes to scorecard_app;
grant update (status, version) on quotes to scorecard_app;
