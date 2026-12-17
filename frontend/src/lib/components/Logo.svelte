<script lang="ts">
  let { size = 36 }: { size?: number } = $props();
</script>

<svg width={size} height={size} viewBox="0 0 40 40" fill="none" aria-hidden="true">
  <rect x="1" y="1" width="38" height="38" rx="11" fill="var(--ink)" />
  <circle cx="17.5" cy="15.5" r="4.4" fill="var(--accent)" />
  <path d="M9.6 30.2c0-4.6 3.5-8 7.9-8s7.9 3.4 7.9 8" stroke="var(--accent)" stroke-width="3.4" stroke-linecap="round" />
  <path d="M30.6 8.3l1.1 2.7 2.7 1.1-2.7 1.1-1.1 2.7-1.1-2.7-2.7-1.1 2.7-1.1 1.1-2.7z" fill="var(--bg)" />
</svg>
