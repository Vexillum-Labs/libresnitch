<script lang="ts">
  import { getBackend } from "../lib/wails";

  let daemonAddr = $state("localhost:50051");
  let defaultAction = $state("prompt");
  let promptTimeout = $state(15);
  let startMinimized = $state(false);
  let saved = $state(false);
  let error = $state("");
  let showAdvanced = $state(false);
  let dbStats: any = $state(null);
  let dbMaxSize = $state(256);
  let dbSizeSaving = $state(false);

  // DNS resolver state
  let dnsEnabled = $state(false);
  let dnsProtocol = $state("doh");
  let dnsUpstream = $state("https://cloudflare-dns.com/dns-query");
  let dnsFallback = $state("1.1.1.1:53");
  let dnsRunning = $state(false);
  let dnsSaving = $state(false);
  let dnsSaved = $state(false);

  const dnsPresets: Record<string, { name: string; doh: string; dot: string }> = {
    cloudflare: { name: "Cloudflare", doh: "https://cloudflare-dns.com/dns-query", dot: "1.1.1.1:853" },
    google: { name: "Google", doh: "https://dns.google/dns-query", dot: "8.8.8.8:853" },
    quad9: { name: "Quad9", doh: "https://dns.quad9.net/dns-query", dot: "9.9.9.9:853" },
    surfshark: { name: "Surfshark", doh: "https://dns.surfshark.com/dns-query", dot: "dns.surfshark.com:853" },
    nextdns: { name: "NextDNS", doh: "https://dns.nextdns.io", dot: "dns.nextdns.io:853" },
    mullvad: { name: "Mullvad", doh: "https://dns.mullvad.net/dns-query", dot: "dns.mullvad.net:853" },
    adguard: { name: "AdGuard", doh: "https://dns.adguard-dns.com/dns-query", dot: "dns.adguard-dns.com:853" },
  };

  let selectedPreset = $state("custom");

  async function loadSettings() {
    const backend = getBackend();
    if (!backend) return;
    try {
      const s = await backend.LoadSettings();
      daemonAddr = (s.daemon_addr as string) ?? "localhost:50051";
      defaultAction = (s.default_action as string) ?? "prompt";
      promptTimeout = (s.prompt_timeout as number) ?? 15;
      startMinimized = (s.start_minimized as boolean) ?? false;
    } catch {
      // use defaults
    }
  }

  async function save() {
    error = "";
    const backend = getBackend();
    if (!backend) return;
    try {
      await backend.SaveSettings(daemonAddr, defaultAction, promptTimeout, startMinimized);
      saved = true;
      setTimeout(() => (saved = false), 2000);
    } catch (e: any) {
      error = e?.message ?? String(e);
    }
  }

  async function loadDBStats() {
    const backend = getBackend();
    if (!backend) return;
    try {
      dbStats = await backend.GetDBStats();
      if (dbStats?.max_size_mb && !dbSizeSaving) {
        dbMaxSize = dbStats.max_size_mb as number;
      }
    } catch {
      dbStats = null;
    }
  }

  async function saveDBMaxSize() {
    const backend = getBackend();
    if (!backend) return;
    dbSizeSaving = true;
    try {
      await backend.SetDBMaxSize(dbMaxSize);
      await loadDBStats();
    } catch (e: any) {
      error = e?.message ?? String(e);
    }
    dbSizeSaving = false;
  }

  async function loadDNSConfig() {
    const backend = getBackend();
    if (!backend) return;
    try {
      const cfg = await backend.GetDNSConfig();
      dnsEnabled = (cfg.enabled as boolean) ?? false;
      dnsProtocol = (cfg.protocol as string) || "doh";
      dnsUpstream = (cfg.upstream as string) || "https://cloudflare-dns.com/dns-query";
      dnsFallback = (cfg.fallback as string) || "1.1.1.1:53";
      dnsRunning = (cfg.running as boolean) ?? false;

      // Try to match a preset
      selectedPreset = "custom";
      for (const [key, preset] of Object.entries(dnsPresets)) {
        if ((dnsProtocol === "doh" && dnsUpstream === preset.doh) ||
            (dnsProtocol === "dot" && dnsUpstream === preset.dot)) {
          selectedPreset = key;
          break;
        }
      }
    } catch {
      // resolver not available
    }
  }

  function applyPreset(key: string) {
    selectedPreset = key;
    if (key === "custom") return;
    const preset = dnsPresets[key];
    if (!preset) return;
    dnsUpstream = dnsProtocol === "dot" ? preset.dot : preset.doh;
  }

  function onProtocolChange() {
    if (selectedPreset !== "custom") {
      const preset = dnsPresets[selectedPreset];
      if (preset) {
        dnsUpstream = dnsProtocol === "dot" ? preset.dot : preset.doh;
      }
    }
  }

  async function saveDNSConfig() {
    const backend = getBackend();
    if (!backend) return;
    dnsSaving = true;
    try {
      await backend.SetDNSConfig(dnsEnabled, dnsProtocol, dnsUpstream, dnsFallback);
      dnsSaved = true;
      setTimeout(() => (dnsSaved = false), 2000);
    } catch (e: any) {
      error = e?.message ?? String(e);
    }
    dnsSaving = false;
  }

  if (typeof window !== "undefined") {
    loadSettings();
    loadDBStats();
    loadDNSConfig();
    setInterval(loadDBStats, 10000);
  }
