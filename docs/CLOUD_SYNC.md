# Cloud Sync

Persona can optionally sync your data, non-secret settings and attachments
between your own devices (Windows, Linux, and Android) through **Supabase** or
**Firebase**. Local zip backups continue to work independently.

Cloud Sync runs on the same shared Go engine on every platform, so the same
Sync Key and provider configuration work across desktop and Android.

Cloud Sync is end-to-end encrypted on device:

- One user-held **Sync Key** (format `PSK1-XXXX-XXXX-XXXX-XXXX`) identifies your
  sync space and derives an AES-256-GCM key with PBKDF2-HMAC-SHA256.
- Every row, setting and attachment file is encrypted before upload. The
  provider only stores ciphertext.
- The Sync Key and provider credentials are stored in your OS keychain
  (OS keychain on desktop; Android Keystore-backed encrypted storage on Android;
  the local 0600 fallback file only when secure storage is unavailable), never
  in the database, logs, backups or sync payloads.
- There is no Persona account or PIN system. The provider sees only encrypted
  objects and blobs.

## What syncs

- All user data across modules: projects, boards, tasks (including `start_date` and
  `task_dependencies`), habits, notes (including audio memo attachments), skills,
  business records (including budgets with rollover/threshold, recurring money rules,
  money-entry recurring links and subscription price history), calendar events,
  whiteboards, AI chats, AI automations and their run history, completed/cancelled
  focus sessions, tags, attachments metadata and so on.
- Non-secret settings (preferences, theme, module options).
- Attachment files are uploaded as encrypted, content-addressed blobs. Metadata
  syncs immediately; files download on demand when you open a preview, from the
  pending attachments list in **Backup & Data**, or with **Download all**.
  Undownloaded files show as **ready to sync** placeholders. Journal audio memos
  use the shared attachments table (`owner_module='journal'`) and download into
  `attachments/journal/`.

Never synced:

- API keys, provider credentials, MCP environment/headers, bearer tokens, the
  Sync Key itself and provider API keys.
- Local backup folder/schedule settings, sync configuration settings, MCP port.
- Operational logs (`activity_log`, `audit_log`, `mcp_call_log`, reminder fire
  records), schema metadata and device-local sync metadata.
- Device-local columns such as attachment stored filenames, reminder-fired
  markers (including `recurring_money_rules.reminder_fired_for`,
  `focus_sessions.break_fired_at` and `budgets.alert_fired_period`/`alert_fired_status`),
  ICS sync status and AI/MCP secret references.
- Local provider-id binding settings (`ai_transcription_provider_id`,
  `ai_embedding_provider_id`) because local `ai_providers` row IDs differ per
  device; model names still sync.
- Running/paused focus sessions are never synced (`focus_sessions` only replicates
  `completed`/`cancelled` rows, and the pull engine skips non-terminal remote
  payloads) so another device's focus ticker cannot auto-complete a session and
  duplicate Business time entries or habit check-ins.
- The derived workspace search index (`search_docs`, `search_fts`) is rebuilt
  locally from source tables and is never uploaded or synced.

## Conflict handling

Each synced item (row or setting) is tracked per device with its global sync
UUID, last synced hash and a Lamport clock. During a sync cycle Persona pulls
remote changes, pushes local changes, converts foreign keys and polymorphic
references to global sync UUIDs, and replicates deletes as tombstones.

- Unchanged remote items are adopted cleanly.
- Pristine seeded/default rows adopt the remote copy instead of overwriting it
  from a new device.
- If both sides changed the same item, last-writer-wins using
  `(clock, deviceId)` resolves it deterministically.
- Seeded rows and natural keys (tags, categories, habit logs, event links,
  reports, AI models, `task_dependencies` edges and similar) resolve to the same
  identity across devices. Fresh devices rebind stale or deleted local mappings
  instead of creating duplicates.
- If a remote write is rejected by the provider's compare-and-swap, the sync
  cycle retries with fresh state (up to 5 attempts).

## Supabase setup

Use a dedicated Supabase project for Persona sync.

1. Create a Supabase project.
2. Open **SQL Editor**, paste [`cloud-sync/supabase.sql`](cloud-sync/supabase.sql)
   and run it. It creates `public.persona_sync_objects` and
   `public.persona_sync_blobs` plus RLS policies for the anon key.
