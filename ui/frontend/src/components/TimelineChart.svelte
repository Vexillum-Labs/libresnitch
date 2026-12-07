<script lang="ts">
  let { title = "Connection Activity", allowed = [], blocked = [], labels = [] }: {
    title?: string;
    allowed?: number[];
    blocked?: number[];
    labels?: string[];
  } = $props();

  const W = 600;
  const H = 160;
  const PAD = { top: 28, right: 12, bottom: 22, left: 12 };

  let maxVal = $derived(Math.max(...allowed, ...blocked, 1));

  function areaPath(data: number[]): string {
    if (data.length < 2) return "";
    const cw = W - PAD.left - PAD.right;
    const ch = H - PAD.top - PAD.bottom;
    const step = cw / (data.length - 1);

    const line = data.map((v, i) => {
      const x = PAD.left + i * step;
      const y = PAD.top + ch - (v / maxVal) * ch;
      return `${i === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`;
    }).join(" ");

    const lastX = PAD.left + (data.length - 1) * step;
    return `${line} L${lastX.toFixed(1)},${H - PAD.bottom} L${PAD.left},${H - PAD.bottom} Z`;
  }

  function linePath(data: number[]): string {
    if (data.length < 2) return "";
    const cw = W - PAD.left - PAD.right;
    const ch = H - PAD.top - PAD.bottom;
    const step = cw / (data.length - 1);

    return data.map((v, i) => {
      const x = PAD.left + i * step;
      const y = PAD.top + ch - (v / maxVal) * ch;
      return `${i === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`;
    }).join(" ");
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
    <!-- title -->
    <text x={PAD.left} y="16" fill="#cdd6f4" font-size="11" font-weight="bold">{title}</text>

    <!-- legend -->
    <circle cx={PAD.left + 150} cy="12" r="4" fill="#a6e3a1" />
    <text x={PAD.left + 158} y="16" fill="#a6adc8" font-size="8">Allowed</text>
    <circle cx={PAD.left + 210} cy="12" r="4" fill="#f38ba8" />
    <text x={PAD.left + 218} y="16" fill="#a6adc8" font-size="8">Blocked</text>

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
  }

  .timeline {
    width: 100%;
    height: auto;
  }
</style>
