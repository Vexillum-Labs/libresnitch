<script lang="ts">
  import { getBackend } from "../lib/wails";

  let daemonAddr = $state("localhost:50051");
  let defaultAction = $state("prompt");
  let promptTimeout = $state(15);
  let saved = $state(false);
  let error = $state("");

  async function loadSettings() {
    const backend = getBackend();
    if (!backend) return;
    try {
      const s = await backend.LoadSettings();
      daemonAddr = s.daemon_addr ?? "localhost:50051";
      defaultAction = s.default_action ?? "prompt";
      promptTimeout = s.prompt_timeout ?? 15;
    } catch {
      // use defaults
    }
  }

  async function save() {
    error = "";
    const backend = getBackend();
    if (!backend) return;
    try {
      await backend.SaveSettings(daemonAddr, defaultAction, promptTimeout);
      saved = true;
      setTimeout(() => (saved = false), 2000);
    } catch (e: any) {
      error = e?.message ?? String(e);
    }
  }

  if (typeof window !== "undefined") {
    loadSettings();
  }
</script>

<div class="settings">
  <h2>Settings</h2>

  <div class="section">
    <h3>Daemon Connection</h3>
    <div class="field">
      <label for="daemon-addr">Daemon address</label>
      <input id="daemon-addr" type="text" bind:value={daemonAddr} />
      <span class="hint">gRPC address of the LibreSnitch daemon</span>
    </div>
  </div>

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
    <h3>About</h3>
    <div class="about-info">
      <div><strong>LibreSnitch</strong> v0.1.0-dev</div>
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
</style>
