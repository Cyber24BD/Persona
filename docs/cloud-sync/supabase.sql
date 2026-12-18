-- Persona Cloud Sync tables for Supabase.
-- Run this once in the SQL Editor of a dedicated Supabase project.
-- Persona encrypts all rows, settings and attachment files on-device before
-- upload; these tables only store ciphertext.

create table if not exists public.persona_sync_objects (
  key text primary key,
  payload text not null,
  version bigint not null default 1,
  updated_at timestamptz not null default now()
);

create table if not exists public.persona_sync_blobs (
  blob_id text primary key,
  payload text not null,
  updated_at timestamptz not null default now()
);

alter table public.persona_sync_objects enable row level security;
alter table public.persona_sync_blobs enable row level security;

drop policy if exists "persona_sync_objects_all" on public.persona_sync_objects;
create policy "persona_sync_objects_all"
  on public.persona_sync_objects
  for all
  to anon, authenticated
  using (true)
  with check (true);

drop policy if exists "persona_sync_blobs_all" on public.persona_sync_blobs;
create policy "persona_sync_blobs_all"
  on public.persona_sync_blobs
  for all
  to anon, authenticated
  using (true)
  with check (true);

grant usage on schema public to anon, authenticated;
grant select, insert, update, delete on table public.persona_sync_objects to anon, authenticated;
grant select, insert, update, delete on table public.persona_sync_blobs to anon, authenticated;
