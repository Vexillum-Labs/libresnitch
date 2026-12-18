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
    const pts = data.map((v, i) => ({
      x: i * step,
      y: h - (v / max) * (h - 4) - 2,
    }));

    let d = `M${pts[0].x.toFixed(1)},${pts[0].y.toFixed(1)}`;
    for (let i = 0; i < pts.length - 1; i++) {
      const p0 = pts[Math.max(0, i - 1)];
      const p1 = pts[i];
      const p2 = pts[i + 1];
      const p3 = pts[Math.min(pts.length - 1, i + 2)];
      const t = 0.3;
      const cp1x = p1.x + (p2.x - p0.x) * t;
      const cp1y = Math.min(h, Math.max(0, p1.y + (p2.y - p0.y) * t));
      const cp2x = p2.x - (p3.x - p1.x) * t;
      const cp2y = Math.min(h, Math.max(0, p2.y - (p3.y - p1.y) * t));
      d += ` C${cp1x.toFixed(1)},${cp1y.toFixed(1)} ${cp2x.toFixed(1)},${cp2y.toFixed(1)} ${p2.x.toFixed(1)},${p2.y.toFixed(1)}`;
    }
    return d;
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
    right: 0;
    width: 55%;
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
    position: relative;
    z-index: 1;
  }

  .card-value {
    display: block;
    font-size: 1.5rem;
    font-weight: 700;
    margin-top: 2px;
    position: relative;
    z-index: 1;
    text-shadow: 0 1px 4px rgba(0, 0, 0, 0.4);
  }

  .card-hint {
    position: absolute;
    top: 10px;
    right: 12px;
    font-size: 0.5rem;
    color: #585b70;
    z-index: 1;
  }
</style>
