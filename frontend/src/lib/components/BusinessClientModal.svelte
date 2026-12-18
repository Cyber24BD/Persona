<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as BusinessService from "../../../bindings/persona/businessservice";
  import type { Client, ClientInput } from "../../../bindings/persona/internal/modules/business/models";
  import { clientStatuses, clientToInput, emptyClientInput, parseTags } from "../business";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    client = null,
    onclose,
    onsaved,
  }: {
    client?: Client | null;
    onclose: () => void;
    onsaved?: (c: Client) => void;
  } = $props();

  const initial = untrack(() => client);
  const isEdit = initial != null;
  const base = untrack(() => (initial ? clientToInput(initial) : emptyClientInput()));

  let name = $state(base.name);
  let company = $state(base.company);
  let kind = $state(base.kind || "person");
  let status = $state(base.status || "lead");
  let email = $state(base.email);
  let phone = $state(base.phone);
  let website = $state(base.website);
  let address = $state(base.address);
  let tagsInput = $state((base.tags ?? []).join(", "));
  let notesMd = $state(base.notesMd);
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!name.trim()) {
      error = "Client name is required.";
      return;
    }
    busy = true;
    error = "";
    const payload: ClientInput = {
      id: initial?.id ?? 0,
      name: name.trim(),
      company: company.trim(),
      email: email.trim(),
      phone: phone.trim(),
      website: website.trim(),
      address: address.trim(),
      kind,
      status,
      notesMd: notesMd.trim(),
      tags: parseTags(tagsInput),
    };
    try {
      const saved = isEdit ? await BusinessService.UpdateClient(payload) : await BusinessService.CreateClient(payload);
      toasts.success(isEdit ? "Client saved" : "Client created");
      onsaved?.(saved);
      onclose();
    } catch (err) {
      error = errorMessage(err);
    } finally {
      busy = false;
    }
  }
</script>

<Modal
  title={isEdit ? "Edit client" : "New client"}
  subtitle={isEdit ? "" : "Keep people and companies you work with in one place."}
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-3.5" onsubmit={save}>
    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="client-name">Name</label>
        <input id="client-name" class="input" bind:value={name} placeholder="For example: Alex Rivera" use:focusOnMount />
      </div>
      <div>
        <label class="label" for="client-company">Company</label>
        <input id="client-company" class="input" bind:value={company} placeholder="Company or studio" />
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="client-kind">Kind</label>
        <select id="client-kind" class="input" bind:value={kind}>
          <option value="person">Person</option>
          <option value="company">Company</option>
        </select>
      </div>
      <div>
        <label class="label" for="client-status">Status</label>
        <select id="client-status" class="input" bind:value={status}>
          {#each clientStatuses as s (s.value)}
            <option value={s.value}>{s.label}</option>
          {/each}
        </select>
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="client-email">Email</label>
        <input id="client-email" type="email" class="input" bind:value={email} placeholder="name@example.com" />
      </div>
      <div>
        <label class="label" for="client-phone">Phone</label>
        <input id="client-phone" class="input" bind:value={phone} placeholder="+1 555 0100" />
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="client-website">Website</label>
        <input id="client-website" class="input" bind:value={website} placeholder="https://example.com" />
      </div>
      <div>
        <label class="label" for="client-tags">Tags</label>
        <input id="client-tags" class="input" bind:value={tagsInput} placeholder="vip, design (comma separated)" />
      </div>
    </div>

    <div>
      <label class="label" for="client-address">Address</label>
      <input id="client-address" class="input" bind:value={address} placeholder="Street, city, country" />
    </div>

    <div>
      <label class="label" for="client-notes">Notes</label>
      <textarea
        id="client-notes"
        class="input min-h-[84px] resize-y !py-2"
        bind:value={notesMd}
        placeholder="Anything useful about this client. Markdown is supported."
      ></textarea>
    </div>

    {#if error}
      <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>
    {/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !name.trim()}>
        {busy ? "Saving…" : isEdit ? "Save client" : "Create client"}
      </button>
    </div>
  {/snippet}
</Modal>