</script>

<div class="settings">
  <h2>Settings</h2>

  <div class="section">
    <h3>Default Behavior</h3>
    <div class="field">
      <label for="default-action">When no rule matches</label>
      <select id="default-action" bind:value={defaultAction}>
        <option value="prompt">Prompt user</option>
        <option value="allow">Allow</option>
        <option value="deny">Deny</option>
      </select>
    </div>
    <div class="field">
      <label for="prompt-timeout">Prompt timeout (seconds)</label>
      <input id="prompt-timeout" type="number" bind:value={promptTimeout} min="5" max="60" />
      <span class="hint">Auto-deny after this many seconds if no response</span>
    </div>
  </div>

  <div class="section">
    <h3>Startup</h3>
    <div class="field">
      <label class="toggle-row">
        <input type="checkbox" bind:checked={startMinimized} class="toggle-input" />
        <span class="toggle-label">Start minimized to system tray</span>
      </label>
      <span class="hint">When enabled, LibreSnitch starts hidden in the system tray instead of opening the main window</span>
    </div>
  </div>

  <div class="section">
    <h3>DNS Resolver</h3>
    <div class="dns-status">
      <span class="dns-indicator" class:dns-active={dnsRunning}></span>
      <span class="dns-status-text">{dnsRunning ? "Resolver running" : "Resolver stopped"}</span>
    </div>
    <div class="field">
      <label class="toggle-row">
        <input type="checkbox" bind:checked={dnsEnabled} class="toggle-input" />
        <span class="toggle-label">Enable encrypted DNS resolver</span>
      </label>
      <span class="hint">Intercept DNS queries and forward them encrypted via DoH or DoT</span>
    </div>
    {#if dnsEnabled}
      <div class="field">
        <label for="dns-preset">DNS Provider</label>
        <select id="dns-preset" bind:value={selectedPreset} onchange={() => applyPreset(selectedPreset)}>
          {#each Object.entries(dnsPresets) as [key, preset]}
            <option value={key}>{preset.name}</option>
          {/each}
          <option value="custom">Custom</option>
        </select>
      </div>
      <div class="field">
        <label for="dns-protocol">Protocol</label>
        <select id="dns-protocol" bind:value={dnsProtocol} onchange={onProtocolChange}>
          <option value="doh">DNS-over-HTTPS (DoH)</option>
          <option value="dot">DNS-over-TLS (DoT)</option>
          <option value="plain">Plain DNS (unencrypted)</option>
        </select>
      </div>
      <div class="field">
        <label for="dns-upstream">Upstream resolver</label>
        <input id="dns-upstream" type="text" bind:value={dnsUpstream} placeholder="https://cloudflare-dns.com/dns-query" />
        <span class="hint">
          {#if dnsProtocol === "doh"}
            DoH URL, e.g. https://cloudflare-dns.com/dns-query
          {:else if dnsProtocol === "dot"}
            DoT address, e.g. 1.1.1.1:853
          {:else}
            DNS server address, e.g. 1.1.1.1:53
          {/if}
        </span>
      </div>
      <div class="field">
        <label for="dns-fallback">Fallback resolver</label>
        <input id="dns-fallback" type="text" bind:value={dnsFallback} placeholder="1.1.1.1:53" />
        <span class="hint">Plain DNS fallback if the upstream is unreachable</span>
      </div>
      <div class="dns-actions">
        <button class="dns-save" onclick={saveDNSConfig} disabled={dnsSaving}>
          {dnsSaving ? "Applying..." : dnsSaved ? "Applied!" : "Apply DNS Settings"}
        </button>
        <span class="hint">Changes require a daemon restart to take effect</span>
      </div>
    {/if}
  </div>

  <div class="section">
    <h3>Database</h3>
    <div class="db-stats">
      {#if dbStats}
        <div class="db-row"><span class="db-label">Database size</span><span class="db-value">{dbStats.size_mb?.toFixed(1) ?? "?"} MB / {dbStats.max_size_mb ?? "?"} MB</span></div>
        <div class="db-row"><span class="db-label">Stored connections</span><span class="db-value">{dbStats.total_connections?.toLocaleString() ?? "0"}</span></div>
        <div class="db-row"><span class="db-label">Stored DNS queries</span><span class="db-value">{dbStats.total_dns_queries?.toLocaleString() ?? "0"}</span></div>
        <div class="db-progress">
          <div class="db-progress-bar" style:width="{Math.min(100, ((dbStats.size_mb ?? 0) / Math.max(1, dbStats.max_size_mb ?? 256)) * 100)}%"></div>
        </div>
      {:else}
        <div class="muted">Database stats unavailable (daemon not connected or DB disabled)</div>
      {/if}
    </div>
    <div class="field db-size-field">
      <label for="db-max-size">Maximum database size (MB)</label>
      <div class="db-size-row">
        <input
          id="db-max-size"
          type="range"
          min="16"
          max="4096"
          step="16"
          bind:value={dbMaxSize}
          class="db-slider"
        />
        <input
          type="number"
          min="16"
          max="4096"
          bind:value={dbMaxSize}
          class="db-size-input"
        />
        <span class="db-size-unit">MB</span>
        <button class="db-size-save" onclick={saveDBMaxSize} disabled={dbSizeSaving}>
          {dbSizeSaving ? "Saving..." : "Apply"}
        </button>
      </div>
      <span class="hint">Old data is automatically pruned when the database exceeds this size. Range: 16 MB to 4 GB.</span>
    </div>

  </div>

  <div class="section">
    <button class="advanced-toggle" onclick={() => showAdvanced = !showAdvanced}>
      <span class="toggle-arrow">{showAdvanced ? "▾" : "▸"}</span> Advanced
    </button>
    {#if showAdvanced}
      <div class="field" style="margin-top: 0.75rem">
        <label for="daemon-addr">Daemon gRPC address</label>
        <input id="daemon-addr" type="text" bind:value={daemonAddr} />
        <span class="hint">Default: localhost:50051 — only change if running daemon on a different host</span>
      </div>
    {/if}
  </div>

  <div class="section">
    <h3>About</h3>
    <div class="about-info">
      <div><strong>LibreSnitch</strong> v0.1.0-beta.1</div>
      <div class="muted">Application-level firewall for Linux</div>
      <div class="muted">License: GPLv3</div>
      <div class="muted">
        Inspired by <a href="https://github.com/evilsocket/opensnitch" target="_blank">OpenSnitch</a>
      </div>
    </div>
  </div>

  {#if error}
    <div class="error-msg">{error}</div>
  {/if}

  <div class="actions">
    <button class="save" onclick={save}>
      {saved ? "Saved!" : "Save Settings"}
    </button>
  </div>
</div>

<style>
  h2 {
    margin: 0 0 1.5rem;
    font-weight: 600;
  }

  .section {
    margin-bottom: 2rem;
  }

  .section h3 {
    font-weight: 600;
    font-size: 0.9rem;
    color: #8b949e;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    margin: 0 0 1rem;
  }

  .field {
    margin-bottom: 1rem;
  }

  label {
    display: block;
    font-size: 0.85rem;
    margin-bottom: 0.35rem;
    color: #e1e4e8;
  }

  input, select {
    background: #161b22;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.5rem 0.75rem;
    color: #e1e4e8;
    font-size: 0.85rem;
    width: 320px;
  }

  input:focus, select:focus {
    outline: none;
    border-color: #58a6ff;
  }

  select {
    cursor: pointer;
    -webkit-appearance: none;
    appearance: none;
    background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='12' viewBox='0 0 12 12'%3E%3Cpath fill='%238b949e' d='M3 5l3 3 3-3'/%3E%3C/svg%3E");
    background-repeat: no-repeat;
    background-position: right 8px center;
    padding-right: 24px;
  }

  select option {
    background: #161b22;
    color: #e1e4e8;
  }

  .hint {
    display: block;
    font-size: 0.75rem;
    color: #8b949e;
    margin-top: 0.25rem;
  }

  .about-info {
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 8px;
    padding: 1rem;
    font-size: 0.85rem;
    line-height: 1.6;
  }

  .muted {
    color: #8b949e;
  }

  a {
    color: #58a6ff;
    text-decoration: none;
  }

  a:hover {
    text-decoration: underline;
  }

  .error-msg {
    color: #f85149;
    font-size: 0.85rem;
    margin-bottom: 0.5rem;
  }

  .actions {
    padding-top: 1rem;
  }

  .save {
    background: #238636;
    color: white;
    border: none;
    border-radius: 6px;
    padding: 0.5rem 1.25rem;
    font-size: 0.85rem;
    font-weight: 600;
    cursor: pointer;
  }

  .save:hover {
    background: #2ea043;
  }

  .db-stats {
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 8px;
    padding: 1rem;
    margin-bottom: 0.5rem;
  }

  .db-row {
    display: flex;
    justify-content: space-between;
    padding: 0.25rem 0;
    font-size: 0.85rem;
  }

  .db-label { color: #8b949e; }
  .db-value { color: #e1e4e8; font-weight: 600; }

  .db-progress {
    height: 6px;
    background: #21262d;
    border-radius: 3px;
    margin-top: 0.75rem;
    overflow: hidden;
  }

  .db-progress-bar {
    height: 100%;
    background: #1f6feb;
    border-radius: 3px;
    transition: width 0.3s;
  }

  .db-size-field {
    margin-top: 1rem;
  }

  .db-size-row {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .db-slider {
    flex: 1;
    height: 4px;
    accent-color: #1f6feb;
    cursor: pointer;
    width: auto;
    padding: 0;
    border: none;
    background: transparent;
  }

  .db-size-input {
    width: 72px !important;
    text-align: center;
    padding: 0.3rem 0.4rem;
    font-size: 0.8rem;
  }

  .db-size-unit {
    font-size: 0.8rem;
    color: #8b949e;
  }

  .db-size-save {
    background: #1f6feb;
    color: white;
    border: none;
    border-radius: 6px;
    padding: 0.35rem 0.75rem;
    font-size: 0.75rem;
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
  }

  .db-size-save:hover { background: #388bfd; }
  .db-size-save:disabled { opacity: 0.5; cursor: default; }

  .toggle-row {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    cursor: pointer;
  }

  .toggle-input {
    width: 16px;
    height: 16px;
    accent-color: #1f6feb;
    cursor: pointer;
  }

  .toggle-label {
    font-size: 0.85rem;
    color: #e1e4e8;
  }

  .advanced-toggle {
    background: none;
    border: none;
    color: #8b949e;
    font-size: 0.85rem;
    font-weight: 600;
    cursor: pointer;
    padding: 0;
    text-transform: uppercase;
    letter-spacing: 0.05em;
  }
  .advanced-toggle:hover { color: #c9d1d9; }
  .toggle-arrow { font-size: 0.75rem; }

  .dns-status {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    margin-bottom: 1rem;
    font-size: 0.85rem;
  }

  .dns-indicator {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: #484f58;
  }

  .dns-indicator.dns-active {
    background: #3fb950;
    box-shadow: 0 0 6px rgba(63, 185, 80, 0.4);
  }

  .dns-status-text {
    color: #8b949e;
  }

  .dns-actions {
    display: flex;
    align-items: center;
    gap: 0.75rem;
    margin-top: 0.5rem;
  }

  .dns-save {
    background: #1f6feb;
    color: white;
    border: none;
    border-radius: 6px;
    padding: 0.4rem 1rem;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
  }

  .dns-save:hover { background: #388bfd; }
  .dns-save:disabled { opacity: 0.5; cursor: default; }

</style>
