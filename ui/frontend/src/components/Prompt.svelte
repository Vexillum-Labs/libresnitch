<script lang="ts">
  import { getBackend } from "../lib/wails";

  let { connection, onverdict, queueSize = 0, compact = false }: { connection: any; onverdict: (action: string, duration: string, ruleInfo?: { scope: string; action: string; processPath: string; destHost: string; wildcardDomain: string; destPort: string; trial?: boolean }) => void; queueSize?: number; compact?: boolean } = $props();
  let isUnknownProcess = $derived(!connection.process?.path && (!connection.process?.comm || connection.process?.comm === "unknown"));
  let duration = $state("once");
  let ruleScope = $state("none");
  let countdown = $state(15);
  let trial = $state(false);

  // Auto-default to "Host + Always" for unknown processes
  $effect(() => {
    if (isUnknownProcess) {
      ruleScope = "dest";
      duration = "always";
    } else {
      ruleScope = "none";
      duration = "once";
    }
  });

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

  // Auto-select "always" when a rule scope is chosen
  $effect(() => {
    if (ruleScope !== "none" && duration === "once") {
      duration = "always";
    }
  });

  let processName = $derived(connection.process?.comm ?? "unknown");
  let processPath = $derived(connection.process?.path ?? "");
  let destHost = $derived(connection.dst_host || connection.dst_ip);
  let destPort = $derived(String(connection.dst_port || ""));
  let wildcardDomain = $derived.by(() => {
    const h = connection.dst_host || "";
    const parts = h.split(".");
    if (parts.length >= 3) return "*." + parts.slice(-2).join(".");
    if (parts.length === 2 && h.includes(".")) return "*." + h;
    return "";
  });

  async function handleVerdict(action: string) {
    clearInterval(timer);

    // Create rule if scope selected
    if (ruleScope !== "none" && duration !== "once") {
      const api = getBackend();
      if (api) {
        let operator = "";
        let operand = "";
        let name = "";

        switch (ruleScope) {
          case "process":
            operator = "process_path";
            operand = processPath || processName;
            name = `${action === "allow" ? "Allow" : "Deny"} ${processName}`;
            break;
          case "dest":
            operator = connection.dst_host ? "dest_host" : "dest_ip";
            operand = destHost;
            name = `${action === "allow" ? "Allow" : "Deny"} to ${destHost}`;
            break;
          case "port":
            operator = "dest_port";
            operand = destPort;
            name = `${action === "allow" ? "Allow" : "Deny"} port ${destPort}`;
            break;
          case "domain":
            operator = "dest_host";
            operand = wildcardDomain;
            name = `${action === "allow" ? "Allow" : "Deny"} ${wildcardDomain}`;
            break;
          case "process_dest":
            operator = "simple";
            operand = processPath || processName;
            name = `${action === "allow" ? "Allow" : "Deny"} ${processName} → ${destHost}`;
            break;
        }

        if (operator && operand) {
          try {
            await api.AddRuleEx(name, action, operator, operand, duration, false, trial);
          } catch (e) {
            console.error("Failed to create rule:", e);
          }
        }
      }
    }

    const verdictDuration = ruleScope !== "none" ? "once" : duration;
    onverdict(action, verdictDuration, ruleScope !== "none" ? { scope: ruleScope, action, processPath, destHost, wildcardDomain, destPort, trial } : undefined);
  }
</script>

