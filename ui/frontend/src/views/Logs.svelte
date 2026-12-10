<script lang="ts">
  import { appLog, type LogEntry } from "../lib/logs";

  let entries: LogEntry[] = $state(appLog.getAll());
  let levelFilter = $state("all");

  let filtered = $derived(
    levelFilter === "all" ? entries : entries.filter(e => e.level === levelFilter)
  );

  if (typeof window !== "undefined") {
    appLog.subscribe(() => {
      entries = appLog.getAll();
    });
  }

  function formatTime(ts: number) {
    return new Date(ts).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false });
  }

  function levelClass(level: string) {
    if (level === "error") return "lvl-error";
    if (level === "warn") return "lvl-warn";
    return "lvl-info";
  }
</script>

<div class="logs">
  <div class="header">
    <h2>Application Logs</h2>
    <div class="controls">
      <select bind:value={levelFilter}>
        <option value="all">All</option>
        <option value="info">Info</option>
        <option value="warn">Warning</option>
        <option value="error">Error</option>
      </select>
      <span class="count">{filtered.length} entries</span>
      <button class="clear-btn" onclick={() => appLog.clear()}>Clear</button>
    </div>
  </div>
  <div class="log-list">
    {#each filtered as entry}
      <div class="log-row {levelClass(entry.level)}">
        <span class="log-time">{formatTime(entry.timestamp)}</span>
        <span class="log-level">{entry.level.toUpperCase()}</span>
        <span class="log-source">{entry.source}</span>
        <span class="log-msg">{entry.message}</span>
      </div>
    {/each}
    {#if filtered.length === 0}
      <div class="empty">No log entries</div>
    {/if}
  </div>
</div>

<style>
  .logs {
    display: flex;
    flex-direction: column;
    height: 100%;
    padding: 16px;
    gap: 12px;
  }

  .header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-shrink: 0;
  }

  .header h2 {
    margin: 0;
    font-size: 1.1rem;
    color: #cdd6f4;
  }

  .controls {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .controls select {
    background: #313244;
    color: #cdd6f4;
    border: 1px solid #45475a;
    border-radius: 4px;
    padding: 4px 8px;
    font-size: 0.8rem;
    cursor: pointer;
  }

  .controls select option {
    background: #313244;
    color: #cdd6f4;
  }

  .count {
    font-size: 0.8rem;
    color: #6c7086;
  }

  .clear-btn {
    background: #313244;
    color: #cdd6f4;
    border: none;
    border-radius: 4px;
    padding: 4px 10px;
    font-size: 0.8rem;
    cursor: pointer;
  }

  .clear-btn:hover {
    background: #45475a;
  }

  .log-list {
    flex: 1;
    overflow-y: auto;
    font-family: "JetBrains Mono", "Fira Code", monospace;
    font-size: 0.78rem;
    line-height: 1.6;
  }

  .log-row {
    display: flex;
    gap: 10px;
    padding: 2px 6px;
    border-bottom: 1px solid #181825;
  }

  .log-row:hover {
    background: #1e1e2e;
  }

  .log-time {
    color: #6c7086;
    flex-shrink: 0;
    width: 70px;
  }

  .log-level {
    flex-shrink: 0;
    width: 48px;
    font-weight: 600;
  }

  .lvl-info .log-level { color: #89b4fa; }
  .lvl-warn .log-level { color: #f9e2af; }
  .lvl-error .log-level { color: #f38ba8; }

  .log-source {
    color: #a6adc8;
    flex-shrink: 0;
    width: 90px;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .log-msg {
    color: #cdd6f4;
    word-break: break-word;
  }

  .empty {
    text-align: center;
    padding: 32px;
    color: #6c7086;
  }
</style>
