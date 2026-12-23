<script lang="ts">
  import { onMount } from "svelte";
  import * as TodosService from "../../../bindings/persona/todosservice";
  import type { BlockedTask } from "../../../bindings/persona/internal/modules/todos/models";
  import { app } from "../stores/app.svelte";
  import { onChanged } from "../api/events";
  import { dayDiff, formatDay, todayISO } from "../tasks";
  import { Calendar, Lock, TriangleAlert } from "lucide-svelte";

  let { today = "" }: { today?: string } = $props();

  let blocked = $state<BlockedTask[]>([]);
  let loadedToday = $state(todayISO());
  let loadSeq = 0;
  let reloadTimer: ReturnType<typeof setTimeout> | undefined;
  let visibleCount = $state(5);

  async function load() {
    const seq = ++loadSeq;
    const day = today || todayISO();
    try {
      const list = (await TodosService.ListBlockedTasks(day)) ?? [];
      if (seq !== loadSeq) return;
      loadedToday = day;
      blocked = list;
    } catch {
      // Today must never fail because of the blocked-tasks card; keep the last list.
    }
  }

  function openProject(projectId: number) {
    if (projectId > 0) app.openProject(projectId);
  }

  function dueChip(b: BlockedTask): string {
    if (b.overdue) {
      const late = Math.max(1, -dayDiff(b.taskDueDate, loadedToday));
      return `${late}d late`;
    }
    return `Due ${formatDay(b.taskDueDate)}`;
  }

  onMount(() => {
    void load();
    const off = onChanged((e) => {
      if (e.module === "todos" || e.module === "projects") {
        if (reloadTimer) clearTimeout(reloadTimer);
        reloadTimer = setTimeout(() => {
          reloadTimer = undefined;
          void load();
        }, 150);
      }
    });
    return () => {
      off();
      if (reloadTimer) clearTimeout(reloadTimer);
      loadSeq++;
    };
  });

  const visibleBlocked = $derived(blocked.slice(0, visibleCount));
  const remainingBlocked = $derived(Math.max(0, blocked.length - visibleBlocked.length));

  function blockerSummary(b: BlockedTask): string {
    return (b.blockers ?? []).map((x) => x.title).join(", ");
  }
</script>

{#if blocked.length > 0}
  <section class="card overflow-hidden" aria-label="Blocked tasks">
    <div class="flex flex-wrap items-center gap-x-2 gap-y-1 border-b border-line px-4 py-2.5">
      <Lock size={14} class="shrink-0 text-warn" />
      <h2 class="text-sm font-semibold tracking-[-0.01em]">Blocked tasks</h2>
      <span class="chip-warn"><TriangleAlert size={11} /> {blocked.length}</span>
      <p class="w-full text-[11px] text-muted sm:ml-auto sm:w-auto">Waiting on unfinished dependencies</p>
    </div>
    <ul class="divide-y divide-line">
      {#each visibleBlocked as b (b.taskId)}
        <li class="flex flex-col gap-1.5 px-4 py-2.5">
          <div class="flex min-w-0 flex-wrap items-center gap-1.5">
            {#if b.projectId > 0}
              <button
                type="button"
                class="min-w-0 text-left text-[13px] font-medium leading-snug text-ink transition hover:text-accent"
                title={`${b.taskTitle} · Open ${b.projectName || "project"}`}
                onclick={() => openProject(b.projectId)}
              >
                <span class="line-clamp-2" title={b.taskTitle}>{b.taskTitle}</span>
              </button>
            {:else}
              <span class="min-w-0 text-[13px] font-medium leading-snug text-ink"><span class="line-clamp-2" title={b.taskTitle}>{b.taskTitle}</span></span>
            {/if}
            {#if b.projectName && b.projectId > 0}
              <button
                type="button"
                class="inline-flex min-w-0 items-center gap-1 rounded-md bg-surface2 px-1.5 py-0.5 text-[11px] font-medium leading-4 text-ink2 transition hover:bg-accentsoft hover:text-accent"
                title={`Open ${b.projectName}`}
                onclick={() => openProject(b.projectId)}
              >
                <span class="h-1.5 w-1.5 shrink-0 rounded-full" style="background:{b.projectColor || '#4f46e5'}"></span>
                <span class="truncate">{b.projectName}</span>
              </button>
            {/if}
            {#if b.taskDueDate}
              <span class={b.overdue ? "chip-bad" : "chip-neutral"}><Calendar size={11} /> {dueChip(b)}</span>
            {/if}
          </div>
          <div class="flex flex-wrap items-center gap-1.5">
            <span class="text-[11px] text-muted">Blocked by</span>
            {#each (b.blockers ?? []).slice(0, 4) as blocker (blocker.taskId)}
              <span class="inline-flex max-w-full min-w-0 items-center gap-1 rounded-md border border-warn/30 bg-warnsoft px-1.5 py-0.5 text-[11px] leading-4 text-warn" title={blocker.title}>
                <Lock size={10} class="shrink-0" />
                <span class="min-w-0 truncate">{blocker.title}</span>
                {#if blocker.dueDate}
                  <span class="shrink-0 opacity-80">· {blocker.overdue ? "overdue" : "due"} {formatDay(blocker.dueDate)}</span>
                {/if}
              </span>
            {/each}
            {#if (b.blockers ?? []).length > 4}
              <span class="shrink-0 text-[11px] text-muted" title={blockerSummary(b)}>+{(b.blockers ?? []).length - 4} more</span>
            {/if}
          </div>
        </li>
      {/each}
    </ul>
    {#if remainingBlocked > 0}
      <div class="border-t border-line px-4 py-2">
        <button type="button" class="btn-secondary btn-sm w-full !justify-center" onclick={() => (visibleCount += 10)}>
          Show {Math.min(10, remainingBlocked)} more blocked tasks ({remainingBlocked} remaining)
        </button>
      </div>
    {/if}
  </section>
{/if}