<div class="overlay" class:compact>
  <div class="prompt" class:compact>
    <div class="header">
      <svg class="header-icon" viewBox="0 0 20 20" fill="none" stroke="#58a6ff" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
        <path d="M10 2 L17 6 L17 11 C17 15 13 18 10 19 C7 18 3 15 3 11 L3 6 Z" />
        <line x1="10" y1="8" x2="10" y2="12" /><circle cx="10" cy="14" r="0.5" fill="#58a6ff" />
      </svg>
      <h2>Connection Request</h2>
      {#if queueSize > 0}<span class="queue-badge">+{queueSize} queued</span>{/if}
      <span class="countdown" class:urgent={countdown <= 5}>{countdown}s</span>
    </div>

    <div class="details">
      <div class="row">
        <span class="label">Process</span>
        <span class="value process-name">{processName}</span>
      </div>
      {#if processPath}
        <div class="row">
          <span class="label">Path</span>
          <span class="value mono truncate" title={processPath}>{processPath}</span>
        </div>
      {/if}
      <div class="row">
        <span class="label">Destination</span>
        <span class="value mono truncate" title="{destHost}:{destPort}">{destHost}:{destPort}</span>
      </div>
      <div class="row">
        <span class="label">Protocol</span>
        <span class="value">{connection.protocol}</span>
      </div>
      {#if connection.process?.cmdline}
        <div class="row">
          <span class="label">Command</span>
          <span class="value mono small truncate" title={connection.process.cmdline}>{connection.process.cmdline}</span>
        </div>
      {/if}
      {#if connection.process?.pid}
        <div class="row">
          <span class="label">PID</span>
          <span class="value">{connection.process.pid}</span>
        </div>
      {/if}
    </div>

    <div class="rule-section">
      <span class="section-title">Create rule for</span>
      <div class="rule-options">
        <label class:selected={ruleScope === "none"}>
          <input type="radio" bind:group={ruleScope} value="none" />
          No rule
        </label>
        {#if processPath}
          <label class:selected={ruleScope === "process"}>
            <input type="radio" bind:group={ruleScope} value="process" />
            App: <span class="rule-value">{processName}</span>
          </label>
        {/if}
        <label class:selected={ruleScope === "dest"}>
          <input type="radio" bind:group={ruleScope} value="dest" />
          Host: <span class="rule-value">{destHost}</span>
        </label>
        {#if wildcardDomain}
          <label class:selected={ruleScope === "domain"}>
            <input type="radio" bind:group={ruleScope} value="domain" />
            Domain: <span class="rule-value">{wildcardDomain}</span>
          </label>
        {/if}
        <label class:selected={ruleScope === "port"}>
          <input type="radio" bind:group={ruleScope} value="port" />
          Port: <span class="rule-value">{destPort}</span>
        </label>
      </div>
    </div>

    <div class="duration-select">
      <span class="section-title">Duration</span>
      <div class="duration-options">
        <label class:selected={duration === "once"}>
          <input type="radio" bind:group={duration} value="once" />
          This time
        </label>
        <label class:selected={duration === "5m"}>
          <input type="radio" bind:group={duration} value="5m" />
          5 min
        </label>
        <label class:selected={duration === "30m"}>
          <input type="radio" bind:group={duration} value="30m" />
          30 min
        </label>
        <label class:selected={duration === "session"}>
          <input type="radio" bind:group={duration} value="session" />
          Until restart
        </label>
        <label class:selected={duration === "always"}>
          <input type="radio" bind:group={duration} value="always" />
          Always
        </label>
      </div>
      {#if ruleScope !== "none" && duration === "always"}
        <label class="trial-toggle" class:active={trial}>
          <input type="checkbox" bind:checked={trial} />
          <span class="trial-label">Trial mode</span>
          <span class="trial-hint">auto-reverts in 10 min if not confirmed</span>
        </label>
      {/if}
    </div>

    <div class="actions">
      <button class="deny" onclick={() => handleVerdict("deny")}>
        Deny
      </button>
      <button class="allow" onclick={() => handleVerdict("allow")}>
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

  .overlay.compact {
    background: #161b22;
  }

  .prompt {
    background: #161b22;
    border: 1px solid #30363d;
    border-radius: 12px;
    width: 500px;
    max-height: calc(100vh - 2rem);
    overflow-y: auto;
    overflow-x: hidden;
  }

  .prompt.compact {
    width: 100%;
    max-height: 100vh;
    border: none;
    border-radius: 0;
    overflow: hidden;
  }

  .header {
    padding: 0.75rem 1.25rem;
    border-bottom: 1px solid #21262d;
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .header-icon {
    width: 20px;
    height: 20px;
    flex-shrink: 0;
  }

  .header h2 { margin: 0 0 0 0.5rem; font-size: 1rem; flex: 1; }

  .process-name {
    color: #58a6ff;
    font-weight: 600;
  }

  .countdown {
    font-size: 0.85rem;
    color: #8b949e;
    font-weight: 600;
  }

  .countdown.urgent { color: #f85149; }

  .queue-badge {
    font-size: 0.7rem;
    color: #f9e2af;
    background: rgba(249, 226, 175, 0.1);
    padding: 0.1rem 0.4rem;
    border-radius: 4px;
    flex-shrink: 0;
  }

  .details {
    padding: 0.75rem 1.25rem;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .row {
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
    min-width: 0;
  }

  .truncate {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .mono { font-family: "SF Mono", "Fira Code", monospace; font-size: 0.85rem; }
  .small { font-size: 0.75rem; }

  .rule-section, .duration-select {
    padding: 0.6rem 1.25rem;
    border-top: 1px solid #21262d;
  }

  .section-title {
    display: block;
    font-size: 0.7rem;
    font-weight: 600;
    color: #8b949e;
    text-transform: uppercase;
    letter-spacing: 0.03em;
    margin-bottom: 0.4rem;
  }

  .rule-options, .duration-options {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }

  .rule-options label, .duration-options label {
    display: flex;
    align-items: center;
    gap: 0.3rem;
    font-size: 0.8rem;
    color: #8b949e;
    cursor: pointer;
    padding: 0.25rem 0.5rem;
    border-radius: 6px;
    border: 1px solid transparent;
    transition: all 0.15s;
  }

  .rule-options label:hover, .duration-options label:hover {
    background: #21262d;
  }

  .rule-options label.selected, .duration-options label.selected {
    background: rgba(88, 166, 255, 0.1);
    border-color: #58a6ff;
    color: #e1e4e8;
  }

  .rule-options input, .duration-options input {
    display: none;
  }

  .rule-value {
    color: #58a6ff;
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.75rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    max-width: 200px;
    display: inline-block;
    vertical-align: middle;
  }

  .trial-toggle {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    margin-top: 0.5rem;
    padding: 0.3rem 0.5rem;
    border-radius: 6px;
    border: 1px solid #30363d;
    cursor: pointer;
    font-size: 0.8rem;
    color: #8b949e;
    transition: all 0.15s;
  }

  .trial-toggle:hover { background: #21262d; }

  .trial-toggle.active {
    border-color: #f9e2af;
    color: #f9e2af;
    background: rgba(249, 226, 175, 0.08);
  }

  .trial-toggle input { display: none; }

  .trial-label { font-weight: 600; }

  .trial-hint {
    font-size: 0.7rem;
    color: #585b70;
  }

  .trial-toggle.active .trial-hint { color: #a6946e; }

  .actions {
    padding: 0.75rem 1.25rem;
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

  .deny { background: #da3633; color: white; }
  .deny:hover { background: #f85149; }
  .allow { background: #238636; color: white; }
  .allow:hover { background: #2ea043; }
</style>
