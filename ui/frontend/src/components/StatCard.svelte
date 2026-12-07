<script lang="ts">
  let { title, value, color = "#89b4fa", data = [] }: {
    title: string;
    value: string;
    color?: string;
    data?: number[];
  } = $props();

  let sparkPath = $derived.by(() => {
    if (data.length < 2) return "";
    const max = Math.max(...data) || 1;
    const w = 100;
    const h = 40;
    const step = w / (data.length - 1);
    return data
      .map((v, i) => {
        const x = i * step;
        const y = h - (v / max) * (h - 4) - 2;
        return `${i === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`;
      })
      .join(" ");
  });

  let fillPath = $derived.by(() => {
    if (!sparkPath) return "";
    const w = 100;
    const h = 40;
    const step = w / (data.length - 1);
    const lastX = (data.length - 1) * step;
    return `${sparkPath} L${lastX.toFixed(1)},${h} L0,${h} Z`;
  });
</script>

<div class="stat-card">
  <svg class="sparkline" viewBox="0 0 100 40" preserveAspectRatio="none">
    {#if fillPath}
      <defs>
        <linearGradient id="grad-{title}" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color={color} stop-opacity="0.3" />
          <stop offset="100%" stop-color={color} stop-opacity="0.05" />
        </linearGradient>
      </defs>
      <path d={fillPath} fill="url(#grad-{title})" />
      <path d={sparkPath} fill="none" stroke={color} stroke-width="1.5" stroke-opacity="0.7" stroke-linecap="round" stroke-linejoin="round" vector-effect="non-scaling-stroke" />
    {/if}
  </svg>
  <span class="card-title">{title}</span>
  <span class="card-value" style:color={color}>{value}</span>
  <span class="card-hint">60 min</span>
</div>

<style>
  .stat-card {
    position: relative;
    background: #313244;
    border: 1px solid #45475a;
    border-radius: 8px;
    padding: 10px 12px;
    min-height: 60px;
    overflow: hidden;
  }

  .sparkline {
    position: absolute;
    bottom: 0;
    left: 0;
    right: 0;
    height: 55%;
    pointer-events: none;
  }

  .card-title {
    display: block;
    font-size: 0.65rem;
    font-weight: 600;
    color: #a6adc8;
    text-transform: uppercase;
    letter-spacing: 0.03em;
  }

  .card-value {
    display: block;
    font-size: 1.5rem;
    font-weight: 700;
    margin-top: 2px;
    position: relative;
  }

  .card-hint {
    position: absolute;
    bottom: 4px;
    right: 8px;
    font-size: 0.5rem;
    color: #585b70;
  }
</style>
