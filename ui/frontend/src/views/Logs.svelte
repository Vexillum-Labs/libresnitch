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
      <div class="filter-btns">
        <button class="filter-btn" class:active={levelFilter === "all"} onclick={() => levelFilter = "all"}>All</button>
        <button class="filter-btn" class:active={levelFilter === "info"} onclick={() => levelFilter = "info"}>Info</button>
        <button class="filter-btn warn" class:active={levelFilter === "warn"} onclick={() => levelFilter = "warn"}>Warn</button>
        <button class="filter-btn err" class:active={levelFilter === "error"} onclick={() => levelFilter = "error"}>Error</button>
      </div>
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

  .filter-btns {
    display: flex;
    gap: 2px;
    background: #1e1e2e;
    border-radius: 6px;
    padding: 2px;
    border: 1px solid #313244;
  }

  .filter-btn {
    background: transparent;
    color: #6c7086;
    border: none;
    border-radius: 4px;
    padding: 3px 10px;
    font-size: 0.75rem;
    cursor: pointer;
    font-weight: 500;
  }

  .filter-btn:hover { background: #313244; color: #cdd6f4; }
  .filter-btn.active { background: #45475a; color: #cdd6f4; }
  .filter-btn.warn.active { background: #f9e2af33; color: #f9e2af; }
  .filter-btn.err.active { background: #f38ba833; color: #f38ba8; }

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
