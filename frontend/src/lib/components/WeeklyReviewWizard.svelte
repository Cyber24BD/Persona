<script lang="ts">
  import Modal from "./Modal.svelte";
  import MarkdownView from "./MarkdownView.svelte";
  import { analysis } from "../stores/analysis.svelte";
  import { app } from "../stores/app.svelte";
  import type { WeeklyReview, WeeklyReviewInput } from "../../../bindings/persona/internal/analysis/models";
  import { toasts } from "../toast.svelte";
  import {
    ArrowLeft,
    ArrowRight,
    CalendarCheck,
    Check,
    ChevronLeft,
    ChevronRight,
    Download,
    Loader2,
    Minus,
    Save,
    Sparkles,
    Star,
    TrendingDown,
    TrendingUp,
  } from "lucide-svelte";

  const steps = [
    { id: 0, label: "Snapshot", hint: "See the week at a glance" },
    { id: 1, label: "Reflect", hint: "Wins, challenges and lessons" },
    { id: 2, label: "Plan", hint: "Next week and habits/goals" },
    { id: 3, label: "Preview & save", hint: "Review and keep it" },
  ];

  function blankForm(weekStart = ""): WeeklyReviewInput {
    return {
      weekStart,
      rating: 0,
      wins: "",
      challenges: "",
      lessons: "",
      nextFocus: "",
      habitPlan: "",
      goalPlan: "",
      gratitude: "",
    };
  }

  function fromReview(r: WeeklyReview): WeeklyReviewInput {
    return {
      weekStart: r.weekStart,
      rating: r.rating ?? 0,
      wins: r.wins ?? "",
      challenges: r.challenges ?? "",
      lessons: r.lessons ?? "",
      nextFocus: r.nextFocus ?? "",
      habitPlan: r.habitPlan ?? "",
      goalPlan: r.goalPlan ?? "",
      gratitude: r.gratitude ?? "",
    };
  }

  let step = $state(0);
  let form = $state<WeeklyReviewInput>(blankForm());
  let loadedKey = $state("");
  let loadedWeek = $state("");

  const review = $derived(analysis.review);

  $effect(() => {
    const r = analysis.review;
    if (!r) return;
    const key = `${r.weekStart}|${r.updatedAt}`;
    if (key === loadedKey) return;
    const weekChanged = loadedWeek !== "" && loadedWeek !== r.weekStart;
    loadedKey = key;
    loadedWeek = r.weekStart;
    form = fromReview(r);
    if (weekChanged) step = 0;
  });

  function promptFor(key: string) {
    return review?.prompts?.find((p) => p.key === key) ?? null;
  }

  function metricDelta(current: number, previous: number, digits = 0, suffix = ""): { diff: number; text: string; tone: "ok" | "bad" | "flat" } {
    const diff = current - previous;
    const rounded = Number(diff.toFixed(digits));
    const sign = rounded > 0 ? "+" : "";
    const text = rounded === 0 ? `No change${suffix}` : `${sign}${rounded.toFixed(digits)}${suffix}`;
    return { diff: rounded, text, tone: rounded > 0 ? "ok" : rounded < 0 ? "bad" : "flat" };
  }

  const comparison = $derived.by(() => {
    const r = review;
    if (!r) return [];
    const s = r.stats;
    const p = r.previousStats;
    return [
      { label: "Tasks completed", current: String(s.tasksCompleted), prev: String(p.tasksCompleted), delta: metricDelta(s.tasksCompleted, p.tasksCompleted, 0) },
      { label: "Habit rate", current: `${s.habitRate}%`, prev: `${p.habitRate}%`, delta: metricDelta(s.habitRate, p.habitRate, 0, "%") },
      { label: "Average mood", current: `${(s.averageMood ?? 0).toFixed(1)}/5`, prev: `${(p.averageMood ?? 0).toFixed(1)}/5`, delta: metricDelta(s.averageMood ?? 0, p.averageMood ?? 0, 1) },
      { label: "Journal days", current: String(s.journalEntries), prev: String(p.journalEntries), delta: metricDelta(s.journalEntries, p.journalEntries, 0) },
      { label: "Avg energy", current: `${(s.averageEnergy ?? 0).toFixed(1)}/5`, prev: `${(p.averageEnergy ?? 0).toFixed(1)}/5`, delta: metricDelta(s.averageEnergy ?? 0, p.averageEnergy ?? 0, 1) },
      { label: "Goals done", current: String(s.goalsCompleted), prev: String(p.goalsCompleted), delta: metricDelta(s.goalsCompleted, p.goalsCompleted, 0) },
    ];
  });

  function previewMarkdown(r: WeeklyReview, f: WeeklyReviewInput): string {
    const out: string[] = [];
    out.push(`# Weekly review — ${r.weekStart} to ${r.weekEnd}`);
    if (f.rating > 0) out.push(`**Rating:** ${f.rating}/5`);
    const sections: [string, string][] = [
      ["Wins", f.wins],
      ["Challenges", f.challenges],
      ["Lessons", f.lessons],
      ["Next week focus", f.nextFocus],
      ["Habit plan", f.habitPlan],
      ["Goal plan", f.goalPlan],
      ["Gratitude", f.gratitude],
    ];
    let any = false;
    for (const [title, body] of sections) {
      if (!body.trim()) continue;
      any = true;
      out.push(`## ${title}\n\n${body.trim()}`);
    }
    if (!any) out.push("_No reflection fields are filled in yet._");
    const s = r.stats;
    out.push(
      `## Stats snapshot\n\n- Tasks completed: ${s.tasksCompleted}\n- Habits: ${s.habitChecksDone}/${s.habitChecksTotal} checks (${s.habitRate}%)\n- Journal: ${s.journalEntries} entries, avg mood ${(s.averageMood ?? 0).toFixed(1)}/5${
        s.goalsActive > 0 || s.goalsCompleted > 0 ? `\n- Goals: ${s.goalsActive} active, ${s.goalsCompleted} completed in range` : ""
      }`,
    );
    return out.join("\n\n");
  }

  const previewMd = $derived(review ? previewMarkdown(review, form) : "");

  function ratingWord(n: number): string {
    if (n <= 0) return "Not rated yet";
    return ["", "Rough week", "Tough week", "Solid week", "Good week", "Great week"][n] ?? "";
  }

  const canGoNext = $derived(step < 3);

  function next() {
    if (step < 3) step++;
  }
  function back() {
    if (step > 0) step--;
  }

  async function applyAIDraft() {
    const d = await analysis.draftReview(review?.weekStart ?? "");
    if (!d) return;
    form = {
      ...form,
      wins: d.wins || form.wins,
      challenges: d.challenges || form.challenges,
      lessons: d.lessons || form.lessons,
      nextFocus: d.nextFocus || form.nextFocus,
      habitPlan: d.habitPlan || form.habitPlan,
      goalPlan: d.goalPlan || form.goalPlan,
      gratitude: d.gratitude || form.gratitude,
    };
    toasts.info("Draft applied — edit anything before saving");
  }

  async function saveReview() {
    if (!review) return;
    const saved = await analysis.saveReview({ ...form, weekStart: review.weekStart });
    if (saved) {
      form = fromReview(saved);
      step = 3;
    }
  }

  async function exportSaved() {
    if (!review?.reportId) {
      toasts.info("Save the review first to export it");
      return;
    }
    await analysis.exportReport(review.reportId);
  }

  function openUpdates() {
    analysis.closeReview();
    app.navigate("updates");
  }
