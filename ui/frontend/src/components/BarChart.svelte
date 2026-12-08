<script lang="ts">
  const COLORS = ["#89b4fa", "#a6e3a1", "#f38ba8", "#fab387", "#cba6f7", "#94e2d5", "#f9e2af", "#f5c2e7"];

  let { title = "", items = [] }: {
    title?: string;
    items?: [string, number][];
  } = $props();

  let maxVal = $derived(items.length > 0 ? Math.max(...items.map(i => i[1])) : 1);
</script>

<div class="bar-chart">
  <span class="chart-title">{title}</span>
  {#if items.length === 0}
    <div class="empty">No data</div>
  {:else}
    <div class="bars">
      {#each items.slice(0, 8) as [name, count], i}
        {@const pct = maxVal > 0 ? (count / maxVal) * 100 : 0}
        {@const color = COLORS[i % COLORS.length]}
        {@const displayName = name.includes("/") ? name.split("/").pop() : name}
        <div class="row">
          <span class="label" title={name}>{displayName}</span>
          <div class="bar-track">
            <div class="bar-fill" style:width="{pct}%" style:background={color}></div>
          </div>
          <span class="count">{count}</span>
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .bar-chart {
    display: flex;
    flex-direction: column;
  }

  .chart-title {
    font-size: 0.75rem;
    font-weight: 700;
    color: #cdd6f4;
    margin-bottom: 10px;
  }

  .empty {
    color: #585b70;
    font-size: 0.8rem;
    padding: 1rem 0;
  }

  .bars {
    display: flex;
    flex-direction: column;
    gap: 3px;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .label {
    width: 90px;
    font-size: 0.7rem;
    color: #a6adc8;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    flex-shrink: 0;
  }

  .bar-track {
    flex: 1;
    height: 14px;
    background: transparent;
    border-radius: 3px;
    overflow: hidden;
  }

  .bar-fill {
    height: 100%;
    border-radius: 3px;
    opacity: 0.8;
    transition: width 0.3s ease;
  }

  .count {
    font-size: 0.65rem;
    color: #a6adc8;
    min-width: 30px;
    text-align: right;
  }
</style>
