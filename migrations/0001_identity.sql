-- Identity: organizations, users, login throttling, sessions, event log (spec 0002).

create table organizations (
  id uuid primary key,
  name text not null check (char_length(name) between 1 and 200),
  created_at timestamptz not null
);

create table users (
  id uuid primary key,
  organization_id uuid not null references organizations (id),
  email text not null check (char_length(email) between 3 and 254),
  password_hash text not null,
  role text not null check (role in ('owner', 'sales', 'finance', 'viewer')),
  disabled_at timestamptz,
  created_at timestamptz not null,
  constraint users_email_unique unique (email)
);

-- key_hash is a keyed digest of the normalized e-mail: unknown addresses get a row too,
-- and the table never holds a plain e-mail.
create table login_throttles (
  key_hash text primary key check (char_length(key_hash) <= 64),
  failures integer not null,
  locked_until timestamptz,
  updated_at timestamptz not null
);

create index login_throttles_updated_at_idx on login_throttles (updated_at);

create table sessions (
  id uuid primary key,
  user_id uuid not null references users (id),
  organization_id uuid not null references organizations (id),
  access_hash bytea not null,
  access_expires_at timestamptz not null,
  created_at timestamptz not null,
  revoked_at timestamptz
);
create unique index sessions_access_hash_key on sessions (access_hash);

create table refresh_tokens (
  hash bytea primary key,
  session_id uuid not null references sessions (id),
  expires_at timestamptz not null,
  used_at timestamptz
);
create index refresh_tokens_session_id_idx on refresh_tokens (session_id);

-- Append-only (docs/domain.md I-2). tenant_id is empty for attempts with an unknown e-mail.
create table event_log (
  id uuid primary key,
  occurred_at timestamptz not null,
  tenant_id uuid,
  kind text not null check (char_length(kind) <= 64),
  subject text check (char_length(subject) <= 64),
  ip text check (char_length(ip) <= 64)
);

create function event_log_append_only() returns trigger language plpgsql as $$
begin
  raise exception 'event_log is append-only';
end;
$$;

create trigger event_log_no_change before update or delete on event_log
  for each row execute function event_log_append_only();
create trigger event_log_no_truncate before truncate on event_log
  for each statement execute function event_log_append_only();
