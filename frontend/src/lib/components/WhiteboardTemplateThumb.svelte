<script lang="ts">
  let { id, accent = "#4f46e5" }: { id: string; accent?: string } = $props();
</script>

<svg viewBox="0 0 160 96" class="h-full w-full" role="img" aria-label={`${id} template preview`}>
  <rect x="0" y="0" width="160" height="96" rx="8" fill="#f8f7f3" />
  {#if id === "blank"}
    <circle cx="80" cy="45" r="17" fill={accent} fill-opacity="0.12" />
    <path d="M80 37v16M72 45h16" stroke={accent} stroke-width="2.2" stroke-linecap="round" />
    <circle cx="30" cy="24" r="1.6" fill="#d6d2c7" />
    <circle cx="128" cy="24" r="1.6" fill="#d6d2c7" />
    <circle cx="30" cy="72" r="1.6" fill="#d6d2c7" />
    <circle cx="128" cy="72" r="1.6" fill="#d6d2c7" />
  {:else if id === "mindmap"}
    <path d="M80 48 L36 27 M80 48 L124 27 M80 48 L36 69 M80 48 L124 69" stroke={accent} stroke-width="1.4" stroke-opacity="0.55" />
    <rect x="58" y="35" width="44" height="26" rx="6" fill={accent} fill-opacity="0.22" stroke={accent} stroke-width="1.2" />
    <rect x="16" y="15" width="40" height="22" rx="5" fill="#fff3bf" />
    <rect x="104" y="15" width="40" height="22" rx="5" fill="#d1fae5" />
    <rect x="16" y="58" width="40" height="22" rx="5" fill="#dbeafe" />
    <rect x="104" y="58" width="40" height="22" rx="5" fill="#ffe0cc" />
    <path d="M30 21h15M115 21H100M30 65h15M115 65H100" stroke="#1f2937" stroke-opacity="0.3" stroke-width="2" stroke-linecap="round" />
  {:else if id === "business-model"}
    <rect x="8" y="8" width="144" height="80" rx="6" fill="#fef3c7" fill-opacity="0.55" stroke="#d6b56b" stroke-width="1" />
    {#each [17, 59, 101] as x, i}
      <rect x={x} y="20" width="34" height="22" rx="4" fill={["#dbeafe", "#d1fae5", "#e6dcff"][i]} />
      <rect x={x} y="47" width="34" height="22" rx="4" fill={["#ffe0cc", "#cffafe", "#ffd6e7"][i]} />
      <rect x={x} y="74" width="34" height="9" rx="3" fill={["#ecfccb", "#fee2e2", "#fff3bf"][i]} />
      <rect x={x + 5} y="27" width="18" height="3" rx="1.5" fill="#1f2937" fill-opacity="0.35" />
      <rect x={x + 5} y="54" width="20" height="3" rx="1.5" fill="#1f2937" fill-opacity="0.35" />
    {/each}
  {:else if id === "project-roadmap"}
    <rect x="10" y="14" width="42" height="70" rx="5" fill="#dbeafe" fill-opacity="0.65" stroke="#93b4ea" />
    <rect x="59" y="14" width="42" height="70" rx="5" fill="#e6dcff" fill-opacity="0.65" stroke="#b7a5ea" />
    <rect x="108" y="14" width="42" height="70" rx="5" fill="#dcfce7" fill-opacity="0.75" stroke="#9ad8b4" />
    <rect x="18" y="26" width="26" height="20" rx="3" fill="#fff3bf" />
    <rect x="18" y="51" width="26" height="20" rx="3" fill="#ffe0cc" />
    <rect x="67" y="26" width="26" height="20" rx="3" fill="#e6dcff" />
    <rect x="67" y="51" width="26" height="20" rx="3" fill="#cffafe" />
    <rect x="116" y="26" width="26" height="20" rx="3" fill="#d1fae5" />
    <rect x="116" y="51" width="26" height="20" rx="3" fill="#fff3bf" />
    <path d="M52 49h7M101 49h7" stroke={accent} stroke-width="1.6" stroke-linecap="round" />
    <path d="M57 46l3 3-3 3M106 46l3 3-3 3" fill="none" stroke={accent} stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
  {:else if id === "skill-roadmap"}
    <rect x="11" y="13" width="138" height="70" rx="6" fill={accent} fill-opacity="0.07" stroke={accent} stroke-opacity="0.25" />
    {#each [20, 54, 88, 122] as x, i}
      <rect x={x} y="33" width="26" height="28" rx="5" fill={["#dbeafe", "#d1fae5", "#fff3bf", "#ffd6e7"][i]} />
      <rect x={x + 4} y="40" width="14" height="3" rx="1.5" fill="#1f2937" fill-opacity="0.35" />
      <rect x={x + 4} y="46" width="18" height="2.5" rx="1.25" fill="#1f2937" fill-opacity="0.22" />
    {/each}
    <path d="M46 47h8M80 47h8M114 47h8" stroke={accent} stroke-width="1.5" stroke-linecap="round" />
  {:else if id === "retrospective"}
    <rect x="10" y="14" width="42" height="70" rx="5" fill="#dcfce7" fill-opacity="0.7" stroke="#9ad8b4" />
    <rect x="59" y="14" width="42" height="70" rx="5" fill="#fee2e2" fill-opacity="0.6" stroke="#e5a3a3" />
    <rect x="108" y="14" width="42" height="70" rx="5" fill="#dbeafe" fill-opacity="0.65" stroke="#93b4ea" />
    <rect x="18" y="28" width="26" height="20" rx="3" fill="#d1fae5" />
    <rect x="67" y="28" width="26" height="20" rx="3" fill="#ffd6e7" />
    <rect x="116" y="28" width="26" height="20" rx="3" fill="#dbeafe" />
    <rect x="116" y="55" width="26" height="18" rx="3" fill="#fff3bf" />
    <circle cx="31" cy="73" r="3" fill="#1f2937" fill-opacity="0.15" />
    <circle cx="80" cy="73" r="3" fill="#1f2937" fill-opacity="0.15" />
  {:else if id === "swot"}
    <rect x="8" y="8" width="144" height="80" rx="6" fill="#fff7ed" stroke="#e5cfae" />
    <rect x="18" y="18" width="58" height="26" rx="4" fill="#d1fae5" />
    <rect x="84" y="18" width="58" height="26" rx="4" fill="#fee2e2" />
    <rect x="18" y="52" width="58" height="26" rx="4" fill="#dbeafe" />
    <rect x="84" y="52" width="58" height="26" rx="4" fill="#fef3c7" />
    {#each [[27, 27], [93, 27], [27, 61], [93, 61]] as [x, y]}
      <rect x={x} y={y} width="24" height="3.5" rx="1.75" fill="#1f2937" fill-opacity="0.35" />
      <rect x={x} y={y + 7} width="38" height="2.5" rx="1.25" fill="#1f2937" fill-opacity="0.18" />
    {/each}
  {:else if id === "weekly-plan"}
    {#each [9, 37, 65, 93, 121] as x, i}
      <rect x={x} y="12" width="23" height="72" rx="4" fill={["#fff3bf", "#dbeafe", "#d1fae5", "#ffe0cc", "#ffd6e7"][i]} fill-opacity="0.55" stroke="#d6d2c7" stroke-width="0.8" />
      <rect x={x + 4} y="23" width="15" height="18" rx="2.5" fill="#ffffff" fill-opacity="0.75" />
      <rect x={x + 6} y="27" width="10" height="2.5" rx="1.25" fill="#1f2937" fill-opacity="0.28" />
    {/each}
  {:else if id === "strategy-page"}
    <rect x="8" y="8" width="144" height="80" rx="6" fill="#eff6ff" stroke="#b9cff1" />
    <path d="M80 48 L40 30 M80 48 L120 30 M80 48 L40 66 M80 48 L120 66" stroke={accent} stroke-width="1.3" stroke-opacity="0.5" />
    <rect x="61" y="35" width="38" height="26" rx="8" fill={accent} fill-opacity="0.2" stroke={accent} />
    <rect x="20" y="19" width="34" height="21" rx="4" fill="#dbeafe" />
    <rect x="106" y="19" width="34" height="21" rx="4" fill="#d1fae5" />
    <rect x="20" y="56" width="34" height="21" rx="4" fill="#fff3bf" />
    <rect x="106" y="56" width="34" height="21" rx="4" fill="#ffe0cc" />
    <rect x="69" y="44" width="22" height="3" rx="1.5" fill="#1f2937" fill-opacity="0.35" />
    <rect x="72" y="50" width="16" height="2.5" rx="1.25" fill="#1f2937" fill-opacity="0.22" />
  {:else if id === "project-tree"}
    <rect x="8" y="8" width="144" height="80" rx="6" fill="#f5f3ff" stroke="#c4b5fd" />
    <rect x="59" y="15" width="42" height="15" rx="7" fill="#ede9fe" stroke="#a78bfa" stroke-width="0.8" />
    <rect x="22" y="39" width="34" height="12" rx="4" fill="#dbeafe" stroke="#93b4ea" stroke-width="0.8" />
    <rect x="104" y="39" width="34" height="12" rx="4" fill="#d1fae5" stroke="#7cc4a0" stroke-width="0.8" />
    {#each [14, 44, 74] as x}
      <rect x={x} y="74" width="24" height="9" rx="3" fill="#dbeafe" stroke="#93b4ea" stroke-width="0.7" />
      <rect x={x + 86} y="74" width="24" height="9" rx="3" fill="#d1fae5" stroke="#7cc4a0" stroke-width="0.7" />
    {/each}
    <path d="M80 30v9M80 39h-39v10M80 39h39v10M26 56v6M39 51v21M56 51v23M120 56v6M107 51v21M88 51v23" stroke={accent} stroke-width="1.2" fill="none" stroke-linecap="round" />
  {:else if id === "flowchart"}
    <rect x="8" y="8" width="144" height="80" rx="6" fill="#eff6ff" stroke="#b9cff1" />
    <rect x="60" y="13" width="40" height="11" rx="5.5" fill="#d1fae5" stroke="#7cc4a0" stroke-width="0.7" />
    <rect x="52" y="30" width="56" height="12" rx="3" fill="#dbeafe" stroke="#93b4ea" stroke-width="0.8" />
    <polygon points="80,47 102,60 80,73 58,60" fill="#fef3c7" stroke="#d6b56b" stroke-width="0.8" />
    <rect x="18" y="55" width="32" height="11" rx="4" fill="#ffe0cc" stroke="#dfb08f" stroke-width="0.8" />
    <polygon points="115,49 133,60 115,71 97,60" fill="#fef3c7" stroke="#d6b56b" stroke-width="0.7" />
    <rect x="108" y="76" width="24" height="8" rx="3" fill="#e6dcff" stroke="#b7a5ea" stroke-width="0.7" />
    <path d="M80 24v6M80 42v5M58 60h-8M102 60h-5M97 60l-9 16M115 71v5" stroke={accent} stroke-width="1.1" fill="none" />
    <path d="M77 42l3 3 3-3M50 57l3 3-3 3" fill="none" stroke={accent} stroke-width="1" stroke-linecap="round" stroke-linejoin="round" />
  {:else if id === "kpi-dashboard"}
    <rect x="6" y="8" width="148" height="80" rx="6" fill="#f1f5f9" stroke="#cbd5e1" />
    <rect x="14" y="15" width="62" height="30" rx="4" fill="#ffffff" stroke="#e2e8f0" />
    {#each [[22, 35, 6], [33, 29, 6], [44, 24, 6], [55, 19, 6]] as [x, y, w]}
      <rect x={x} y="33" width={w} height={7} rx="1.5" fill={accent} fill-opacity="0.8" />
      <rect x={x} y={y} width={w} height="8" rx="1.5" fill={accent} />
    {/each}
    <rect x="84" y="15" width="62" height="30" rx="4" fill="#ffffff" stroke="#e2e8f0" />
    <circle cx="102" cy="30" r="9" fill="none" stroke={accent} stroke-width="4" stroke-dasharray="34 22" />
    <rect x="117" y="22" width="24" height="3" rx="1.5" fill="#1f2937" fill-opacity="0.3" />
    <rect x="117" y="29" width="18" height="2.5" rx="1.25" fill="#1f2937" fill-opacity="0.18" />
    <rect x="117" y="35" width="21" height="2.5" rx="1.25" fill="#1f2937" fill-opacity="0.18" />
    <rect x="14" y="51" width="62" height="30" rx="4" fill="#ffffff" stroke="#e2e8f0" />
    <path d="M20 72 L32 64 L43 68 L55 58 L68 61" fill="none" stroke={accent} stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
    <rect x="84" y="51" width="62" height="30" rx="4" fill="#ffffff" stroke="#e2e8f0" />
    {#each [[90, 60], [94, 44], [98, 30], [102, 48]] as [x, w]}
      <rect x={x} y="66" width="4" height="10" rx="1.5" fill="#e2e8f0" />
      <rect x={x} y={76 - w * 0.22} width="4" height={w * 0.22} rx="1.5" fill="#0f7a7a" fill-opacity="0.75" />
    {/each}
    <rect x="112" y="58" width="27" height="3" rx="1.5" fill="#1f2937" fill-opacity="0.25" />
    <rect x="112" y="65" width="20" height="2.5" rx="1.25" fill="#1f2937" fill-opacity="0.16" />
    <rect x="112" y="71" width="23" height="2.5" rx="1.25" fill="#1f2937" fill-opacity="0.16" />
  {:else}
    <rect x="28" y="24" width="44" height="30" rx="5" fill={accent} fill-opacity="0.18" />
    <rect x="86" y="42" width="46" height="30" rx="5" fill={accent} fill-opacity="0.1" />
    <path d="M72 39h14" stroke={accent} stroke-width="1.8" stroke-linecap="round" />
  {/if}
</svg>
