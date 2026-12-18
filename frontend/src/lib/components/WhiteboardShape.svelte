<script lang="ts">
  import { shapeGeometry } from "../whiteboard";

  let {
    shape = "round",
    color = "#dbeafe",
    stroke = "rgba(31,41,55,0.16)",
    strokeWidth = 1.4,
  }: { shape?: string; color?: string; stroke?: string; strokeWidth?: number } = $props();

  const geo = $derived(shapeGeometry(shape));
</script>

<svg
  viewBox="0 0 100 100"
  preserveAspectRatio="none"
  class="pointer-events-none block h-full w-full overflow-visible"
  aria-hidden="true"
>
  {#if geo.kind === "rect"}
    <rect
      x="1"
      y="1"
      width="98"
      height="98"
      rx={geo.rx}
      fill={color}
      stroke={stroke}
      stroke-width={strokeWidth}
      vector-effect="non-scaling-stroke"
    />
  {:else if geo.kind === "ellipse"}
    <ellipse
      cx="50"
      cy="50"
      rx="49"
      ry="49"
      fill={color}
      stroke={stroke}
      stroke-width={strokeWidth}
      vector-effect="non-scaling-stroke"
    />
  {:else if geo.kind === "polygon"}
    <polygon
      points={geo.points}
      fill={color}
      stroke={stroke}
      stroke-width={strokeWidth}
      stroke-linejoin="round"
      vector-effect="non-scaling-stroke"
    />
  {:else}
    <path
      d={geo.d}
      fill={color}
      stroke={stroke}
      stroke-width={strokeWidth}
      stroke-linejoin="round"
      vector-effect="non-scaling-stroke"
    />
    {#if geo.detail}
      <path
        d={geo.detail}
        fill="none"
        stroke={stroke}
        stroke-width={strokeWidth}
        stroke-linejoin="round"
        vector-effect="non-scaling-stroke"
      />
    {/if}
  {/if}
</svg>
