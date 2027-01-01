-- Jobs and their revenue plan (spec 0010), and the undoing of a win.

-- 1. Undoing a win: the only way out of a conclusion, from won back to sent.

create or replace function quotes_guard_change() returns trigger language plpgsql as $$
begin
  -- A win can be undone, and nothing else of the row changes with it.
  if old.status in ('won', 'lost', 'abandoned') and not (old.status = 'won' and new.status = 'sent'
      and to_jsonb(new) - array['status', 'version'] = to_jsonb(old) - array['status', 'version']) then
    raise exception 'a concluded quote cannot change';
  end if;
  if new.version <> old.version + 1 then
    raise exception 'a change of a quote raises its version by one';
  end if;
  return new;
end;
$$;

alter table quote_changes drop constraint quote_changes_operation_check;
alter table quote_changes add constraint quote_changes_operation_check
  check (operation in ('send', 'revise', 'won', 'lost', 'abandoned', 'undo'));
alter table quote_changes drop constraint quote_changes_from_status_check;
alter table quote_changes add constraint quote_changes_from_status_check
  check (from_status in ('draft', 'sent', 'revising', 'won') and (from_status = 'won') = (operation = 'undo'));
-- "note is not null" is written out: a check that comes to NULL accepts the row.
alter table quote_changes drop constraint quote_changes_outcome_check;
alter table quote_changes add constraint quote_changes_outcome_check check
  ((operation in ('won', 'lost', 'abandoned') and to_status = operation) or
   (operation in ('send', 'revise') and to_status in ('draft', 'sent', 'revising') and note is null) or
   (operation = 'undo' and to_status = 'sent' and note is not null));

-- 2. Jobs. Foreign keys between tenant tables are composite (migration 0004 says why).

create table jobs (
  id uuid primary key,
  organization_id uuid not null references organizations (id),
  -- The visible id is İŞ-<seq>; it does not start again with the year.
  seq integer not null check (seq >= 1),
  customer_id uuid not null,
  title text not null check (char_length(title) between 1 and 200),
  -- The quote the job came from, its revision then in force and who is responsible for it. All three or
  -- none. The revision has no foreign key: it is read from the quote under its lock.
  quote_id uuid,
  quote_rev integer,
  responsible_id uuid,
  amount_kurus bigint not null check (amount_kurus between 100 and 99999999900 and amount_kurus % 100 = 0),
  status text not null default 'active' check (status in ('active', 'cancelled')),
  -- The plan in force.
  plan_no integer not null default 1 check (plan_no >= 1),
  -- One more with every change, as on quotes.
  version integer not null default 0 check (version >= 0),
  created_by uuid not null,
  request_key uuid not null,
  created_at timestamptz not null,
  constraint jobs_org_id_key unique (organization_id, id),
  constraint jobs_number_unique unique (organization_id, seq),
  constraint jobs_request_unique unique (organization_id, created_by, request_key),
  constraint jobs_source_check check ((quote_id is null) = (quote_rev is null) and (quote_id is null) = (responsible_id is null)),
  constraint jobs_customer_fk foreign key (organization_id, customer_id) references customers (organization_id, id),
  constraint jobs_quote_fk foreign key (organization_id, quote_id) references quotes (organization_id, id),
  constraint jobs_responsible_fk foreign key (organization_id, responsible_id) references users (organization_id, id),
  constraint jobs_created_by_fk foreign key (organization_id, created_by) references users (organization_id, id)
);
create unique index jobs_one_active_per_quote on jobs (quote_id) where status = 'active';

-- Every plan a job has had. A new one replaces the last; the old ones and their lines stay.
create table job_plans (
  organization_id uuid not null references organizations (id),
  job_id uuid not null,
  plan_no integer not null check (plan_no >= 1),
  template text not null check (template in ('single', 'installments', 'monthly', 'manual')),
  primary key (job_id, plan_no),
  constraint job_plans_org_key unique (organization_id, job_id, plan_no),
  constraint job_plans_job_fk foreign key (organization_id, job_id) references jobs (organization_id, id)
);
alter table jobs add constraint jobs_plan_fk foreign key (organization_id, id, plan_no)
  references job_plans (organization_id, job_id, plan_no) deferrable initially deferred;

-- One month and one amount. A month may hold several lines: a partial collection will split a line in two
-- (backlog B-4), and each line has one status.
create table revenue_lines (
  organization_id uuid not null references organizations (id),
  job_id uuid not null,
  plan_no integer not null,
  line_no integer not null check (line_no >= 1),
  month date not null check (extract(day from month) = 1),
  amount_kurus bigint not null check (amount_kurus between 100 and 99999999900 and amount_kurus % 100 = 0),
  status text not null default 'pending' check (status in ('pending', 'collected')),
  collected_on date,
  primary key (job_id, plan_no, line_no),
  constraint revenue_lines_collected_check check ((status = 'collected') = (collected_on is not null)),
  constraint revenue_lines_plan_fk foreign key (organization_id, job_id, plan_no) references job_plans (organization_id, job_id, plan_no)
);

-- One row for every change of plan and cancellation: what jobs.version counted. Append-only.
create table job_changes (
  organization_id uuid not null references organizations (id),
  job_id uuid not null,
  version integer not null check (version >= 1),
  operation text not null check (operation in ('replan', 'cancel')),
  -- The plan in force after the change.
  plan_no integer not null,
  reason text,
  actor_id uuid not null,
  request_key uuid not null,
  created_at timestamptz not null,
  primary key (job_id, version),
  constraint job_changes_request_unique unique (job_id, actor_id, request_key),
  constraint job_changes_reason_check check
    ((operation = 'cancel' and reason is not null and char_length(reason) between 1 and 500) or (operation = 'replan' and reason is null)),
  constraint job_changes_plan_fk foreign key (organization_id, job_id, plan_no) references job_plans (organization_id, job_id, plan_no),
  constraint job_changes_actor_fk foreign key (organization_id, actor_id) references users (organization_id, id)
);

