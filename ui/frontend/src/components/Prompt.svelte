<script lang="ts">
  let { connection, onverdict }: { connection: any; onverdict: (action: string, duration: string) => void } = $props();
  let duration = $state("once");
  let countdown = $state(15);

  let timer = setInterval(() => {
    countdown--;
    if (countdown <= 0) {
      clearInterval(timer);
      onverdict("deny", "once");
    }
  }, 1000);

  $effect(() => {
    return () => clearInterval(timer);
  });
</script>

<div class="overlay">
  <div class="prompt">
    <div class="header">
      <h2>Connection Request</h2>
      <span class="countdown" class:urgent={countdown <= 5}>{countdown}s</span>
    </div>

    <div class="details">
      <div class="process">
        <span class="label">Process</span>
        <span class="value">{connection.process?.comm ?? "unknown"}</span>
      </div>
      <div class="path">
        <span class="label">Path</span>
        <span class="value mono">{connection.process?.path ?? "—"}</span>
      </div>
      <div class="dest">
        <span class="label">Destination</span>
        <span class="value mono">
          {connection.dst_host || connection.dst_ip}:{connection.dst_port}
        </span>
      </div>
      <div class="proto">
        <span class="label">Protocol</span>
        <span class="value">{connection.protocol}</span>
      </div>
      {#if connection.process?.cmdline}
        <div class="cmdline">
          <span class="label">Command</span>
          <span class="value mono">{connection.process.cmdline}</span>
        </div>
      {/if}
      {#if connection.process?.pid}
        <div class="pid">
          <span class="label">PID</span>
          <span class="value">{connection.process.pid}</span>
        </div>
      {/if}
    </div>

    <div class="duration-select">
      <label>
        <input type="radio" bind:group={duration} value="once" />
        This time only
      </label>
      <label>
        <input type="radio" bind:group={duration} value="session" />
        Until restart
      </label>
      <label>
        <input type="radio" bind:group={duration} value="always" />
        Always
      </label>
    </div>

    <div class="actions">
      <button class="deny" onclick={() => onverdict("deny", duration)}>
        Deny
      </button>
      <button class="allow" onclick={() => onverdict("allow", duration)}>
        Allow
      </button>
    </div>
  </div>
</div>

<style>
  .overlay {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.7);
    display: flex;
    align-items: center;
    justify-content: center;
    z-index: 1000;
  }

  .prompt {
    background: #161b22;
    border: 1px solid #30363d;
    border-radius: 12px;
    width: 480px;
    overflow: hidden;
  }

  .header {
    padding: 1rem 1.5rem;
    border-bottom: 1px solid #21262d;
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .header h2 {
    margin: 0;
    font-size: 1.1rem;
  }

  .countdown {
    font-size: 0.85rem;
    color: #8b949e;
    font-weight: 600;
  }

  .countdown.urgent {
    color: #f85149;
  }

  .details {
    padding: 1rem 1.5rem;
    display: flex;
    flex-direction: column;
    gap: 0.75rem;
  }

  .details > div {
    display: flex;
    align-items: baseline;
    gap: 0.75rem;
  }

  .label {
    color: #8b949e;
    font-size: 0.8rem;
    min-width: 80px;
    flex-shrink: 0;
  }

  .value {
    color: #e1e4e8;
    font-weight: 500;
    word-break: break-all;
  }

  .mono {
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.85rem;
  }

  .duration-select {
    padding: 0.75rem 1.5rem;
    border-top: 1px solid #21262d;
    display: flex;
    gap: 1rem;
  }

  .duration-select label {
    display: flex;
    align-items: center;
    gap: 0.35rem;
    font-size: 0.85rem;
    color: #8b949e;
    cursor: pointer;
  }

  .actions {
    padding: 1rem 1.5rem;
    border-top: 1px solid #21262d;
    display: flex;
    gap: 0.75rem;
    justify-content: flex-end;
  }

  button {
    padding: 0.5rem 1.5rem;
    border: none;
    border-radius: 6px;
    font-size: 0.9rem;
    font-weight: 600;
    cursor: pointer;
  }

  .deny {
    background: #da3633;
    color: white;
  }

  .deny:hover {
    background: #f85149;
  }

  .allow {
    background: #238636;
    color: white;
  }

  .allow:hover {
    background: #2ea043;
  }
</style>
