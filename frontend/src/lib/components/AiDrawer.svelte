<script lang="ts">
  import { ArrowUpRight, Sparkles } from "lucide-svelte";
  import Drawer from "./Drawer.svelte";
  import AiChatPanel from "./AiChatPanel.svelte";
  import { app } from "../stores/app.svelte";
  import { ai } from "../stores/ai.svelte";
  import type { ScreenId } from "../nav";

  type Quick = { label: string; prompt: string };

  const quickActions: Record<ScreenId, Quick[]> = {
    today: [
      { label: "Plan my day", prompt: "Plan my day: look at my open tasks, today's habits, and today's schedule. List the top 3 things to do first." },
      { label: "What is overdue?", prompt: "List my overdue tasks and any habits I have missed this week." },
      { label: "Quick capture", prompt: "Add a task to my inbox called " },
    ],
    projects: [
      { label: "Project status", prompt: "Summarize the status of my projects: what is active, what is due soon, and where the risks are." },
      { label: "Next steps", prompt: "For my active projects, suggest the next concrete task for each and offer to create them." },
    ],
    todos: [
      { label: "What should I do first?", prompt: "Look at my open tasks and suggest the 3 most important ones to do first, with a short reason for each." },
      { label: "Triage inbox", prompt: "Review my inbox tasks: suggest a project, due date, or priority for each." },
      { label: "Add a task", prompt: "Create a task called " },
    ],
    planner: [
      { label: "Plan my day", prompt: "Look at my open tasks, today's schedule and my daily planner blocks. Suggest a realistic time-blocked plan for today between 8:00 and 18:00." },
      { label: "Find focus time", prompt: "Find the best 90-minute focus block in my day and offer to add it to the daily planner." },
    ],
    focus: [
      { label: "Start a focus session", prompt: "Start a 25-minute focus session." },
      { label: "Focus stats", prompt: "Show my focus stats for the last 7 days and suggest what I should focus on next." },
      { label: "Start focusing on a task", prompt: "Pick my most important open task and start a 50-minute focus session linked to it." },
    ],
    schedule: [
      { label: "Today's agenda", prompt: "List today's events in time order, with a short note of how much free time I have." },
      { label: "Plan a focus block", prompt: "Find a 90-minute free slot in the next two days and offer to schedule a focus block." },
    ],
    whiteboards: [
      { label: "Review my boards", prompt: "List my whiteboards and summarize what each one is for." },
      { label: "Brainstorm a board", prompt: "Create a whiteboard called " },
      { label: "Map a project", prompt: "Create a project roadmap whiteboard for my active projects and link the main project and tasks." },
    ],
    habits: [
      { label: "Check in on habits", prompt: "Show my habits for today and tell me which ones are still missing." },
      { label: "Streak review", prompt: "Summarize my habit streaks and weekly progress. What is slipping?" },
    ],
    goals: [
      { label: "Goal review", prompt: "Review my goals: progress, due dates, overdue items and milestones still open. Suggest the next concrete action for each active goal." },
      { label: "Create a goal", prompt: "Help me turn this into a measurable goal with milestones: " },
      { label: "Quarter plan", prompt: "Look at my active projects, habits and goals and draft 3 quarterly goals with milestones. Show them to me before saving." },
    ],
    journal: [
      { label: "Write today's journal", prompt: "Write a short daily journal entry for today based on my tasks, habits, schedule and mood: title, gratitude, highlights, challenges and a reflection. Show it to me before saving." },
      { label: "Journal recap", prompt: "Summarize my journal entries from the last 7 days: mood trends, recurring themes and what lifted my energy." },
      { label: "Reflect on my day", prompt: "Reflect on my day: look at what I finished, what slipped, and write two thoughtful journal prompts for tonight." },
    ],
    skills: [
      { label: "Practice plan", prompt: "Look at my skills and practice logs. Suggest a 30-minute practice session for each active skill and offer to log it." },
      { label: "Skill progress", prompt: "Summarize my skill progress and which skill needs attention." },
    ],
    notes: [
      { label: "Find a note", prompt: "Search my notes for " },
      { label: "Capture a note", prompt: "Create a note titled " },
      { label: "Summarize notes", prompt: "List my pinned notes and summarize the key ideas." },
    ],
    bookmarks: [
      { label: "Reading queue", prompt: "Show my unread and reading bookmarks, summarize what I have queued and suggest what to read next." },
      { label: "Check broken links", prompt: "Check my bookmarks for broken or blocked links and summarize what needs attention." },
      { label: "Save a link", prompt: "Save this URL as a bookmark, fetch its page details and tag it: " },
      { label: "Search saved links", prompt: "Search my saved bookmarks for " },
    ],
    library: [
      { label: "What should I start next?", prompt: "Look at my watch/read library: summarize what I am in progress on, what is on my wishlist and what I dropped, then suggest what to start next." },
      { label: "Add to library", prompt: "Search online for this title and add it to my library: " },
      { label: "Find something to watch", prompt: "Recommend something from my watchlist based on what I have finished and rated highly." },
      { label: "Reading recap", prompt: "Summarize my reading history this year: finished books, pages read, favorites and notes." },
    ],
    money: [
      { label: "Money snapshot", prompt: "Give me a money snapshot: net worth, this month's income, spending and net, active budgets and upcoming subscriptions." },
      { label: "Dinner budget", prompt: "Create a one-off Dinner budget for tonight from 18:00 to 23:00 in my base currency, with auto-show enabled." },
      { label: "Next 14 days", prompt: "Show my flexible cash-flow plan for the next 14 days, including upcoming subscription renewals and where the balance dips lowest." },
      { label: "Subscription audit", prompt: "List active subscriptions with monthly and yearly cost, renewal dates and any cancel deadlines coming up." },
    ],
    business: [
      { label: "Money snapshot", prompt: "Give me a business snapshot: income, expenses, profit, unpaid invoices and open deals." },
      { label: "Chase unpaid invoices", prompt: "List unpaid invoices with the client name and the amount due, and offer to draft a reminder note." },
      { label: "Pipeline review", prompt: "Summarize my deal pipeline by stage and point out deals that need action." },
      { label: "Log paid work", prompt: "Record an expense of " },
    ],
    updates: [{ label: "Weekly review", prompt: "Give me a weekly review across tasks, habits, skills and business." }],
    ai: [
      { label: "What can you do?", prompt: "What can you do for me across projects, tasks, habits, notes, skills, schedule and business?" },
      { label: "Weekly review", prompt: "Give me a weekly review across tasks, habits, skills and business." },
    ],
    mcp: [{ label: "Explain MCP", prompt: "Explain what the Persona MCP server does and how I can connect an outside AI tool to it." }],
    automations: [
      { label: "Automation ideas", prompt: "Suggest 5 useful scheduled AI automations for my Persona workspace and how each should deliver its result." },
      { label: "Daily briefing idea", prompt: "Help me design a weekday morning automation that drafts my priorities, overdue tasks and today's schedule in under 150 words." },
    ],
    analysis: [{ label: "Trend check", prompt: "Look at my habits, tasks and business data and point out the most important trends." }],
    backup: [{ label: "Backup tips", prompt: "What should I know about backing up my Persona data?" }],
    settings: [{ label: "which model should I use?", prompt: "Help me pick a model and provider setup for this app." }],
    cleardata: [{ label: "how do I back up first?", prompt: "Explain how to create a backup before clearing data, and what each data category contains." }],
  };

  const actions = $derived(
    quickActions[app.screen] ?? [
      { label: "Plan my day", prompt: "Plan my day using my open tasks, habits and today's schedule." },
      { label: "Weekly review", prompt: "Give me a weekly review across tasks, habits, skills and business." },
    ],
  );

  function run(prompt: string) {
    if (prompt.endsWith(" ")) {
      // Fill-style action: open the full composer with the start of a prompt.
      ai.queuedPrompt = prompt;
      return;
    }
    ai.queuedPrompt = prompt;
  }

  function openWorkspace() {
    ai.tab = "chat";
    app.aiDrawerOpen = false;
    app.navigate("ai");
  }
</script>

<Drawer
  open={app.aiDrawerOpen}
  title="Persona AI"
  subtitle="Quick actions for this screen"
  width="w-[480px]"
  onclose={() => (app.aiDrawerOpen = false)}
>
  <div class="mb-3">
    <div class="mb-1.5 flex items-center justify-between gap-2">
      <span class="eyebrow inline-flex items-center gap-1.5"><Sparkles size={11} /> Quick actions · {app.screen}</span>
      <button class="btn-ghost !h-8 !px-2 !text-[11px]" onclick={openWorkspace}>
        Open workspace <ArrowUpRight size={12} />
      </button>
    </div>
    <div class="flex flex-wrap gap-1.5">
      {#each actions as a (a.label)}
        <button
          class="rounded-full border border-line bg-surface px-2.5 py-1 text-[11.5px] font-medium text-ink2 transition hover:border-accent/50 hover:bg-accentsoft hover:text-accent"
          onclick={() => run(a.prompt)}
        >
          {a.label}
        </button>
      {/each}
    </div>
  </div>
  <AiChatPanel
    compact
    onopenproviders={() => {
      ai.tab = "providers";
      app.aiDrawerOpen = false;
      app.navigate("ai");
    }}
  />
</Drawer>