-- The last number given. Its row lock puts concurrent openings in line.
create table job_counters (
  organization_id uuid primary key references organizations (id),
  last_seq integer not null check (last_seq >= 1)
);

-- Whoever updates, the owner included. The search path is fixed in the functions that read tables: without it
-- a temporary table of the session would stand in for the real one.
create function jobs_guard_change() returns trigger language plpgsql
  set search_path = public, pg_temp
as $$
begin
  if old.status = 'cancelled' then
    raise exception 'a cancelled job cannot change';
  end if;
  if new.version <> old.version + 1 then
    raise exception 'a change of a job raises its version by one';
  end if;
  if (new.id, new.organization_id, new.seq, new.customer_id, new.title, new.quote_id, new.quote_rev, new.responsible_id, new.amount_kurus,
      new.created_by, new.request_key, new.created_at) is distinct from
     (old.id, old.organization_id, old.seq, old.customer_id, old.title, old.quote_id, old.quote_rev, old.responsible_id, old.amount_kurus,
      old.created_by, old.request_key, old.created_at) then
    raise exception 'only the plan and the status of a job change';
  end if;
  if exists (select 1 from revenue_lines l where l.organization_id = old.organization_id and l.job_id = old.id and l.status = 'collected') then
    raise exception 'a job with a collected line cannot change';
  end if;
  return new;
end;
$$;
create trigger jobs_guard_change before update on jobs
  for each row execute function jobs_guard_change();

-- At the end of the transaction, not before: the lines of a plan come one by one. A contract this session
-- cannot see compares as missing, and is refused. Only the plan of the new row is added up, so a line may
-- not leave its plan.
create function revenue_plan_adds_up() returns trigger language plpgsql
  set search_path = public, pg_temp
as $$
declare
  org uuid := coalesce(new.organization_id, old.organization_id);
  job uuid := coalesce(new.job_id, old.job_id);
  plan integer := coalesce(new.plan_no, old.plan_no);
  contract bigint;
  planned bigint;
begin
  if tg_op = 'UPDATE' and (new.organization_id, new.job_id, new.plan_no) is distinct from (old.organization_id, old.job_id, old.plan_no) then
    raise exception 'a revenue line stays in its plan' using errcode = 'check_violation';
  end if;
  select j.amount_kurus into contract from jobs j where j.organization_id = org and j.id = job;
  select sum(l.amount_kurus) into planned from revenue_lines l where l.organization_id = org and l.job_id = job and l.plan_no = plan;
  if contract is null or planned is null or planned <> contract then
    raise exception 'the lines of a plan add up to the contract amount' using errcode = 'check_violation';
  end if;
  return null;
end;
$$;
create constraint trigger job_plans_add_up after insert on job_plans
  deferrable initially deferred for each row execute function revenue_plan_adds_up();
create constraint trigger revenue_lines_add_up after insert or update or delete on revenue_lines
  deferrable initially deferred for each row execute function revenue_plan_adds_up();

-- A truncate fires no row trigger: the sum would go unchecked.
create function revenue_lines_no_truncate() returns trigger language plpgsql as $$
begin
  raise exception 'revenue_lines cannot be truncated';
end;
$$;
create trigger revenue_lines_no_truncate before truncate on revenue_lines
  for each statement execute function revenue_lines_no_truncate();

create function jobs_append_only() returns trigger language plpgsql as $$
begin
  raise exception '% is append-only', tg_table_name;
end;
$$;
create trigger job_plans_no_change before update or delete on job_plans
  for each row execute function jobs_append_only();
create trigger job_plans_no_truncate before truncate on job_plans
  for each statement execute function jobs_append_only();
create trigger job_changes_no_change before update or delete on job_changes
  for each row execute function jobs_append_only();
create trigger job_changes_no_truncate before truncate on job_changes
  for each statement execute function jobs_append_only();

alter table jobs enable row level security;
create policy jobs_tenant on jobs
  using (organization_id = public.app_tenant_id()) with check (organization_id = public.app_tenant_id());
alter table job_plans enable row level security;
create policy job_plans_tenant on job_plans
  using (organization_id = public.app_tenant_id()) with check (organization_id = public.app_tenant_id());
alter table revenue_lines enable row level security;
create policy revenue_lines_tenant on revenue_lines
  using (organization_id = public.app_tenant_id()) with check (organization_id = public.app_tenant_id());
alter table job_changes enable row level security;
create policy job_changes_tenant on job_changes
  using (organization_id = public.app_tenant_id()) with check (organization_id = public.app_tenant_id());
alter table job_counters enable row level security;
create policy job_counters_tenant on job_counters
  using (organization_id = public.app_tenant_id()) with check (organization_id = public.app_tenant_id());

grant select, insert on jobs, job_plans, job_changes to scorecard_app;
grant update (status, plan_no, version) on jobs to scorecard_app;
-- A line is added as pending. Collecting is not a right of the service yet: its spec will grant it.
grant select on revenue_lines to scorecard_app;
grant insert (organization_id, job_id, plan_no, line_no, month, amount_kurus) on revenue_lines to scorecard_app;
grant select, insert, update on job_counters to scorecard_app;
