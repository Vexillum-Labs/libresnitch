<script lang="ts">
  let { title = "Allow / Block", allowed = 0, blocked = 0 }: {
    title?: string;
    allowed?: number;
    blocked?: number;
  } = $props();

  let total = $derived(allowed + blocked);
  let pct = $derived(total > 0 ? Math.round((allowed / total) * 100) : 0);
  let allowedAngle = $derived(total > 0 ? (allowed / total) * 360 : 0);

  function arcPath(startAngle: number, endAngle: number, r: number, cx: number, cy: number): string {
    const start = polarToCartesian(cx, cy, r, endAngle);
    const end = polarToCartesian(cx, cy, r, startAngle);
    const large = endAngle - startAngle > 180 ? 1 : 0;
    return `M ${start.x} ${start.y} A ${r} ${r} 0 ${large} 0 ${end.x} ${end.y}`;
  }

  function polarToCartesian(cx: number, cy: number, r: number, angle: number) {
    const rad = ((angle - 90) * Math.PI) / 180;
    return { x: cx + r * Math.cos(rad), y: cy + r * Math.sin(rad) };
  }
</script>

<div class="donut-container">
  <span class="chart-title">{title}</span>
  <svg viewBox="0 0 140 140" class="donut">
    {#if total === 0}
      <circle cx="70" cy="70" r="50" fill="none" stroke="#45475a" stroke-width="15" />
      <text x="70" y="68" text-anchor="middle" fill="#585b70" font-size="12">No data</text>
    {:else}
      {#if allowedAngle > 0 && allowedAngle < 360}
        <path d={arcPath(0, allowedAngle, 50, 70, 70)} fill="none" stroke="#a6e3a1" stroke-width="15" stroke-linecap="butt" />
      {:else if allowedAngle >= 360}
        <circle cx="70" cy="70" r="50" fill="none" stroke="#a6e3a1" stroke-width="15" />
      {/if}
      {#if allowedAngle < 360}
        <path d={arcPath(allowedAngle, 360, 50, 70, 70)} fill="none" stroke="#f38ba8" stroke-width="15" stroke-linecap="butt" />
      {/if}
      <text x="70" y="66" text-anchor="middle" fill="#a6e3a1" font-size="18" font-weight="bold">{pct}%</text>
      <text x="70" y="82" text-anchor="middle" fill="#585b70" font-size="9">allowed</text>
    {/if}
  </svg>
  <div class="legend">
    <span class="legend-item"><span class="dot allowed"></span> Allowed: {allowed}</span>
    <span class="legend-item"><span class="dot blocked"></span> Blocked: {blocked}</span>
  </div>
</div>

<style>
  .donut-container {
    display: flex;
    flex-direction: column;
    align-items: center;
  }

  .chart-title {
    font-size: 0.75rem;
    font-weight: 700;
    color: #cdd6f4;
    margin-bottom: 10px;
    align-self: flex-start;
  }

  .donut {
    width: 100%;
    max-width: 160px;
  }

  .legend {
    display: flex;
    gap: 12px;
    font-size: 0.7rem;
    color: #a6adc8;
    margin-top: 4px;
  }

  .legend-item {
    display: flex;
    align-items: center;
    gap: 4px;
  }

  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
  }

  .dot.allowed { background: #a6e3a1; }
  .dot.blocked { background: #f38ba8; }
</style>
