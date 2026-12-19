<script lang="ts">
  import { onMount } from "svelte";
  import ConfirmDialog from "../components/ConfirmDialog.svelte";
  import SkillFormModal from "../components/SkillFormModal.svelte";
  import SkillGoalModal from "../components/SkillGoalModal.svelte";
  import SkillResourceModal from "../components/SkillResourceModal.svelte";
  import SkillCertificateModal from "../components/SkillCertificateModal.svelte";
  import ProgressRing from "../components/ProgressRing.svelte";
  import Modal from "../components/Modal.svelte";
  import MarkdownView from "../components/MarkdownView.svelte";
  import * as SkillsService from "../../../bindings/persona/skillsservice";
  import type { SkillDetail, SkillCertificate, SkillGoal, SkillResource } from "../../../bindings/persona/internal/modules/skills/models";
  import { onChanged } from "../api/events";
  import { errorMessage } from "../format";
  import { toasts } from "../toast.svelte";
  import { toneTiles } from "../nav";
  import {
    skillIcon,
    skillTint,
    skillStatusMeta,
    certificateValidity,
    formatMinutes,
    formatBytes,
    resourceKindMeta,
    resourceStatusMeta,
    targetDateInfo,
    lastLoggedLabel,
  } from "../skills";
  import { todayISO, formatDay, formatISODate, parseISODate, addDays, dueInfo, dueChipClass } from "../tasks";
  import {
    ArrowLeft,
    Pencil,
    Archive,
    ArchiveRestore,
    Trash2,
    RefreshCw,
    Plus,
    Clock,
    CalendarDays,
    Target,
    Award,
    Circle,
    CircleCheck,
    Paperclip,
    Upload,
    X,
    LoaderCircle,
    TrendingUp,
    ExternalLink,
    Check,
    TriangleAlert,
    ListChecks,
    BookOpen,
  } from "lucide-svelte";

  let { skillId, onBack }: { skillId: number; onBack: () => void } = $props();

  let detail = $state<SkillDetail | null>(null);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state("");
  let today = $state(todayISO());

  let showEdit = $state(false);
  let archiving = $state(false);
  let goalModal = $state<{ goal: SkillGoal | null } | null>(null);
  let resourceModal = $state<{ resource: SkillResource | null } | null>(null);
  let certModal = $state<{ cert: SkillCertificate | null } | null>(null);
  let goalBusyId = $state<number | null>(null);

  let confirm = $state<{ title: string; message: string; confirmLabel: string; run: () => Promise<void> } | null>(null);
  let confirmBusy = $state(false);

  let logDate = $state(todayISO());
  let logMinutes = $state(30);
  let logTargetProgress = $state(0);
  let logNote = $state("");
  let logBusy = $state(false);
  let logError = $state("");
  let logTouched = $state(false);

  let preview = $state<{ certId: number; fileName: string; mime: string; dataUrl: string } | null>(null);
  let previewLoadingId = $state<number | null>(null);

  let certFileInput = $state<HTMLInputElement | undefined>();
  let uploadCertId = $state<number | null>(null);
  let uploadingCertId = $state<number | null>(null);

  const skill = $derived(detail?.skill ?? null);
  const logs = $derived(detail?.logs ?? []);
  const goals = $derived(detail?.goals ?? []);
  const resources = $derived(detail?.resources ?? []);
  const certificates = $derived(detail?.certificates ?? []);
  const Icon = $derived(skillIcon(skill?.icon ?? "graduation-cap"));
  const statusMeta = $derived(skillStatusMeta(skill?.status ?? "learning"));
  const targetInfo = $derived(skill ? targetDateInfo(skill.targetDate, skill.progress) : { label: "", tone: "muted" as const, hint: "" });
  const logDelta = $derived(logTargetProgress - (skill?.progress ?? 0));
  const activeGoals = $derived(goals.filter((g) => !g.done).length);

  interface WeekBar {
    start: string;
    label: string;
    minutes: number;
    logs: number;
    current: boolean;
  }

  const weekBars = $derived.by<WeekBar[]>(() => {
    const bars: WeekBar[] = [];
    const curWeek = weekStartOf(today);
    for (let i = 7; i >= 0; i--) {
      const ws = addDays(curWeek, -7 * i);
      const we = addDays(ws, 6);
      let minutes = 0;
      let count = 0;
      for (const l of logs) {
        if (l.date < ws || l.date > we) continue;
        minutes += l.minutes;
        count++;
      }
      bars.push({ start: ws, label: formatDay(ws), minutes, logs: count, current: ws === curWeek });
    }
    return bars;
  });

  const maxWeekMinutes = $derived(Math.max(1, ...weekBars.map((b) => b.minutes)));
  const weeksTotal = $derived(weekBars.reduce((sum, b) => sum + b.minutes, 0));

  function weekStartOf(date: string): string {
    const d = parseISODate(date);
    const wd = (d.getDay() + 6) % 7;
    d.setDate(d.getDate() - wd);
    return formatISODate(d);
  }

  function barHeight(minutes: number): number {
    if (minutes <= 0) return 4;
    return Math.max(8, Math.round((minutes / maxWeekMinutes) * 100));
  }

  onMount(() => {
    void load();
    const off = onChanged((e) => {
      if (e.module === "skills") void load(true);
    });
    return off;
  });

  async function load(silent = false) {
    if (silent) refreshing = true;
    else loading = true;
    error = "";
    today = todayISO();
    try {
      const d = await SkillsService.GetSkill(skillId);
      detail = d;
      if (!logTouched) logTargetProgress = d.skill.progress;
      if (!logDate) logDate = today;
    } catch (e) {
      error = errorMessage(e);
      if (!silent) detail = null;
    } finally {
      loading = false;
      refreshing = false;
    }
  }

  async function submitLog(e?: Event) {
    e?.preventDefault();
    if (!skill || logBusy) return;
    if (skill.archivedAt) {
      logError = "Restore the skill before logging progress.";
      return;
    }
    const minutes = Math.max(0, Math.round(Number(logMinutes) || 0));
    if (minutes === 0 && logDelta === 0 && !logNote.trim()) {
      logError = "Add practice minutes, a progress change, or a note.";
      return;
    }
    if (logDate && logDate > today) {
      logError = "Cannot log a future date.";
      return;
    }
    logBusy = true;
    logError = "";
    try {
      await SkillsService.LogProgress({
        skillId: skill.id,
        date: logDate || today,
        minutes,
        progressDelta: logDelta,
        note: logNote.trim(),
      });
      toasts.success("Progress logged");
      logNote = "";
      logDate = todayISO();
      logMinutes = 30;
      logTouched = false;
      await load(true);
    } catch (err) {
      logError = errorMessage(err);
    } finally {
      logBusy = false;
    }
  }

  async function toggleGoal(g: SkillGoal) {
    if (goalBusyId != null) return;
    goalBusyId = g.id;
    try {
      await SkillsService.SetGoalDone(g.id, !g.done);
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      goalBusyId = null;
    }
  }

  async function toggleArchived() {
    if (!skill || archiving) return;
    archiving = true;
    try {
      const want = !skill.archivedAt;
      await SkillsService.SetSkillArchived(skill.id, want);
      toasts.success(want ? "Skill archived" : "Skill restored");
      await load(true);
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      archiving = false;
    }
  }

  async function runConfirm() {
    if (!confirm || confirmBusy) return;
    confirmBusy = true;
    try {
      await confirm.run();
      confirm = null;
    } catch (e) {
      toasts.error(errorMessage(e));
      confirm = null;
    } finally {
      confirmBusy = false;
    }
  }

  function askDeleteSkill() {
    if (!skill) return;
    const id = skill.id;
    const name = skill.name;
    const logCount = skill.logCount;
    const certCount = certificates.length;
    confirm = {
      title: "Delete skill",
      message: `Delete "${name}" with its ${logCount} progress ${logCount === 1 ? "log" : "logs"}, ${goals.length} ${goals.length === 1 ? "goal" : "goals"}, ${resources.length} ${resources.length === 1 ? "resource" : "resources"}${certCount > 0 ? ` and ${certCount} ${certCount === 1 ? "certificate" : "certificates"} with attached files` : ""}? This cannot be undone.`,
      confirmLabel: "Delete skill",
      run: async () => {
        await SkillsService.DeleteSkill(id);
        toasts.success(`"${name}" deleted`);
        onBack();
      },
    };
  }

  function askDeleteLog(logId: number, date: string) {
    confirm = {
      title: "Delete progress log",
      message: `Remove the log for ${formatDay(date, true)}? Its progress change will be reversed on the skill.`,
      confirmLabel: "Delete log",
      run: async () => {
        await SkillsService.DeleteSkillLog(logId);
        toasts.success("Progress log removed");
        await load(true);
      },
    };
  }

  function askDeleteGoal(g: SkillGoal) {
    confirm = {
      title: "Delete goal",
      message: `Remove the goal "${g.title}"?`,
      confirmLabel: "Delete goal",
      run: async () => {
        await SkillsService.DeleteGoal(g.id);
        toasts.success("Goal removed");
        await load(true);
      },
    };
  }

  function askDeleteResource(r: SkillResource) {
    confirm = {
      title: "Delete resource",
      message: `Remove "${r.title}" from this skill's resources?`,
      confirmLabel: "Delete resource",
      run: async () => {
        await SkillsService.DeleteResource(r.id);
        toasts.success("Resource removed");
        await load(true);
      },
    };
  }

  function askDeleteCertificate(c: SkillCertificate) {
    confirm = {
      title: "Delete certificate",
      message: `Delete "${c.title}"${c.attachmentId > 0 ? " and its attached file" : ""}? This cannot be undone.`,
      confirmLabel: "Delete certificate",
      run: async () => {
        await SkillsService.DeleteCertificate(c.id);
        if (preview?.certId === c.id) preview = null;
        toasts.success("Certificate removed");
        await load(true);
      },
    };
  }

  function askRemoveAttachment(c: SkillCertificate) {
    confirm = {
      title: "Remove attachment",
      message: `Remove "${c.attachmentFileName || "the attached file"}" from "${c.title}"? The stored file will be deleted.`,
      confirmLabel: "Remove file",
      run: async () => {
        await SkillsService.DeleteCertificateAttachment(c.id);
        if (preview?.certId === c.id) preview = null;
        toasts.success("Attachment removed");
        await load(true);
      },
    };
  }

  async function openCertAttachment(c: SkillCertificate) {
    if (previewLoadingId != null) return;
    previewLoadingId = c.id;
    try {
      const data = await SkillsService.GetCertificateAttachment(c.id);
      const mime = data.mime || c.attachmentMime || "application/octet-stream";
      preview = {
        certId: c.id,
        fileName: data.fileName || c.attachmentFileName || "certificate",
        mime,
        dataUrl: `data:${mime};base64,${data.base64}`,
      };
    } catch (e) {
      toasts.error(errorMessage(e));
    } finally {
      previewLoadingId = null;
    }
  }

  function pickCertFile(certId: number) {
    uploadCertId = certId;
    certFileInput?.click();
  }

  function readFileAsDataURL(file: File): Promise<string> {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(String(reader.result ?? ""));
      reader.onerror = () => reject(new Error("Could not read the selected file."));
      reader.readAsDataURL(file);
    });
  }

  async function onCertFilePicked(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    const file = input.files?.[0];
    const certId = uploadCertId;
    input.value = "";
    uploadCertId = null;
    if (!file || certId == null) return;
    if (file.size > 25 * 1024 * 1024) {
      toasts.error("Attachment is larger than the 25 MB limit.");
      return;
    }
    const isPdf = file.type === "application/pdf" || file.name.toLowerCase().endsWith(".pdf");
    if (!file.type.startsWith("image/") && !isPdf) {
      toasts.error("Certificate attachment must be an image or PDF.");
      return;
    }
    uploadingCertId = certId;
    try {
      const dataUrl = await readFileAsDataURL(file);
      await SkillsService.SetCertificateAttachment(certId, file.name, file.type || (isPdf ? "application/pdf" : ""), dataUrl);
      toasts.success(`Attached ${file.name}`);
      await load(true);
    } catch (err) {
      toasts.error(errorMessage(err));
    } finally {
      uploadingCertId = null;
    }
  }

  function externalHref(url: string): string {
    const u = (url || "").trim();
    if (/^https?:\/\//i.test(u)) return u;
    return "";
  }

  function archivedDay(rfc: string): string {
    if (!rfc) return "";
    const d = new Date(rfc);
    if (isNaN(d.getTime())) return "";
    return formatDay(formatISODate(d), true);
  }
</script>

<div class="mb-6">
  <nav class="mb-2 text-[12px] text-muted" aria-label="Breadcrumb">
    <button class="inline-flex min-h-8 min-w-8 -ml-1 items-center rounded px-1 transition hover:text-ink" onclick={onBack}>Skills</button>
    <span class="mx-1.5">/</span>
    <span class="text-ink2">{skill?.name ?? "Skill"}</span>
  </nav>

  {#if loading && !detail}
    <div class="space-y-4">
      <div class="h-14 w-2/3 animate-pulse rounded-lg bg-surface2"></div>
      <div class="grid gap-5 lg:grid-cols-5">
        <div class="card h-72 animate-pulse bg-surface2/40 lg:col-span-3"></div>
        <div class="card h-72 animate-pulse bg-surface2/40 lg:col-span-2"></div>
      </div>
    </div>
  {:else if error && !detail}
    <section class="card flex flex-wrap items-center justify-between gap-3 border-bad/30 p-5">
      <p class="text-[13px] text-ink">Could not load skill: {error}</p>
      <div class="flex items-center gap-2">
        <button class="btn-secondary btn-sm" onclick={() => load()}>Try again</button>
        <button class="btn-ghost" onclick={onBack}><ArrowLeft size={14} /> All skills</button>
      </div>
    </section>
  {:else if skill}
    <div class="flex flex-col gap-4 min-[900px]:flex-row min-[900px]:flex-wrap min-[900px]:items-start min-[900px]:justify-between">
      <div class="flex min-w-0 items-start gap-3 min-[900px]:flex-1">
        <span
          class="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl {skill.archivedAt ? 'grayscale' : ''}"
          style="background:{skillTint(skill.color)};color:{skill.color}"
        >
          <Icon size={23} />
        </span>
        <div class="min-w-0">
          <div class="flex flex-wrap items-center gap-2">
            <h1 class="page-title !text-[24px]">{skill.name}</h1>
            <span class={skill.archivedAt ? "chip-neutral" : statusMeta.chip}>{skill.archivedAt ? "Archived" : statusMeta.label}</span>
            <span class="chip-violet">{skill.category}</span>
            {#if skill.level > 0}<span class="chip-neutral num">Lv {skill.level}</span>{/if}
          </div>
          <div class="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[12px] text-muted">
            {#if skill.startDate}
              <span class="inline-flex items-center gap-1"><CalendarDays size={12} /> Started {formatDay(skill.startDate, true)}</span>
            {/if}
            {#if skill.targetDate}
              <span
                class="inline-flex items-center gap-1 {targetInfo.tone === 'bad' ? 'text-bad' : targetInfo.tone === 'warn' ? 'text-warn' : ''}"
                title={targetInfo.hint}
              >
                <Target size={12} /> Target {formatDay(skill.targetDate, true)}{targetInfo.hint && skill.progress < 100 ? ` · ${targetInfo.hint}` : ""}
              </span>
            {/if}
            <span class="inline-flex items-center gap-1"><Clock size={12} /> {lastLoggedLabel(skill)}</span>
          </div>
          {#if (skill.tags ?? []).length > 0}
            <div class="mt-2 flex flex-wrap gap-1.5">
              {#each skill.tags ?? [] as t (t)}
                <span class="rounded bg-surface2 px-1.5 py-0.5 text-[10.5px] text-muted">#{t}</span>
              {/each}
            </div>
          {/if}
        </div>
      </div>
      <div class="flex flex-wrap items-center gap-2 min-[900px]:shrink-0">
        <button class="btn-secondary !h-8 !px-2.5" title="Refresh" aria-label="Refresh" onclick={() => load(true)} disabled={refreshing}>
          <RefreshCw size={13} class={refreshing ? "animate-spin" : ""} />
        </button>
        <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={() => (showEdit = true)}>
          <Pencil size={13} /> Edit
        </button>
        <button class="btn-secondary !h-8 !px-2.5 !text-xs" onclick={toggleArchived} disabled={archiving}>
          {#if skill.archivedAt}<ArchiveRestore size={13} /> Restore{:else}<Archive size={13} /> Archive{/if}
        </button>
        <button class="btn-secondary !h-8 !px-2.5 !text-xs !text-bad hover:!border-bad/40 hover:!bg-badsoft" onclick={askDeleteSkill}>
          <Trash2 size={13} /> Delete
        </button>
      </div>
    </div>

    {#if skill.archivedAt}
      <p class="mt-4 flex items-center gap-2 rounded-lg border border-line bg-surface2/60 px-3 py-2 text-[12px] text-ink2">
        <Archive size={13} class="shrink-0 text-muted" />
        This skill is archived{skill.archivedAt ? ` (${archivedDay(skill.archivedAt)})` : ""}. Restore it to log new practice or progress.
      </p>
    {/if}

    <div class="mt-5 grid gap-5 lg:grid-cols-5">
      <!-- Left column -->
      <div class="space-y-5 lg:col-span-3">
        <!-- Progress and logging -->
        <section class="card p-5">
          <div class="flex flex-wrap items-center gap-5">
            <ProgressRing value={skill.progress} size={96} stroke={8} color={skill.archivedAt ? "var(--muted)" : skill.color} sublabel="done" />
            <div class="min-w-0 flex-1">
              <div class="eyebrow">Progress</div>
              <div class="mt-1 flex flex-wrap items-baseline gap-x-2 gap-y-1">
                <span class="num text-[22px] font-semibold leading-none text-ink">{skill.progress}%</span>
                <span class="text-[12px] text-muted">complete</span>
                {#if skill.level > 0}<span class="chip-violet">Level {skill.level}</span>{/if}
              </div>
              <div class="mt-3 grid grid-cols-2 gap-x-4 gap-y-2 text-[11.5px] sm:grid-cols-3">
                <div>
                  <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Practice</div>
                  <div class="num mt-0.5 font-semibold text-ink">{formatMinutes(skill.totalMinutes)}</div>
                </div>
                <div>
                  <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Logs</div>
                  <div class="num mt-0.5 font-semibold text-ink">{skill.logCount}</div>
                </div>
                <div>
                  <div class="text-[10px] font-semibold uppercase tracking-[0.1em] text-muted">Goals</div>
                  <div class="num mt-0.5 font-semibold text-ink">{skill.goalDoneCount}/{skill.goalCount}</div>
                </div>
              </div>
            </div>
          </div>

          <div class="mt-5 border-t border-line pt-4">
            {#if skill.archivedAt}
              <p class="text-[12px] text-muted">Restore this skill to log practice and update progress.</p>
            {:else}
              <form class="space-y-3" onsubmit={submitLog}>
                <div class="flex items-center gap-2">
                  <TrendingUp size={14} class="text-violet" />
                  <h2 class="text-[13px] font-semibold tracking-[-0.01em]">Log practice</h2>
                </div>
                <div class="grid gap-3 sm:grid-cols-2">
                  <div>
                    <label class="label" for="log-date">Date</label>
                    <input id="log-date" type="date" class="input !h-9" aria-label="Practice date" max={today} bind:value={logDate} />
                  </div>
                  <div>
                    <label class="label" for="log-minutes">Minutes practiced</label>
                    <input id="log-minutes" type="number" min="0" max="10000" step="1" class="input !h-9" aria-label="Minutes practiced" bind:value={logMinutes} />
                  </div>
                </div>
                <div>
                  <div class="flex items-center justify-between gap-3">
                    <label class="label !mb-0" for="log-progress">Set progress</label>
                    <div class="flex items-center gap-2">
                      <span class="num text-[11px] text-muted">{skill.progress}% →</span>
                      <span class="num text-[13px] font-semibold text-ink">{logTargetProgress}%</span>
                      {#if logDelta !== 0}
                        <span class="chip-violet num">{logDelta > 0 ? "+" : ""}{logDelta}%</span>
                      {/if}
                    </div>
                  </div>
                  <input
                    id="log-progress"
                    type="range"
                    aria-label="Set progress"
                    min="0"
                    max="100"
                    step="1"
                    class="mt-2 h-8 w-full accent-[var(--violet)]"
                    bind:value={logTargetProgress}
                    oninput={() => (logTouched = true)}
                  />
                  {#if logDelta !== 0}
                    <button
                      type="button"
                      class="mt-1 inline-flex min-h-8 items-center text-[11px] text-muted underline-offset-2 hover:text-ink hover:underline"
                      onclick={() => {
                        logTargetProgress = skill.progress;
                        logTouched = false;
                      }}
                    >
                      Reset progress change
                    </button>
                  {/if}
                </div>
                <div>
                  <label class="label" for="log-note">Note (optional)</label>
                  <textarea
                    id="log-note"
                    class="input min-h-[64px] resize-y !py-2"
                    bind:value={logNote}
                    placeholder="What did you practice? What clicked or felt hard?"
                  ></textarea>
                </div>
                {#if logError}
                  <p class="rounded-lg border border-bad/30 bg-badsoft px-3 py-2 text-[12px] text-bad">{logError}</p>
                {/if}
                <div class="flex items-center justify-between gap-3">
                  <p class="text-[11px] text-muted">Logging updates the skill's progress and adds to the timeline.</p>
                  <button class="btn-accent btn-sm shrink-0" type="submit" disabled={logBusy}>
                    <Plus size={13} /> {logBusy ? "Saving…" : "Log progress"}
                  </button>
                </div>
              </form>
            {/if}
          </div>
        </section>

        {#if skill.descriptionMd}
          <section class="card p-5">
            <div class="eyebrow mb-2">Description</div>
            <MarkdownView content={skill.descriptionMd} />
          </section>
        {/if}

        <!-- Goals -->
        <section class="card">
          <div class="flex items-center justify-between gap-3 border-b border-line px-5 py-3.5">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.violet}"><ListChecks size={15} /></span>
              <h2 class="text-sm font-semibold tracking-[-0.01em]">Goals & milestones</h2>
              {#if goals.length > 0}
                <span class="chip-neutral num">{skill.goalDoneCount}/{goals.length}</span>
              {/if}
            </div>
            <button class="btn-secondary btn-sm" onclick={() => (goalModal = { goal: null })}>
              <Plus size={13} /> Add goal
            </button>
          </div>
          {#if goals.length === 0}
            <p class="px-5 py-6 text-center text-[13px] text-muted">No goals yet. Break this skill into concrete milestones.</p>
          {:else}
            {#if goals.length > 0 && activeGoals === 0}
              <p class="border-b border-line bg-oksoft/50 px-5 py-2 text-[11.5px] text-ok">All goals are done. Nice work!</p>
            {/if}
            <div>
              {#each goals as g (g.id)}
                {@const due = g.dueDate ? dueInfo(g.dueDate, today, g.done) : null}
                <div class="group flex items-start gap-3 border-b border-line px-4 py-2.5 last:border-b-0">
                  <button
                    class="-ml-1 mt-0 flex h-8 w-8 shrink-0 items-center justify-center rounded-md text-muted transition hover:border-violet hover:text-violet"
                    aria-label={g.done ? `Mark ${g.title} not done` : `Mark ${g.title} done`}
                    aria-pressed={g.done}
                    disabled={goalBusyId === g.id}
                    onclick={() => void toggleGoal(g)}
                  >
                    {#if g.done}
                      <CircleCheck size={18} class="text-ok" />
                    {:else}
                      <Circle size={18} />
                    {/if}
                  </button>
                  <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-center gap-2">
                      <span class="text-[13px] font-medium {g.done ? 'text-muted line-through' : 'text-ink'}">{g.title}</span>
                      {#if due && g.dueDate}
                        <span class="{dueChipClass(due)} num">{due.label}</span>
                      {/if}
                    </div>
                  </div>
                  <div class="flex shrink-0 items-center gap-0.5 opacity-100 transition min-[900px]:opacity-0 min-[900px]:focus-within:opacity-100 min-[900px]:group-hover:opacity-100">
                    <button class="btn-ghost !h-8 !w-8 !px-0" title="Edit goal" aria-label={`Edit goal ${g.title}`} onclick={() => (goalModal = { goal: g })}>
                      <Pencil size={12} />
                    </button>
                    <button class="btn-ghost !h-8 !w-8 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete goal" aria-label={`Delete goal ${g.title}`} onclick={() => askDeleteGoal(g)}>
                      <Trash2 size={12} />
                    </button>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </section>

        <!-- Resources -->
        <section class="card">
          <div class="flex items-center justify-between gap-3 border-b border-line px-5 py-3.5">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.info}"><BookOpen size={15} /></span>
              <h2 class="text-sm font-semibold tracking-[-0.01em]">Resources</h2>
              {#if resources.length > 0}<span class="chip-neutral num">{resources.length}</span>{/if}
            </div>
            <button class="btn-secondary btn-sm" onclick={() => (resourceModal = { resource: null })}>
              <Plus size={13} /> Add resource
            </button>
          </div>
          {#if resources.length === 0}
            <p class="px-5 py-6 text-center text-[13px] text-muted">No resources yet. Save links, books, courses and docs here.</p>
          {:else}
            <div>
              {#each resources as r (r.id)}
                {@const kind = resourceKindMeta(r.kind)}
                {@const rstatus = resourceStatusMeta(r.status)}
                {@const KIcon = kind.icon}
                {@const href = externalHref(r.url)}
                <div class="group flex items-start gap-3 border-b border-line px-4 py-3 last:border-b-0">
                  <span class="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-line bg-surface2/60 text-muted">
                    <KIcon size={15} />
                  </span>
                  <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
                      {#if href}
                        <a
                          class="inline-flex items-center gap-1 text-[13px] font-medium text-ink underline-offset-2 hover:text-accent hover:underline"
                          {href}
                          target="_blank"
                          rel="noopener noreferrer"
                          title={r.url}
                        >
                          {r.title} <ExternalLink size={11} class="shrink-0 text-muted" />
                        </a>
                      {:else}
                        <span class="text-[13px] font-medium text-ink">{r.title}</span>
                      {/if}
                      <span class={rstatus.chip}>{rstatus.label}</span>
                      <span class="chip-neutral">{kind.label}</span>
                    </div>
                    {#if r.url && !href}
                      <p class="mt-0.5 truncate text-[11px] text-muted">{r.url}</p>
                    {/if}
                    {#if r.notes}
                      <p class="mt-1 whitespace-pre-wrap text-[12px] leading-relaxed text-ink2">{r.notes}</p>
                    {/if}
                  </div>
                  <div class="flex shrink-0 items-center gap-0.5 opacity-100 transition min-[900px]:opacity-0 min-[900px]:focus-within:opacity-100 min-[900px]:group-hover:opacity-100">
                    <button class="btn-ghost !h-8 !w-8 !px-0" title="Edit resource" aria-label={`Edit resource ${r.title}`} onclick={() => (resourceModal = { resource: r })}>
                      <Pencil size={12} />
                    </button>
                    <button class="btn-ghost !h-8 !w-8 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete resource" aria-label={`Delete resource ${r.title}`} onclick={() => askDeleteResource(r)}>
                      <Trash2 size={12} />
                    </button>
                  </div>
                </div>
              {/each}
            </div>
          {/if}
        </section>

        <!-- Certificates -->
        <section class="card">
          <div class="flex items-center justify-between gap-3 border-b border-line px-5 py-3.5">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.violet}"><Award size={15} /></span>
              <h2 class="text-sm font-semibold tracking-[-0.01em]">Certificates</h2>
              {#if certificates.length > 0}<span class="chip-neutral num">{certificates.length}</span>{/if}
            </div>
            <button class="btn-secondary btn-sm" onclick={() => (certModal = { cert: null })}>
              <Plus size={13} /> Add certificate
            </button>
          </div>
          {#if certificates.length === 0}
            <p class="px-5 py-6 text-center text-[13px] text-muted">
              No certificates yet. Add proof of completion and attach an image or PDF.
            </p>
          {:else}
            <div class="grid gap-3 p-4 sm:grid-cols-2">
              {#each certificates as c (c.id)}
                {@const val = certificateValidity(c)}
                {@const href = externalHref(c.url)}
                <div class="rounded-lg border border-line bg-surface2/25 p-3">
                  <div class="flex items-start justify-between gap-2">
                    <div class="min-w-0">
                      <div class="flex items-start gap-2">
                        <span class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg {toneTiles.violet}"><Award size={14} /></span>
                        <div class="min-w-0">
                          <h3 class="text-[13px] font-semibold leading-snug text-ink">{c.title}</h3>
                          {#if c.issuer}<div class="mt-0.5 text-[11.5px] text-muted">{c.issuer}</div>{/if}
                        </div>
                      </div>
                    </div>
                    <div class="flex shrink-0 items-center gap-0.5">
                      <button class="btn-ghost !h-8 !w-8 !px-0" title="Edit certificate" aria-label={`Edit certificate ${c.title}`} onclick={() => (certModal = { cert: c })}>
                        <Pencil size={12} />
                      </button>
                      <button class="btn-ghost !h-8 !w-8 !px-0 hover:!bg-badsoft hover:!text-bad" title="Delete certificate" aria-label={`Delete certificate ${c.title}`} onclick={() => askDeleteCertificate(c)}>
                        <Trash2 size={12} />
                      </button>
                    </div>
                  </div>

                  <div class="mt-2.5 flex flex-wrap items-center gap-1.5">
                    <span class={val.tone === "bad" ? "chip-bad" : val.tone === "warn" ? "chip-warn" : c.expiresOn ? "chip-ok" : "chip-neutral"}>
                      {#if val.tone === "bad" || val.tone === "warn"}<TriangleAlert size={11} />{/if}
                      {val.label}
                    </span>
                    {#if c.issuedOn}<span class="chip-neutral num">Issued {formatDay(c.issuedOn, true)}</span>{/if}
                  </div>

                  {#if c.credentialId}
                    <div class="mt-2 text-[11px] text-muted">
                      Credential <span class="font-mono text-[11px] text-ink2">{c.credentialId}</span>
                    </div>
                  {/if}

                  {#if href}
                    <a
                      class="mt-1 inline-flex items-center gap-1 text-[11.5px] text-accent underline-offset-2 hover:underline"
                      {href}
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      Verify credential <ExternalLink size={11} />
                    </a>
                  {/if}

                  <div class="mt-3 border-t border-line pt-2.5">
                    {#if c.attachmentId > 0}
                      <div class="flex flex-wrap items-center gap-1.5">
                        <div class="inline-flex min-w-0 max-w-full flex-1 items-center overflow-hidden rounded-md border border-line bg-surface">
                          <button
                            class="inline-flex min-w-0 items-center gap-1.5 px-2 py-1 text-[11px] text-ink2 transition hover:bg-surface2 hover:text-ink"
                            title={c.attachmentPending ? `Ready to sync — click to download ${c.attachmentFileName}` : `Preview ${c.attachmentFileName}`}
                            onclick={() => void openCertAttachment(c)}
                          >
                            {#if previewLoadingId === c.id}
                              <LoaderCircle size={12} class="shrink-0 animate-spin" />
                            {:else}
                              <Paperclip size={12} class="shrink-0 text-muted" />
                            {/if}
                            <span class="truncate">{c.attachmentFileName || "Attachment"}</span>
                            {#if c.attachmentPending}<span class="shrink-0 rounded bg-tealsoft px-1 py-0.5 text-[9px] font-semibold uppercase tracking-wide text-teal">ready to sync</span>{/if}
                            {#if c.attachmentSize > 0}<span class="shrink-0 text-[10px] text-muted">{formatBytes(c.attachmentSize)}</span>{/if}
                          </button>
                          <button
                            class="flex h-8 w-8 shrink-0 items-center justify-center border-l border-line text-muted transition hover:bg-badsoft hover:text-bad"
                            title="Remove attachment"
                            aria-label={`Remove attachment from ${c.title}`}
                            onclick={() => askRemoveAttachment(c)}
                          >
                            <X size={12} />
                          </button>
                        </div>
                        <button
                          class="btn-ghost !h-8 !px-2 !text-[11px]"
                          title="Replace attachment"
                          onclick={() => pickCertFile(c.id)}
                          disabled={uploadingCertId === c.id}
                        >
                          {#if uploadingCertId === c.id}<LoaderCircle size={12} class="animate-spin" />{:else}<Upload size={12} />{/if}
                          Replace
                        </button>
                      </div>
                    {:else}
                      <button
                        class="btn-secondary !h-8 !px-2.5 !text-[11px]"
                        title="Attach an image or PDF"
                        onclick={() => pickCertFile(c.id)}
                        disabled={uploadingCertId === c.id}
                      >
                        {#if uploadingCertId === c.id}<LoaderCircle size={12} class="animate-spin" />{:else}<Paperclip size={12} />{/if}
                        {uploadingCertId === c.id ? "Uploading…" : "Attach image or PDF"}
                      </button>
                    {/if}
                  </div>
                </div>
              {/each}
            </div>
            <p class="border-t border-line px-5 py-2.5 text-[11px] text-muted">
              Attachments can be images or PDF files up to 25 MB. Expiring certificates are flagged 30 days before expiry.
            </p>
          {/if}
        </section>
      </div>

      <!-- Right column -->
      <div class="space-y-5 lg:col-span-2">
        <!-- Weekly minutes chart -->
        <section class="card">
          <div class="flex items-center justify-between gap-3 border-b border-line px-5 py-3.5">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.violet}"><TrendingUp size={15} /></span>
              <h2 class="text-sm font-semibold tracking-[-0.01em]">Minutes per week</h2>
            </div>
            <span class="text-[11px] text-muted">{formatMinutes(weeksTotal)} in 8 wks</span>
          </div>
          <div class="px-5 pb-4 pt-5">
            <div class="flex h-32 items-end gap-2">
              {#each weekBars as b (b.start)}
                <div class="flex h-full min-w-0 flex-1 flex-col items-center justify-end gap-1.5" title={`Week of ${formatDay(b.start, true)}: ${formatMinutes(b.minutes)} across ${b.logs} ${b.logs === 1 ? "log" : "logs"}`}>
                  <span class="num text-[10px] font-medium {b.minutes > 0 ? 'text-ink2' : 'text-muted'}">{b.minutes > 0 ? b.minutes : ""}</span>
                  <div class="flex h-[84px] w-full items-end justify-center">
                    <div
                      class="w-full max-w-[28px] rounded-t-[4px] transition-all {b.minutes === 0 ? 'bg-surface2' : ''}"
                      style="height:{barHeight(b.minutes)}%;{b.minutes > 0 ? `background:${b.current ? skill.color : skillTint(skill.color, '99')};` : ''}"
                    ></div>
                  </div>
                  <span class="truncate text-[10px] {b.current ? 'font-semibold text-ink2' : 'text-muted'}">{b.current ? "This wk" : b.label}</span>
                </div>
              {/each}
            </div>
            {#if logs.length === 0}
              <p class="mt-3 text-center text-[11.5px] text-muted">Log practice to see your weekly minutes chart.</p>
            {/if}
          </div>
        </section>

        <!-- Timeline -->
        <section class="card">
          <div class="flex items-center justify-between gap-3 border-b border-line px-5 py-3.5">
            <div class="flex items-center gap-2">
              <span class="flex h-7 w-7 items-center justify-center rounded-lg {toneTiles.info}"><Clock size={15} /></span>
              <h2 class="text-sm font-semibold tracking-[-0.01em]">Progress timeline</h2>
              {#if logs.length > 0}<span class="chip-neutral num">{logs.length}</span>{/if}
            </div>
          </div>
          {#if logs.length === 0}
            <p class="px-5 py-8 text-center text-[13px] text-muted">No progress logs yet. Use Log practice to add your first entry.</p>
          {:else}
            <div class="max-h-[560px] overflow-y-auto">
              {#each logs as l (l.id)}
                <div class="group flex items-start gap-2.5 border-b border-line px-4 py-3 last:border-b-0">
                  <span
                    class="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-line"
                    style="background:{skillTint(skill.color, '1c')};color:{skill.color}"
                  >
                    {#if l.progressDelta !== 0}<TrendingUp size={13} />{:else}<Clock size={13} />{/if}
                  </span>
                  <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
                      <span class="text-[12px] font-semibold text-ink">{formatDay(l.date, l.date.slice(0, 4) !== today.slice(0, 4))}</span>
                      {#if l.progressDelta !== 0}
                        <span class="num rounded px-1.5 py-0.5 text-[10.5px] font-semibold {l.progressDelta > 0 ? 'bg-violetsoft text-violet' : 'bg-warnsoft text-warn'}">
                          {l.progressDelta > 0 ? "+" : ""}{l.progressDelta}%
                        </span>
                      {/if}
                      {#if l.minutes > 0}
                        <span class="num inline-flex items-center gap-1 text-[11px] text-muted"><Clock size={11} /> {formatMinutes(l.minutes)}</span>
                      {/if}
                    </div>
                    {#if l.note}
                      <p class="mt-1 whitespace-pre-wrap text-[12px] leading-relaxed text-ink2">{l.note}</p>
                    {/if}
                  </div>
                  <button
                    class="btn-ghost !h-8 !w-8 !shrink-0 !px-0 opacity-100 transition hover:!bg-badsoft hover:!text-bad min-[900px]:opacity-0 min-[900px]:focus-within:opacity-100 min-[900px]:group-hover:opacity-100"
                    title="Delete log"
                    aria-label={`Delete progress log ${l.date}`}
                    onclick={() => askDeleteLog(l.id, l.date)}
                  >
                    <Trash2 size={12} />
                  </button>
                </div>
              {/each}
            </div>
          {/if}
        </section>

        {#if (detail?.activities ?? []).length > 0}
          <section class="card p-4">
            <div class="eyebrow mb-2">Recent activity</div>
            <div class="space-y-1.5">
              {#each (detail?.activities ?? []).slice(0, 8) as a (a.id)}
                <div class="flex items-start gap-2 text-[11.5px]">
                  <Check size={12} class="mt-0.5 shrink-0 text-muted" />
                  <span class="min-w-0 flex-1 text-ink2">{a.message}</span>
                  <span class="num shrink-0 text-[10.5px] text-muted">{a.createdAt ? formatDay(a.createdAt.slice(0, 10), true) : ""}</span>
                </div>
              {/each}
            </div>
          </section>
        {/if}
      </div>
    </div>

    <input
      bind:this={certFileInput}
      type="file"
      accept="image/*,.pdf,application/pdf"
      class="hidden"
      aria-label="Choose certificate attachment"
      onchange={onCertFilePicked}
    />

    {#if showEdit}
      <SkillFormModal skill={skill} onclose={() => (showEdit = false)} onsaved={() => void load(true)} />
    {/if}
    {#if goalModal}
      <SkillGoalModal
        skillId={skill.id}
        goal={goalModal.goal}
        onclose={() => (goalModal = null)}
        onsaved={() => void load(true)}
      />
    {/if}
    {#if resourceModal}
      <SkillResourceModal
        skillId={skill.id}
        resource={resourceModal.resource}
        onclose={() => (resourceModal = null)}
        onsaved={() => void load(true)}
      />
    {/if}
    {#if certModal}
      <SkillCertificateModal
        skillId={skill.id}
        cert={certModal.cert}
        onclose={() => (certModal = null)}
        onsaved={() => void load(true)}
      />
    {/if}
    {#if confirm}
      <ConfirmDialog
        title={confirm.title}
        message={confirm.message}
        confirmLabel={confirm.confirmLabel}
        busy={confirmBusy}
        onclose={() => {
          if (!confirmBusy) confirm = null;
        }}
        onconfirm={runConfirm}
      />
    {/if}
    {#if preview}
      <Modal title={preview.fileName} subtitle={preview.mime} onclose={() => (preview = null)} wide>
        <div class="space-y-3">
          {#if preview.mime.startsWith("image/")}
            <div class="flex max-h-[60vh] items-center justify-center overflow-auto rounded-lg border border-line bg-surface2/50 p-2">
              <img src={preview.dataUrl} alt={preview.fileName} class="max-h-[56vh] max-w-full rounded object-contain" />
            </div>
          {:else if preview.mime === "application/pdf" || preview.fileName.toLowerCase().endsWith(".pdf")}
            <iframe
              title={preview.fileName}
              src={preview.dataUrl}
              sandbox=""
              referrerpolicy="no-referrer"
              class="h-[60vh] w-full rounded-lg border border-line bg-white"
            ></iframe>
          {:else}
            <p class="rounded-lg border border-line bg-surface2/50 px-3 py-4 text-[12.5px] leading-relaxed text-muted">
              This file type cannot be previewed inside Persona. Use the download link below to open or save it.
            </p>
          {/if}
          <div class="flex flex-wrap items-center justify-between gap-2">
            <a class="btn-secondary" href={preview.dataUrl} download={preview.fileName}>Download</a>
            <button class="btn-secondary" onclick={() => (preview = null)}>Close</button>
          </div>
        </div>
      </Modal>
    {/if}
  {/if}
</div>
