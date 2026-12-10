<script lang="ts">
  let { title = "Connection Activity", allowed = [], blocked = [], labels = [] }: {
    title?: string;
    allowed?: number[];
    blocked?: number[];
    labels?: string[];
  } = $props();

  const W = 500;
  const H = 200;
  const PAD = { top: 10, right: 12, bottom: 22, left: 12 };

  let maxVal = $derived(Math.max(...allowed, ...blocked, 1));

  function smoothLine(data: number[]): string {
    if (data.length < 2) return "";
    const cw = W - PAD.left - PAD.right;
    const ch = H - PAD.top - PAD.bottom;
    const step = cw / (data.length - 1);
    const pts = data.map((v, i) => ({
      x: PAD.left + i * step,
      y: PAD.top + ch - (v / maxVal) * ch,
    }));

    const yMin = PAD.top;
    const yMax = PAD.top + ch;
    let d = `M${pts[0].x.toFixed(1)},${pts[0].y.toFixed(1)}`;
    for (let i = 0; i < pts.length - 1; i++) {
      const p0 = pts[Math.max(0, i - 1)];
      const p1 = pts[i];
      const p2 = pts[i + 1];
      const p3 = pts[Math.min(pts.length - 1, i + 2)];
      const t = 0.3;
      const cp1x = p1.x + (p2.x - p0.x) * t;
      const cp1y = Math.min(yMax, Math.max(yMin, p1.y + (p2.y - p0.y) * t));
      const cp2x = p2.x - (p3.x - p1.x) * t;
      const cp2y = Math.min(yMax, Math.max(yMin, p2.y - (p3.y - p1.y) * t));
      d += ` C${cp1x.toFixed(1)},${cp1y.toFixed(1)} ${cp2x.toFixed(1)},${cp2y.toFixed(1)} ${p2.x.toFixed(1)},${p2.y.toFixed(1)}`;
    }
    return d;
  }

  function areaPath(data: number[]): string {
    const line = smoothLine(data);
    if (!line) return "";
    const cw = W - PAD.left - PAD.right;
    const lastX = PAD.left + (data.length - 1) * (cw / (data.length - 1));
    return `${line} L${lastX.toFixed(1)},${H - PAD.bottom} L${PAD.left},${H - PAD.bottom} Z`;
  }

  function linePath(data: number[]): string {
    return smoothLine(data);
  }

  let labelPositions = $derived.by(() => {
    if (labels.length < 2) return [];
    const cw = W - PAD.left - PAD.right;
    const step = cw / (labels.length - 1);
    const maxLabels = Math.floor(cw / 50);
    const labelStep = Math.max(Math.ceil(labels.length / maxLabels), 1);
    const positions: { x: number; text: string }[] = [];
    for (let i = 0; i < labels.length; i += labelStep) {
      positions.push({ x: PAD.left + i * step, text: labels[i] });
    }
    return positions;
  });
</script>

<div class="timeline-container">
  <svg viewBox="0 0 {W} {H}" preserveAspectRatio="xMidYMid meet" class="timeline">
    <!-- grid lines -->
    {#each [0.25, 0.5, 0.75] as frac}
      <line
        x1={PAD.left} y1={PAD.top + (H - PAD.top - PAD.bottom) * (1 - frac)}
        x2={W - PAD.right} y2={PAD.top + (H - PAD.top - PAD.bottom) * (1 - frac)}
        stroke="#45475a" stroke-opacity="0.3" stroke-width="0.5"
      />
    {/each}

    <!-- max value label -->
    <text x={PAD.left + 2} y={PAD.top + 10} fill="#585b70" font-size="7">{maxVal}</text>

    {#if allowed.length >= 2}
      <!-- allowed area -->
      <defs>
        <linearGradient id="tl-green" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="#a6e3a1" stop-opacity="0.25" />
          <stop offset="100%" stop-color="#a6e3a1" stop-opacity="0.03" />
        </linearGradient>
        <linearGradient id="tl-red" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stop-color="#f38ba8" stop-opacity="0.25" />
          <stop offset="100%" stop-color="#f38ba8" stop-opacity="0.03" />
        </linearGradient>
      </defs>
      <path d={areaPath(allowed)} fill="url(#tl-green)" />
      <path d={linePath(allowed)} fill="none" stroke="#a6e3a1" stroke-width="1.5" />
      <!-- blocked area -->
      <path d={areaPath(blocked)} fill="url(#tl-red)" />
      <path d={linePath(blocked)} fill="none" stroke="#f38ba8" stroke-width="1.5" />
    {:else}
      <text x={W / 2} y={H / 2} text-anchor="middle" fill="#585b70" font-size="10">No data yet</text>
    {/if}

    <!-- time labels -->
    {#each labelPositions as lbl}
      <text x={lbl.x} y={H - 4} fill="#585b70" font-size="7" text-anchor="start">{lbl.text}</text>
    {/each}
  </svg>
</div>

<style>
  .timeline-container {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
  }

  .timeline {
    width: 100%;
    flex: 1;
    min-height: 0;
  }
</style>
