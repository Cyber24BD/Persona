<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as SkillsService from "../../../bindings/persona/skillsservice";
  import type { SkillCertificate } from "../../../bindings/persona/internal/modules/skills/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    skillId,
    cert = null,
    onclose,
    onsaved,
  }: {
    skillId: number;
    cert?: SkillCertificate | null;
    onclose: () => void;
    onsaved?: (c: SkillCertificate) => void;
  } = $props();

  const initial = untrack(() => cert);
  const isEdit = initial != null;
  let title = $state(initial?.title ?? "");
  let issuer = $state(initial?.issuer ?? "");
  let issuedOn = $state(initial?.issuedOn ?? "");
  let expiresOn = $state(initial?.expiresOn ?? "");
  let credentialId = $state(initial?.credentialId ?? "");
  let url = $state(initial?.url ?? "");
  let busy = $state(false);
  let error = $state("");

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!title.trim()) {
      error = "Certificate title is required.";
      return;
    }
    if (issuedOn && expiresOn && expiresOn < issuedOn) {
      error = "Expiry date cannot be before the issue date.";
      return;
    }
    busy = true;
    error = "";
    try {
      const payload = {
        id: initial?.id ?? 0,
        skillId,
        title: title.trim(),
        issuer: issuer.trim(),
        issuedOn: issuedOn || "",
        expiresOn: expiresOn || "",
        credentialId: credentialId.trim(),
        url: url.trim(),
      };
      const saved = isEdit ? await SkillsService.UpdateCertificate(payload) : await SkillsService.CreateCertificate(payload);
      toasts.success(isEdit ? "Certificate saved" : "Certificate added");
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
  title={isEdit ? "Edit certificate" : "Add certificate"}
  subtitle="Proof of what you have learned. You can attach an image or PDF after saving."
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-3.5" onsubmit={save}>
    <div>
      <label class="label" for="cert-title">Title</label>
      <input id="cert-title" class="input" bind:value={title} placeholder="For example: AWS Cloud Practitioner" use:focusOnMount />
    </div>
    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="cert-issuer">Issuer</label>
        <input id="cert-issuer" class="input" bind:value={issuer} placeholder="Amazon Web Services" />
      </div>
      <div>
        <label class="label" for="cert-credential">Credential ID</label>
        <input id="cert-credential" class="input font-mono !text-[12px]" bind:value={credentialId} placeholder="ABC-123456" />
      </div>
    </div>
    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="cert-issued">Issue date</label>
        <input id="cert-issued" type="date" class="input" aria-label="Issue date" bind:value={issuedOn} />
      </div>
      <div>
        <label class="label" for="cert-expires">Expiry date (optional)</label>
        <input id="cert-expires" type="date" class="input" aria-label="Expiry date" bind:value={expiresOn} />
      </div>
    </div>
    <div>
      <label class="label" for="cert-url">Verification URL (optional)</label>
      <input id="cert-url" type="url" class="input" bind:value={url} placeholder="https://…" />
    </div>
    {#if error}<p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{error}</p>{/if}
  </form>
  {#snippet footer()}
    <div></div>
    <div class="flex items-center gap-2">
      <button class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button class="btn-accent" onclick={save} disabled={busy || !title.trim()}>
        {busy ? "Saving…" : isEdit ? "Save certificate" : "Add certificate"}
      </button>
    </div>
  {/snippet}
</Modal>
