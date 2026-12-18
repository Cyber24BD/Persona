package backupsync

const supabaseSetupSQL = `-- Persona Cloud Sync tables. Use a dedicated Supabase project for your sync data.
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
grant select, insert, update, delete on table public.persona_sync_blobs to anon, authenticated;`

const firebaseFirestoreRules = `rules_version = '2';
service cloud.firestore {
  match /databases/{database}/documents {
    match /persona_sync_objects/{docId} {
      allow read, write: if request.auth != null;
    }
  }
}`

const firebaseStorageRules = `rules_version = '2';
service firebase.storage {
  match /b/{bucket}/o {
    match /persona_sync/blobs/{space}/{sha} {
      allow read, write: if request.auth != null
        && space.matches('^[a-f0-9]{32}$')
        && sha.matches('^[a-f0-9]{64}$');
    }
  }
}`

func syncSetupHelp() SetupHelp {
	return SetupHelp{
		SupabaseSQL: supabaseSetupSQL,
		SupabaseSteps: []string{
			"Create a dedicated Supabase project (or use an empty project only for Persona sync).",
			"Open SQL Editor, paste the SQL below and run it. It creates two tables and RLS policies for the anon key.",
			"Open Project Settings → API and copy the Project URL and the anon public key. Do not use the service_role key.",
			"Paste the URL and anon key into Persona, then choose Supabase and save.",
			"Create a Sync Key on your first device and enter the same Sync Key on your other devices.",
		},
		FirebaseRules:       firebaseFirestoreRules,
		FirebaseStorageRule: firebaseStorageRules,
		FirebaseSteps: []string{
			"Create a Firebase project and add a Web app to get the Web API key (Project Settings → General → Your apps).",
			"Enable Anonymous authentication in Build → Authentication → Sign-in method.",
			"Create a Firestore database and publish the Firestore rules below in the Rules tab.",
			"Enable Storage (Build → Storage), then publish the Storage rules below in the Rules tab.",
			"Enter the project id, storage bucket (default <projectId>.appspot.com) and Web API key in Persona, then choose Firebase and save.",
			"Create a Sync Key on your first device and enter the same Sync Key on your other devices.",
		},
		SecurityNotes: []string{
			"All rows, settings and attachment files are encrypted on this device with AES-256-GCM before upload. The provider only stores ciphertext.",
			"The Sync Key is never sent to the provider or stored in the database. Persona stores it in your OS keychain when available.",
			"Provider API keys are stored in your OS keychain (or a local 0600 fallback file), never in the database, logs, backups or sync payloads.",
			"Anyone with your provider URL/project and public key can read or overwrite ciphertext, so use a dedicated project for Persona sync and keep your Sync Key private.",
			"Changing the Sync Key, provider URL/project or provider creates a new sync space; Persona clears local sync mappings so your data is uploaded fresh.",
		},
	}
}
