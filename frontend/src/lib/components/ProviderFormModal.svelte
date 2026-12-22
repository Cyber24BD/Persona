<script lang="ts">
  import { onMount, untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import * as AIService from "../../../bindings/persona/aiservice";
  import type { Model, Provider, ProviderInput } from "../../../bindings/persona/internal/ai/models";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";

  let {
    provider = null,
    onclose,
    onsaved,
  }: {
    provider?: Provider | null;
    onclose: () => void;
    onsaved?: (p: Provider) => void;
  } = $props();

  const initial = untrack(() => provider);
  const isEdit = initial != null;
  const preset = untrack(() => initial?.isKeyRoutePreset ?? false);

  let name = $state(initial?.name ?? "");
  let baseUrl = $state(initial?.baseUrl ?? "");
  let apiKey = $state("");
  let defaultModel = $state(initial?.defaultModel ?? "");
  let enabled = $state(initial?.enabled ?? true);
  let clearKey = $state(false);
  let busy = $state(false);
  let error = $state("");
  let knownModels = $state<Model[]>([]);

  const presets = [
    { name: "Ollama", baseUrl: "http://127.0.0.1:11434/v1", model: "" },
    { name: "LM Studio", baseUrl: "http://127.0.0.1:1234/v1", model: "" },
    { name: "OpenAI", baseUrl: "https://api.openai.com/v1", model: "" },
    { name: "OpenRouter", baseUrl: "https://openrouter.ai/api/v1", model: "" },
    { name: "Groq", baseUrl: "https://api.groq.com/openai/v1", model: "" },
    { name: "DeepSeek", baseUrl: "https://api.deepseek.com/v1", model: "" },
    { name: "xAI", baseUrl: "https://api.x.ai/v1", model: "" },
    { name: "Together", baseUrl: "https://api.together.xyz/v1", model: "" },
  ];

  function applyPreset(p: { name: string; baseUrl: string; model: string }) {
    name = p.name;
    baseUrl = p.baseUrl;
    if (p.model) defaultModel = p.model;
    error = "";
  }

  onMount(async () => {
    if (!initial?.id) return;
    try {
      knownModels = (await AIService.ListModels(initial.id)) ?? [];
    } catch {
      knownModels = [];
    }
  });

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!name.trim()) {
      error = "Give the provider a name.";
      return;
    }
    if (!baseUrl.trim()) {
      error = "Base URL is required.";
      return;
    }
    busy = true;
    error = "";
    const payload: ProviderInput = {
      id: initial?.id ?? 0,
      name: name.trim(),
      baseUrl: baseUrl.trim(),
      apiKey: apiKey.trim(),
      defaultModel: defaultModel.trim(),
      enabled,
      isKeyRoutePreset: preset,
      clearKey,
    };
    try {
      const saved = isEdit ? await AIService.UpdateProvider(payload) : await AIService.CreateProvider(payload);
      toasts.success(isEdit ? "Provider saved" : "Provider added");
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
  title={isEdit ? "Edit provider" : "Add provider"}
  subtitle="Any OpenAI-compatible endpoint works. The API key goes to the OS keychain, never to the database."
  onclose={busy ? () => {} : onclose}
>
  <form class="space-y-3.5" onsubmit={save}>
    {#if !isEdit}
      <div>
        <span class="label">Quick presets</span>
        <div class="flex flex-wrap gap-1.5">
          {#each presets as p (p.name)}
            <button
              type="button"
              class="rounded-full border border-line bg-surface px-2.5 py-1 text-[11.5px] font-medium text-ink2 transition hover:border-accent/50 hover:bg-accentsoft hover:text-accent"
              onclick={() => applyPreset(p)}
            >
              {p.name}
            </button>
          {/each}
        </div>
        <p class="mt-1 text-[11px] text-muted">Ollama and LM Studio run locally with no API key. Other presets fill the endpoint; paste your key and fetch models after saving.</p>
      </div>
    {/if}
    <div>
      <label class="label" for="prov-name">Name</label>
      <input id="prov-name" class="input" bind:value={name} placeholder="OpenAI, KeyRoute, local…" autocomplete="off" />
    </div>
    <div>
      <label class="label" for="prov-url">Base URL</label>
      <input id="prov-url" class="input font-mono text-[12px]" bind:value={baseUrl} placeholder="https://api.openai.com/v1" autocomplete="off" />
      <p class="mt-1 text-[11px] text-muted">Persona calls <span class="font-mono">{baseUrl.trim() || "…"}/chat/completions</span> and <span class="font-mono">/models</span>.</p>
    </div>
    <div>
      <label class="label" for="prov-key">API key</label>
      <input
        id="prov-key"
        class="input font-mono text-[12px]"
        type="password"
        bind:value={apiKey}
        placeholder={isEdit && initial?.hasKey ? "Saved in keychain — leave empty to keep it" : "Paste the key (optional for local endpoints)"}
        autocomplete="off"
        disabled={clearKey}
      />
      <p class="mt-1 text-[11px] text-muted">
        {#if initial?.hasKey}
          A key is stored for this provider.
        {:else}
          No key is stored yet.
        {/if}
      </p>
    </div>
    {#if isEdit && initial?.hasKey}
      <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[13px] text-ink2">
        <input type="checkbox" aria-label="Remove the stored key" bind:checked={clearKey} />
        Remove the stored key
      </label>
    {/if}
    <div>
      <label class="label" for="prov-model">Default model</label>
      <input id="prov-model" class="input font-mono text-[12px]" bind:value={defaultModel} placeholder="auto" autocomplete="off" list="prov-model-options" />
      <datalist id="prov-model-options">
        {#each knownModels as m (m.modelId)}
          <option value={m.modelId}></option>
        {/each}
      </datalist>
      <p class="mt-1 text-[11px] text-muted">
        {#if knownModels.length > 0}
          Pick from the {knownModels.length} cached models, or type any model id.
        {:else}
          Type a model id (for example <span class="font-mono">auto</span>), or save and fetch the model list from the provider card.
        {/if}
      </p>
    </div>
    <label class="flex min-h-8 cursor-pointer items-center gap-2 text-[13px] text-ink2">
      <input type="checkbox" aria-label="Enabled" bind:checked={enabled} />
      Enabled
    </label>
    {#if error}
      <p class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{error}</p>
    {/if}
    <div class="flex items-center justify-end gap-2 border-t border-line pt-3">
      <button type="button" class="btn-secondary" onclick={onclose} disabled={busy}>Cancel</button>
      <button type="submit" class="btn-accent" disabled={busy}>{busy ? "Saving…" : isEdit ? "Save provider" : "Add provider"}</button>
    </div>
  </form>
</Modal>
