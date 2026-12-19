<script lang="ts">
  import { untrack } from "svelte";
  import Modal from "./Modal.svelte";
  import { focusOnMount } from "../actions";
  import * as SkillsService from "../../../bindings/persona/skillsservice";
  import type { Skill, SkillInput } from "../../../bindings/persona/internal/modules/skills/models";
  import {
    skillColors,
    skillIcons,
    skillIcon,
    skillTint,
    skillStatuses,
    emptySkillInput,
    skillToInput,
    parseSkillTags,
  } from "../skills";
  import { todayISO } from "../tasks";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { Check } from "lucide-svelte";

  let {
    skill = null,
    onclose,
    onsaved,
  }: {
    skill?: Skill | null;
    onclose: () => void;
    onsaved?: (s: Skill) => void;
  } = $props();

  const initial = untrack(() => skill);
  const isEdit = initial != null;
  const base = untrack(() => (initial ? skillToInput(initial) : emptySkillInput({ startDate: todayISO() })));

  let name = $state(base.name);
  let category = $state(base.category);
  let descriptionMd = $state(base.descriptionMd);
  let color = $state(base.color || skillColors[0]);
  let icon = $state(base.icon || "graduation-cap");
  let status = $state(base.status || "learning");
  let progress = $state(base.progress);
  let level = $state(base.level);
  let startDate = $state(base.startDate);
  let targetDate = $state(base.targetDate);
  let tagsInput = $state((base.tags ?? []).join(", "));
  let busy = $state(false);
  let error = $state("");

  const PreviewIcon = $derived(skillIcon(icon));

  async function save(e?: Event) {
    e?.preventDefault();
    if (busy) return;
    if (!name.trim()) {
      error = "Skill name is required.";
      return;
    }
    if (startDate && targetDate && targetDate < startDate) {
      error = "Target date cannot be before the start date.";
      return;
    }
    busy = true;
    error = "";
    const payload: SkillInput = {
      id: initial?.id ?? 0,
      name: name.trim(),
      category: category.trim() || "General",
      descriptionMd: descriptionMd.trim(),
      color,
      icon,
      status,
      progress: Math.max(0, Math.min(100, Math.round(Number(progress) || 0))),
      level: Math.max(0, Math.min(10, Math.round(Number(level) || 0))),
      startDate: startDate || "",
      targetDate: targetDate || "",
      tags: parseSkillTags(tagsInput),
    };
    try {
      const saved = isEdit ? await SkillsService.UpdateSkill(payload) : await SkillsService.CreateSkill(payload);
      toasts.success(isEdit ? "Skill saved" : "Skill created");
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
  title={isEdit ? "Edit skill" : "New skill"}
  subtitle={isEdit ? "" : "Track what you are learning, how much you practice and the proof you earn."}
  onclose={busy ? () => {} : onclose}
  wide
>
  <form class="space-y-3.5" onsubmit={save}>
    <div class="flex items-start gap-3">
      <span class="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl" style="background:{skillTint(color)};color:{color}">
        <PreviewIcon size={21} />
      </span>
      <div class="min-w-0 flex-1">
        <label class="label" for="skill-name">Name</label>
        <input id="skill-name" class="input" bind:value={name} placeholder="For example: Go programming" use:focusOnMount />
      </div>
    </div>

    <div class="grid gap-3 sm:grid-cols-2">
      <div>
        <label class="label" for="skill-category">Category</label>
        <input id="skill-category" class="input" bind:value={category} placeholder="Programming, Design, Language…" list="skill-category-suggestions" />
        <datalist id="skill-category-suggestions">
          <option value="General"></option>
          <option value="Programming"></option>
          <option value="Design"></option>
          <option value="Language"></option>
          <option value="Business"></option>
          <option value="Music"></option>
          <option value="Writing"></option>
          <option value="Health"></option>
        </datalist>
      </div>
      <div>
        <label class="label" for="skill-status">Status</label>
        <select id="skill-status" class="input" bind:value={status}>
          {#each skillStatuses as s (s.value)}
            <option value={s.value}>{s.label}</option>
          {/each}
        </select>
      </div>
    </div>

    <div>
      <label class="label" for="skill-description">Description</label>
      <textarea
        id="skill-description"
        class="input min-h-[84px] resize-y !py-2"
        bind:value={descriptionMd}
        placeholder="What do you want to learn or improve? Markdown is supported."
      ></textarea>
    </div>

    <div class="grid gap-3 sm:grid-cols-3">
      <div>
        <label class="label" for="skill-start">Start date</label>
        <input id="skill-start" type="date" class="input" aria-label="Start date" bind:value={startDate} />
      </div>
      <div>
        <label class="label" for="skill-target">Target date</label>
        <input id="skill-target" type="date" class="input" aria-label="Target date" bind:value={targetDate} />
      </div>
      <div>
        <label class="label" for="skill-level">Level (optional)</label>
        <select id="skill-level" class="input" bind:value={level}>
          <option value={0}>Not set</option>
          {#each [1, 2, 3, 4, 5, 6, 7, 8, 9, 10] as n (n)}
            <option value={n}>Level {n}</option>
          {/each}
        </select>
      </div>
    </div>

    <div class="rounded-lg border border-line bg-surface2/40 px-3 py-2.5">
      <div class="flex items-center justify-between gap-3">
        <label class="label !mb-0" for="skill-progress">Starting progress</label>
        <span class="num text-[13px] font-semibold text-ink">{progress}%</span>
      </div>
      <input
        id="skill-progress"
        type="range"
        min="0"
        max="100"
        step="1"
        class="mt-2 h-8 w-full accent-[var(--violet)]"
        aria-label="Starting progress"
        bind:value={progress}
      />
      {#if isEdit}
        <p class="mt-1 text-[11px] leading-relaxed text-muted">
          You can also adjust progress from the skill detail with a practice log and note.
        </p>
      {/if}
    </div>

    <div class="grid gap-4 sm:grid-cols-2">
      <div>
        <span class="label">Color</span>
        <div class="flex flex-wrap items-center gap-1.5">
          {#each skillColors as c (c)}
            <button
              type="button"
              class="flex h-8 w-8 items-center justify-center rounded-full transition {color === c ? 'ring-2 ring-offset-2 ring-offset-surface' : 'hover:scale-110'}"
              style="background:{c};--tw-ring-color:{c}"
              aria-label={`Color ${c}`}
              aria-pressed={color === c}
              onclick={() => (color = c)}
            >
              {#if color === c}<Check size={13} class="text-white" />{/if}
            </button>
          {/each}
          <label class="ml-1 inline-flex min-h-8 cursor-pointer items-center gap-1.5 rounded-md border border-line px-2 text-[11px] text-muted hover:border-linestrong hover:text-ink">
            <input
              type="color"
              class="h-8 w-8 cursor-pointer border-0 bg-transparent p-0"
              value={color}
              aria-label="Custom skill color"
              oninput={(e) => (color = (e.currentTarget as HTMLInputElement).value)}
            />
            Custom
          </label>
        </div>
      </div>
      <div>
        <span class="label">Icon</span>
        <div class="flex flex-wrap gap-1.5">
          {#each skillIcons as it (it.id)}
            {@const ItIcon = it.icon}
            <button
              type="button"
              class="flex h-8 w-8 items-center justify-center rounded-lg border transition {icon === it.id ? 'border-violet/50 bg-violetsoft text-violet' : 'border-line bg-surface text-muted hover:border-linestrong hover:text-ink'}"
              title={it.label}
              aria-label={it.label}
              aria-pressed={icon === it.id}
              onclick={() => (icon = it.id)}
            >
              <ItIcon size={15} />
            </button>
          {/each}
        </div>
      </div>
    </div>

    <div>
      <label class="label" for="skill-tags">Tags</label>
      <input id="skill-tags" class="input" bind:value={tagsInput} placeholder="career, backend, 2026 (comma separated)" />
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
        {busy ? "Saving…" : isEdit ? "Save skill" : "Create skill"}
      </button>
    </div>
  {/snippet}
</Modal>