3. Open **Project Settings → API** and copy the **Project URL** and **anon
   public key**. Never use the `service_role` key.
4. In Persona, open **Backup & Data → Cloud Sync → Provider**, choose
   **Supabase**, paste the URL and anon key, and save.
5. On your first device click **Generate Sync Key**, then copy and store the key
   safely. It is shown only once and cannot be recovered.
6. On your other devices, enter the same Sync Key under **Use a Sync Key from
   another device** and turn Cloud Sync on.

## Firebase setup

1. Create a Firebase project and add a Web app to get the **Web API key**
   (Project Settings → General → Your apps).
2. Enable **Anonymous** authentication under Build → Authentication → Sign-in
   method.
3. Create a **Firestore** database and publish
   [`cloud-sync/firestore.rules`](cloud-sync/firestore.rules).
4. Enable **Storage** (Build → Storage) and publish
   [`cloud-sync/storage.rules`](cloud-sync/storage.rules).
5. In Persona, open **Backup & Data → Cloud Sync → Provider**, choose
   **Firebase**, enter the project ID, storage bucket (default
   `<projectId>.appspot.com`) and Web API key, and save.
6. Create or enter the same Sync Key as described for Supabase.

## Using Cloud Sync

- **Sync enabled** turns syncing on or off. **Auto-sync** runs a sync check
  about every 60 seconds while Persona is open, only when enabled, configured
  with a provider and a Sync Key, and auto-sync is on.
  - On **Android**, while auto-sync is active and fully configured, Persona
    starts a low-priority `dataSync` foreground service (ongoing notification
    "Persona Cloud Sync — Automatic sync is on") so the process keeps running
    in the background. Disabling sync/auto-sync or clearing the Sync Key stops
    the service. Android 13+ may ask for notification permission when the
    service starts; denying it does not disable sync while the app is open.
    Android 15's six-hour `dataSync` timeout is handled cleanly (the service
    stops without crashing and restarts on the next app resume when auto-sync
    is still active; the scheduler continues while the app is open).
- **Sync now** runs one cycle immediately: uploads local changes and downloads
  remote changes plus attachment blobs referenced by new metadata.
- **Test connection** validates the provider configuration and read access.
- **Last sync**, **last summary** and **last error** are shown in the Cloud Sync
  panel. Errors are redacted so configured secrets are never displayed or
  stored.
- Attachment placeholders open/download lazily when you preview them, or you can
  fetch one or all from **Attachments on this device**.

### Changing keys or providers

Changing the Sync Key, provider, project or provider URL starts a new sync
space. Persona keeps your local data and clears device-local sync mappings so
everything uploads fresh to the new target. Other devices must enter the same
new Sync Key/provider to join that space.

Removing the Sync Key stops sync and clears local mappings; local data stays on
the device.

## Backups and privacy

Backup zips exclude Cloud Sync configuration settings and `sync_local`,
`sync_attachments`, `sync_meta` tables. The device ID lives in
`<data folder>/sync/device.json` outside the database so a restore never
duplicates a device identity. Backups also never contain provider credentials or
the Sync Key. On Android the data folder is the app sandbox
(`filesDir/Persona`), and backup/restore staging files are kept inside that
folder rather than the unwritable process temp directory.

Security notes:

- Anyone with the provider URL/project and public API key can read or overwrite
  ciphertext, so use a dedicated project and keep the Sync Key private.
- Provider URLs must be HTTPS (HTTP is allowed only for loopback test servers).
- Response sizes are limited and stored provider errors are sanitized.

## Troubleshooting

- **Not configured**: save provider URL/project and API key, then create or
  enter a Sync Key.
- **Connection test fails**: check the project URL, anon/Web API key, enabled
  Anonymous auth for Firebase, and published rules/SQL.
- **Attachment says ready to sync**: the metadata is on this device but the
  file is not. Open a preview while online with the same Sync Key, or fetch it
  from the pending attachments panel.
- **Android**: set up the provider and Sync Key exactly as on desktop; settings
  and secrets are stored in Android Keystore-backed storage inside the app
  sandbox. Use **Sync now** for an immediate cycle while testing.
- **Other device not seeing changes**: make sure both devices use the same Sync
  Key and the same provider/project, then click **Sync now** on both. On Android,
  confirm internet access and that the app was not force-stopped while waiting
  for background auto-sync.
