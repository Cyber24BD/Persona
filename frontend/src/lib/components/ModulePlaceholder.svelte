<script lang="ts">
  import PageHeader from "./PageHeader.svelte";
  import { ArrowLeft, Check, Hammer } from "lucide-svelte";
  import { app } from "../stores/app.svelte";
  import { toneTiles, type NavItem } from "../nav";

  let { item }: { item: NavItem } = $props();
  const Icon = $derived(item.icon);
</script>

<PageHeader eyebrow={item.eyebrow} title={item.title} subtitle={item.subtitle}>
  {#snippet actions()}
    <span class="chip-accent"><Hammer size={12} /> Coming in {item.milestone}</span>
  {/snippet}
</PageHeader>

<div class="grid gap-5 lg:grid-cols-5">
  <section class="card lg:col-span-3">
    <div class="flex flex-col items-center justify-center px-6 py-12 text-center">
      <span class="flex h-12 w-12 items-center justify-center rounded-xl border border-line {toneTiles[item.tone]}">
        <Icon size={22} />
      </span>
      <h2 class="mt-4 text-[15px] font-semibold tracking-[-0.01em]">This module is planned for {item.milestone}</h2>
      <p class="mt-1.5 max-w-md text-[13px] leading-relaxed text-muted">
        The app shell is ready. Work follows the milestone order in <code class="rounded bg-surface2 px-1.5 py-0.5 font-mono text-[12px] text-ink2">docs/PLAN.md</code>.
        Every module works at a basic level first, then gets deeper.
      </p>
      <button class="btn-secondary mt-5" onclick={() => app.navigate("today")}>
        <ArrowLeft size={15} /> Back to Today
      </button>
    </div>
  </section>

  <section class="card p-5 lg:col-span-2">
    <div class="eyebrow">What is planned</div>
    <ul class="mt-3 space-y-2.5">
      {#each item.coming as line}
        <li class="flex items-start gap-2.5 text-[13px] leading-snug text-ink2">
          <span class="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-surface2 text-muted">
            <Check size={11} />
          </span>
          <span>{line}</span>
        </li>
      {/each}
    </ul>
  </section>
</div>