</script>

<Modal
  title="Weekly review"
  subtitle="A guided look back at the week, then a plan for the next one. Answers are saved locally and appear in Updates."
  onclose={() => analysis.closeReview()}
  wide
>
  <div class="space-y-4">
    <!-- Step indicator -->
    <ol class="grid grid-cols-2 gap-1.5 sm:grid-cols-4" aria-label="Weekly review steps">
      {#each steps as s (s.id)}
        <li>
          <button
            type="button"
            class="flex w-full items-center gap-2 rounded-lg border px-2.5 py-2 text-left transition
              {step === s.id ? 'border-accent bg-accentsoft text-ink' : s.id < step ? 'border-line bg-surface2/40 text-ink2' : 'border-line bg-surface text-muted hover:text-ink'}"
            onclick={() => (step = s.id)}
            aria-current={step === s.id ? "step" : undefined}
            disabled={!review && s.id > 0}
          >
            <span class="grid h-5 w-5 shrink-0 place-items-center rounded-full text-[10px] font-semibold {step === s.id ? 'bg-accent text-white' : s.id < step ? 'bg-ok text-white' : 'bg-surface2 text-muted'}">
              {#if s.id < step}<Check size={11} />{:else}{s.id + 1}{/if}
            </span>
            <span class="min-w-0">
              <span class="block truncate text-[11.5px] font-semibold">{s.label}</span>
              <span class="hidden truncate text-[10px] text-muted sm:block">{s.hint}</span>
            </span>
          </button>
        </li>
      {/each}
    </ol>

    {#if analysis.reviewLoading && !review}
      <div class="flex items-center gap-2 rounded-lg border border-line bg-surface2/40 px-3 py-6 text-xs text-muted">
        <Loader2 size={14} class="animate-spin" /> Loading this week's numbers…
      </div>
    {:else if analysis.reviewError && !review}
      <div class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{analysis.reviewError}</div>
    {:else if review}
      <!-- Week navigation -->
      <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-line bg-surface2/30 px-2.5 py-2">
        <div class="flex items-center gap-1.5">
          <button class="icon-btn !h-8 !w-8" aria-label="Previous week" title="Previous week" onclick={() => void analysis.shiftReviewWeek(-7)} disabled={analysis.reviewLoading}>
            <ChevronLeft size={15} />
          </button>
          <div class="min-w-0 text-center">
            <div class="text-[12px] font-semibold text-ink">{review.weekStart} → {review.weekEnd}</div>
            <div class="text-[10.5px] text-muted">
              {review.saved ? `Saved${review.updatedAt ? " · updated " + review.updatedAt.slice(0, 10) : ""}` : "Not saved yet"}
            </div>
          </div>
          <button class="icon-btn !h-8 !w-8" aria-label="Next week" title="Next week" onclick={() => void analysis.shiftReviewWeek(7)} disabled={analysis.reviewLoading}>
            <ChevronRight size={15} />
          </button>
        </div>
        <div class="flex items-center gap-1.5">
          {#if review.saved}<span class="chip-ok"><Check size={10} /> Saved</span>{/if}
          <button class="btn-secondary !h-7 !px-2 !text-[11px]" onclick={() => void analysis.shiftReviewWeek(0)} disabled={analysis.reviewLoading}>
            <CalendarCheck size={11} /> This week
          </button>
        </div>
      </div>

      {#if analysis.reviewError}
        <div class="rounded-lg border border-bad/25 bg-badsoft px-3 py-2 text-xs text-bad">{analysis.reviewError}</div>
      {/if}

      <!-- Step 0: Snapshot -->
      {#if step === 0}
        <div class="space-y-3">
          <div class="grid grid-cols-2 gap-2 sm:grid-cols-3">
            {#each comparison as c (c.label)}
              <div class="rounded-lg border border-line bg-bg/40 px-2.5 py-2">
                <div class="text-[10px] font-semibold uppercase tracking-[0.08em] text-muted">{c.label}</div>
                <div class="mt-0.5 flex items-baseline gap-1.5">
                  <span class="text-[17px] font-semibold leading-none text-ink">{c.current}</span>
                  <span class="text-[10px] text-muted">was {c.prev}</span>
                </div>
                <div class="mt-1 inline-flex items-center gap-1 text-[10.5px] font-medium {c.delta.tone === 'ok' ? 'text-ok' : c.delta.tone === 'bad' ? 'text-bad' : 'text-muted'}">
                  {#if c.delta.tone === "ok"}<TrendingUp size={11} />{:else if c.delta.tone === "bad"}<TrendingDown size={11} />{:else}<Minus size={11} />{/if}
                  {c.delta.text} vs last week
                </div>
              </div>
            {/each}
          </div>

          {#if (review.autoWins ?? []).length > 0}
            <div class="rounded-lg border border-line bg-surface2/30 px-3 py-2.5">
              <div class="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-[0.08em] text-muted">
                <Sparkles size={12} class="text-accent" /> Automatic highlights
              </div>
              <ul class="mt-1.5 space-y-1 text-[12px] text-ink2">
                {#each review.autoWins ?? [] as win (win)}
                  <li class="flex gap-1.5"><span class="mt-[6px] h-1.5 w-1.5 shrink-0 rounded-full bg-accent"></span><span>{win}</span></li>
                {/each}
              </ul>
            </div>
          {/if}

          <div class="grid gap-3 sm:grid-cols-2">
            <div class="rounded-lg border border-line bg-bg/30 px-3 py-2.5">
              <div class="flex items-center justify-between gap-2">
                <span class="text-[11px] font-semibold uppercase tracking-[0.08em] text-muted">Habits</span>
                <span class="chip-neutral">{review.stats.habitRate}% · {review.stats.habitChecksDone}/{review.stats.habitChecksTotal}</span>
              </div>
              {#if (review.habits ?? []).length === 0}
                <p class="mt-2 text-[11.5px] text-muted">No habits tracked yet.</p>
              {:else}
                <div class="mt-2 space-y-1.5">
                  {#each review.habits ?? [] as h (h.id)}
                    <div class="flex items-center justify-between gap-2 text-[11.5px]">
                      <span class="flex min-w-0 items-center gap-1.5">
                        <span class="h-2 w-2 shrink-0 rounded-full" style={`background:${h.color || "#157f52"}`}></span>
                        <span class="truncate text-ink2">{h.name}</span>
                        {#if h.kind === "avoid"}<span class="chip-warn">avoid</span>{/if}
                      </span>
                      <span class="shrink-0 tabular-nums text-muted">{h.completionRate}%{h.kind === "avoid" && h.slipDays > 0 ? ` · ${h.slipDays} slip${h.slipDays === 1 ? "" : "s"}` : ""}</span>
                    </div>
                  {/each}
                </div>
              {/if}
            </div>

            <div class="rounded-lg border border-line bg-bg/30 px-3 py-2.5">
              <div class="flex items-center justify-between gap-2">
                <span class="text-[11px] font-semibold uppercase tracking-[0.08em] text-muted">Goals needing attention</span>
                <span class="chip-neutral">{review.goals.active} active</span>
              </div>
              {#if (review.goals.topGoals ?? []).length === 0}
                <p class="mt-2 text-[11.5px] text-muted">No goals yet.</p>
              {:else}
                <div class="mt-2 space-y-1.5">
                  {#each review.goals.topGoals ?? [] as g (g.id)}
                    <div class="flex items-center justify-between gap-2 text-[11.5px]">
                      <span class="min-w-0 truncate text-ink2">{g.title}</span>
                      <span class="shrink-0 tabular-nums text-muted">{g.progress}% · {g.pace.replace("_", " ")}</span>
                    </div>
                  {/each}
                </div>
              {/if}
            </div>
          </div>

          {#if (review.correlations ?? []).length > 0}
            <div class="rounded-lg border border-line bg-bg/30 px-3 py-2.5">
              <span class="text-[11px] font-semibold uppercase tracking-[0.08em] text-muted">Patterns this period</span>
              <div class="mt-1.5 space-y-1.5">
                {#each (review.correlations ?? []).slice(0, 3) as c (c.key)}
                  <div class="flex items-start justify-between gap-2 text-[11.5px]">
                    <span class="min-w-0 text-ink2">{c.insight}</span>
                    <span class="chip-neutral shrink-0">{c.strength}</span>
                  </div>
                {/each}
              </div>
            </div>
          {/if}
        </div>

      <!-- Step 1: Reflect -->
      {:else if step === 1}
        <div class="space-y-4">
          <div class="rounded-lg border border-line bg-surface2/30 px-3 py-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div>
                <div class="text-[12px] font-semibold text-ink">How was your week overall?</div>
                <div class="text-[11px] text-muted">{ratingWord(form.rating)}</div>
              </div>
              <div class="flex items-center gap-0.5" role="group" aria-label="Week rating">
                {#each [1, 2, 3, 4, 5] as n (n)}
                  <button
                    type="button"
                    class="grid h-8 w-8 place-items-center rounded-md transition hover:bg-surface2"
                    aria-label={`Rate ${n} of 5`}
                    aria-pressed={form.rating === n}
                    onclick={() => (form.rating = form.rating === n ? 0 : n)}
                  >
                    <Star size={18} class={form.rating >= n ? "fill-warn text-warn" : "text-muted"} />
                  </button>
                {/each}
                {#if form.rating > 0}
                  <button type="button" class="btn-ghost !h-7 !px-2 !text-[10.5px]" onclick={() => (form.rating = 0)}>Clear</button>
                {/if}
              </div>
            </div>
          </div>

          {#if (review.autoWins ?? []).length > 0}
            <div class="rounded-lg border border-line bg-bg/30 px-3 py-2 text-[11.5px] text-muted">
              <span class="font-medium text-ink2">From your data:</span>
              {review.autoWins?.join(" ")}
            </div>
          {/if}

          <div>
            <label class="label" for="wr-wins">{promptFor("wins")?.question ?? "What went well this week?"}</label>
            <textarea id="wr-wins" class="input min-h-[86px] resize-y text-[13px] leading-relaxed" maxlength="4000" bind:value={form.wins} placeholder={promptFor("wins")?.hint ?? "Wins, progress and moments worth remembering."}></textarea>
            <div class="mt-1 flex justify-end text-[10px] text-muted">{form.wins.length}/4000</div>
          </div>
          <div>
            <label class="label" for="wr-challenges">{promptFor("challenges")?.question ?? "What was hard or got in the way?"}</label>
            <textarea id="wr-challenges" class="input min-h-[86px] resize-y text-[13px] leading-relaxed" maxlength="4000" bind:value={form.challenges} placeholder={promptFor("challenges")?.hint ?? "Blockers, drains and unfinished things."}></textarea>
          </div>
          <div>
            <label class="label" for="wr-lessons">{promptFor("lessons")?.question ?? "What did you learn?"}</label>
            <textarea id="wr-lessons" class="input min-h-[86px] resize-y text-[13px] leading-relaxed" maxlength="4000" bind:value={form.lessons} placeholder={promptFor("lessons")?.hint ?? "A lesson, insight or pattern you noticed."}></textarea>
          </div>
        </div>

      <!-- Step 2: Plan -->
      {:else if step === 2}
        <div class="space-y-4">
          <div class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-accent/25 bg-accentsoft/60 px-3 py-2.5">
            <div class="min-w-0">
              <div class="text-[12px] font-semibold text-ink">Want a first draft?</div>
              <div class="text-[11px] text-muted">Uses your default AI provider and the numbers above. You can edit everything.</div>
            </div>
            <button type="button" class="btn-secondary !h-8 !px-2.5 !text-[11px]" onclick={() => void applyAIDraft()} disabled={analysis.reviewDrafting}>
              {#if analysis.reviewDrafting}<Loader2 size={12} class="animate-spin" />{:else}<Sparkles size={12} />{/if}
              {analysis.reviewDrafting ? "Drafting…" : "AI draft"}
            </button>
          </div>
          <div>
            <label class="label" for="wr-focus">{promptFor("nextFocus")?.question ?? "What is the one focus for next week?"}</label>
            <textarea id="wr-focus" class="input min-h-[74px] resize-y text-[13px] leading-relaxed" maxlength="4000" bind:value={form.nextFocus} placeholder={promptFor("nextFocus")?.hint ?? "Pick the single most important outcome."}></textarea>
          </div>
          <div>
            <label class="label" for="wr-habit">{promptFor("habitPlan")?.question ?? "How will you support your habits next week?"}</label>
            <textarea id="wr-habit" class="input min-h-[74px] resize-y text-[13px] leading-relaxed" maxlength="4000" bind:value={form.habitPlan} placeholder={promptFor("habitPlan")?.hint ?? "A small, specific change to a routine or environment."}></textarea>
          </div>
          <div>
            <label class="label" for="wr-goal">{promptFor("goalPlan")?.question ?? "What is the next step for your goals?"}</label>
            <textarea id="wr-goal" class="input min-h-[74px] resize-y text-[13px] leading-relaxed" maxlength="4000" bind:value={form.goalPlan} placeholder={promptFor("goalPlan")?.hint ?? "The next milestone or action to move a goal forward."}></textarea>
          </div>
          <div>
            <label class="label" for="wr-gratitude">{promptFor("gratitude")?.question ?? "What are you grateful for this week?"}</label>
            <textarea id="wr-gratitude" class="input min-h-[74px] resize-y text-[13px] leading-relaxed" maxlength="4000" bind:value={form.gratitude} placeholder={promptFor("gratitude")?.hint ?? "People, health, opportunities or small comforts."}></textarea>
          </div>
          <div class="text-[11px] text-muted">
            Next week's habit snapshot: {review.stats.habitRate}% completion · best streak {review.stats.bestHabitStreak} days.
            {#if review.goals.overdue > 0} {review.goals.overdue} overdue goal{review.goals.overdue === 1 ? "" : "s"}.{/if}
          </div>
        </div>

      <!-- Step 3: Preview & save -->
      {:else}
        <div class="space-y-3">
          {#if review.saved && review.summaryMd}
            <div class="rounded-lg border border-ok/25 bg-oksoft/40 px-3 py-2 text-[11.5px] text-ink2">
              <Check size={12} class="mr-1 inline text-ok" /> Saved review for {review.weekStart} → {review.weekEnd}.
            </div>
            <div class="max-h-[42vh] overflow-y-auto rounded-lg border border-line bg-surface px-3.5 py-3">
              <MarkdownView content={review.summaryMd} />
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <button type="button" class="btn-secondary !h-8 !px-2.5 !text-[11.5px]" onclick={() => void exportSaved()}>
                <Download size={13} /> Export Markdown
              </button>
              <button type="button" class="btn-secondary !h-8 !px-2.5 !text-[11.5px]" onclick={openUpdates}>
                Open Updates
              </button>
              {#if review.reportId && analysis.exportPaths[review.reportId]}
                <span class="min-w-0 flex-1 truncate font-mono text-[10.5px] text-muted" title={analysis.exportPaths[review.reportId]}>
                  {analysis.exportPaths[review.reportId]}
                </span>
              {/if}
            </div>
            <p class="text-[11px] text-muted">Need to change something? Go back to Reflect or Plan and save again.</p>
          {:else}
            <p class="text-[11.5px] text-muted">Preview of your review. Saving updates the weekly report in Updates.</p>
            <div class="max-h-[42vh] overflow-y-auto rounded-lg border border-line bg-surface px-3.5 py-3">
              <MarkdownView content={previewMd} />
            </div>
          {/if}
        </div>
      {/if}
    {/if}
  </div>

  {#snippet footer()}
    <div class="text-[11px] text-muted">
      {#if review}
        <span class="hidden sm:inline">{review.weekStart} → {review.weekEnd}</span>
      {/if}
    </div>
    <div class="flex flex-wrap items-center justify-end gap-2">
      {#if step > 0}
        <button type="button" class="btn-secondary !h-8 !px-2.5 !text-[11.5px]" onclick={back}>
          <ArrowLeft size={13} /> Back
        </button>
      {/if}
      {#if canGoNext && review}
        <button type="button" class="btn-accent !h-8 !px-3 !text-[11.5px]" onclick={next}>
          Next <ArrowRight size={13} />
        </button>
      {/if}
      {#if step === 3 && review}
        <button type="button" class="btn-accent !h-8 !px-3 !text-[11.5px]" onclick={() => void saveReview()} disabled={analysis.reviewSaving}>
          {#if analysis.reviewSaving}<Loader2 size={13} class="animate-spin" />{:else}<Save size={13} />{/if}
          {analysis.reviewSaving ? "Saving…" : review.saved ? "Update review" : "Save review"}
        </button>
      {/if}
      <button type="button" class="btn-ghost !h-8 !px-2.5 !text-[11.5px]" onclick={() => analysis.closeReview()}>Close</button>
    </div>
  {/snippet}
</Modal>
