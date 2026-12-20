-- Tenant isolation (spec 0003): row-level security on users, a tenant setting the database reads,
-- two documented SECURITY DEFINER exceptions, least-privilege grants for the runtime role.
--
-- Two roles (docs/decisions/0004-rls-two-role-model.md): the role that runs this file owns the
-- tables and bypasses row-level security; the runtime role scorecard_app is not the owner, so the
-- policies bind it. Roles are cluster-level and created outside this file (deploy/initdb/01-roles.sh
-- for development, the deployment step in production), so a missing role stops the migration here.

do $$
begin
  if not exists (select 1 from pg_roles where rolname = 'scorecard_app') then
    raise exception 'role scorecard_app does not exist: create it before this migration (deploy/initdb/01-roles.sh; development: docker compose down -v, or CREATE ROLE scorecard_app LOGIN PASSWORD ...)';
  end if;
end;
$$;

-- The tenant of the current transaction, set only by tenant.WithTx (set_config(..., true)).
-- Unset or empty is NULL, so a policy comparing against it matches nothing.
create function public.app_tenant_id() returns uuid
  language sql stable
  set search_path = pg_catalog, pg_temp
  as $$ select nullif(current_setting('app.tenant_id', true), '')::uuid $$;

-- AC-2 of spec 0003 asks for the user's name; 0002 stored none. Existing rows get the e-mail's
-- local part, cut to the limit, and a fixed word if that is empty.
alter table users add column name text;
update users set name = left(coalesce(nullif(split_part(email, '@', 1), ''), 'kullanıcı'), 200);
alter table users alter column name set not null;
alter table users add constraint users_name_length check (char_length(name) between 1 and 200);

-- Who tried to reach another organization's record (AC-8): the acting user.
alter table event_log add column actor_id uuid;

-- No FORCE: the owner (this migration, the setup tool, the definer functions below) must bypass
-- the policy; the runtime role is bound because it is not the owner.
alter table users enable row level security;
create policy users_tenant on users
  using (organization_id = public.app_tenant_id())
  with check (organization_id = public.app_tenant_id());

-- Exception 1 (the only read before a tenant is known): sign-in finds the user by e-mail. It returns
-- the columns sign-in needs and nothing else; no other table is reachable through it.
create function public.identity_login_lookup(p_email text)
  returns table (id uuid, organization_id uuid, organization_name text, email text,
                 password_hash text, role text, disabled_at timestamptz)
  language sql stable security definer
  set search_path = pg_catalog, pg_temp
  as $$
    select u.id, u.organization_id, o.name, u.email, u.password_hash, u.role, u.disabled_at
    from public.users u join public.organizations o on o.id = u.organization_id
    where u.email = p_email
  $$;

-- Exception 2: does this id belong to a user of another organization than the current tenant?
-- Used only to classify a 404 for the audit event, never in a response. No tenant context gives
-- false: comparing with <> against a NULL tenant is never true (do not write IS DISTINCT FROM).
create function public.identity_is_foreign_user(p_target uuid)
  returns boolean
  language sql stable security definer
  set search_path = pg_catalog, pg_temp
  as $$
    select exists (
      select 1 from public.users u
      where u.id = p_target and u.organization_id <> public.app_tenant_id())
  $$;

revoke all on function public.identity_login_lookup(text) from public;
revoke all on function public.identity_is_foreign_user(uuid) from public;
grant execute on function public.identity_login_lookup(text) to scorecard_app;
grant execute on function public.identity_is_foreign_user(uuid) to scorecard_app;

-- Least privilege, table by table (no ALTER DEFAULT PRIVILEGES: a new table gets nothing until a
-- migration grants it). users is select-only; writes to it are the setup tool's, as the owner.
grant select on users to scorecard_app;
grant select, insert, update on sessions to scorecard_app;
grant select, insert, update on refresh_tokens to scorecard_app;
grant select, insert, update, delete on login_throttles to scorecard_app;
grant insert on event_log to scorecard_app;
