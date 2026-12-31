<script lang="ts">
  import { getBackend } from "../lib/wails";

  type Tunnel = {
    name: string;
    active: boolean;
    endpoint: string;
    address: string;
    public_key: string;
  };

  let tunnels: Tunnel[] = $state([]);
  let loading = $state(true);
  let error = $state("");

  let showImport = $state(false);
  let importText = $state("");
  let importName = $state("");
  let importing = $state(false);
  let importResult: any = $state(null);

  type MultiHopChain = {
    name: string;
    active: boolean;
    hops: { tunnel_name: string; interface_name: string; endpoint: string }[];
  };

  let chains: MultiHopChain[] = $state([]);
  let showAddChain = $state(false);
  let chainName = $state("");
  let chainTunnels = $state("");
  let chainError = $state("");

  async function loadChains() {
    const backend = getBackend();
    if (!backend) return;
    try {
      const list = await backend.ListMultiHopChains();
      chains = (list || []) as MultiHopChain[];
    } catch {}
  }

  async function addChain() {
    const backend = getBackend();
    if (!backend || !chainName || !chainTunnels) return;
    chainError = "";
    const names = chainTunnels.split(",").map(s => s.trim()).filter(Boolean);
    if (names.length < 2) { chainError = "Need at least 2 tunnels"; return; }
    try {
      const r: any = await backend.AddMultiHopChain(chainName, names);
      if (!r.ok) { chainError = r.message; return; }
      chainName = ""; chainTunnels = ""; showAddChain = false;
      await loadChains();
    } catch (e: any) { chainError = e.message || "Failed"; }
  }

  async function connectChain(name: string) {
    const backend = getBackend();
    if (!backend) return;
    try { await backend.ConnectMultiHopChain(name); } catch {}
    await loadChains();
  }

  async function disconnectChain(name: string) {
    const backend = getBackend();
    if (!backend) return;
    try { await backend.DisconnectMultiHopChain(name); } catch {}
    await loadChains();
  }

  async function removeChain(name: string) {
    const backend = getBackend();
    if (!backend) return;
    try { await backend.RemoveMultiHopChain(name); } catch {}
    await loadChains();
  }

  async function loadTunnels() {
    const backend = getBackend();
    if (!backend) return;
    loading = true;
    error = "";
    try {
      const list = await backend.ListTunnels();
      tunnels = (list || []) as Tunnel[];
    } catch (e: any) {
      error = e?.message ?? String(e);
    }
    loading = false;
  }

  async function toggleTunnel(t: Tunnel) {
    const backend = getBackend();
    if (!backend) return;
    try {
      if (t.active) {
        await backend.TunnelDown(t.name);
      } else {
        await backend.TunnelUp(t.name);
      }
      await loadTunnels();
    } catch (e: any) {
      error = e?.message ?? String(e);
    }
  }

  async function removeTunnel(name: string) {
    const backend = getBackend();
    if (!backend) return;
    try {
      await backend.RemoveTunnel(name);
      await loadTunnels();
    } catch (e: any) {
      error = e?.message ?? String(e);
    }
  }

  async function doImport() {
    const backend = getBackend();
    if (!backend || !importText.trim()) return;
    importing = true;
    importResult = null;
    try {
      let text = importText;
      if (importName.trim()) {
        const hasName = text.match(/^#\s*Name\s*[:=]/mi);
        if (!hasName) {
          text = `# Name: ${importName.trim()}\n${text}`;
        }
      }
      importResult = await backend.ImportTunnelConfig(text);
      if (importResult?.ok) {
        importText = "";
        importName = "";
        await loadTunnels();
      }
    } catch (e: any) {
      importResult = { ok: false, message: e?.message ?? String(e) };
    }
    importing = false;
  }

  type SplitRoute = {
    process_path: string;
    tunnel_name: string;
  };

  let splitEnabled = $state(false);
  let splitRoutes: SplitRoute[] = $state([]);
  let newProcess = $state("");
  let newTunnel = $state("");

  async function loadSplitRoutes() {
    const backend = getBackend();
    if (!backend) return;
    try {
      const resp = await backend.GetSplitRoutes();
      splitRoutes = ((resp as any)?.routes || []) as SplitRoute[];
      splitEnabled = !!(resp as any)?.enabled;
    } catch {}
  }

  async function addSplitRoute() {
    const backend = getBackend();
    if (!backend || !newProcess.trim() || !newTunnel.trim()) return;
    try {
      await backend.AddSplitRoute(newProcess.trim(), newTunnel.trim());
      newProcess = "";
      newTunnel = "";
      await loadSplitRoutes();
    } catch (e: any) {
      error = e?.message ?? String(e);
    }
  }

  async function removeSplitRoute(processPath: string) {
    const backend = getBackend();
    if (!backend) return;
    try {
      await backend.RemoveSplitRoute(processPath);
      await loadSplitRoutes();
    } catch (e: any) {
      error = e?.message ?? String(e);
    }
  }

  async function toggleSplit() {
    const backend = getBackend();
    if (!backend) return;
    try {
      await backend.SetSplitEnabled(!splitEnabled);
      splitEnabled = !splitEnabled;
    } catch (e: any) {
      error = e?.message ?? String(e);
    }
  }

  if (typeof window !== "undefined") {
    loadTunnels();
    loadSplitRoutes();
    loadChains();
  }
</script>

<div class="vpn-view">
  <div class="header">
    <h2>VPN / WireGuard Tunnels</h2>
    <div class="header-actions">
      <button class="import-btn" onclick={() => { showImport = !showImport; }}>
        {showImport ? "Cancel" : "+ Import Config"}
      </button>
      <button class="refresh" onclick={loadTunnels}>Refresh</button>
    </div>
  </div>

  {#if showImport}
    <div class="import-card">
      <div class="form-row">
        <div class="form-field">
          <label for="tunnel-name">Tunnel Name (optional)</label>
          <input id="tunnel-name" type="text" bind:value={importName} placeholder="e.g. surfshark-norway" />
        </div>
      </div>
      <div class="form-field">
        <label for="tunnel-config">Paste WireGuard config (.conf)</label>
        <textarea
          id="tunnel-config"
          bind:value={importText}
          rows="12"
          placeholder={"[Interface]\nPrivateKey = ...\nAddress = 10.14.0.2/16\nDNS = 10.14.0.1\n\n[Peer]\nPublicKey = ...\nEndpoint = vpn.example.com:51820\nAllowedIPs = 0.0.0.0/0"}
          class="config-textarea"
        ></textarea>
      </div>
      {#if importResult}
        <div class="import-result" class:success={importResult.ok} class:error={!importResult.ok}>
          {importResult.message}
        </div>
      {/if}
      <div class="form-actions">
        <button class="save-btn" onclick={doImport} disabled={importing || !importText.trim()}>
          {importing ? "Importing..." : "Import Tunnel"}
        </button>
      </div>
    </div>
  {/if}

  {#if error}
    <div class="error-banner">{error}</div>
  {/if}

  {#if loading}
    <div class="empty">Loading tunnels...</div>
  {:else if tunnels.length === 0}
    <div class="empty-state">
      <div class="empty-icon">&#x1f512;</div>
      <p>No WireGuard tunnels configured</p>
      <p class="empty-hint">Import a .conf file from your VPN provider (Surfshark, Mullvad, etc.) to get started</p>
    </div>
  {:else}
    <div class="tunnel-grid">
      {#each tunnels as t}
        <div class="tunnel-card" class:active={t.active}>
          <div class="tunnel-header">
            <span class="tunnel-name">{t.name}</span>
            <span class="tunnel-status" class:on={t.active}>{t.active ? "Connected" : "Disconnected"}</span>
          </div>
          <div class="tunnel-details">
            <div class="detail-row">
              <span class="detail-label">Endpoint</span>
              <span class="detail-value">{t.endpoint || "—"}</span>
            </div>
            <div class="detail-row">
              <span class="detail-label">Address</span>
              <span class="detail-value">{t.address || "—"}</span>
            </div>
            <div class="detail-row">
              <span class="detail-label">Public Key</span>
              <span class="detail-value mono">{t.public_key ? t.public_key.substring(0, 20) + "..." : "—"}</span>
            </div>
          </div>
          <div class="tunnel-actions">
            <button
              class="toggle-btn"
              class:connect={!t.active}
              class:disconnect={t.active}
              onclick={() => toggleTunnel(t)}
            >
              {t.active ? "Disconnect" : "Connect"}
            </button>
            <button class="remove-btn" onclick={() => removeTunnel(t.name)}>Remove</button>
          </div>
        </div>
      {/each}
    </div>
  {/if}

  <div class="split-section">
    <div class="split-header">
      <h3>Split Tunneling</h3>
      <button class="split-toggle" class:on={splitEnabled} onclick={toggleSplit}>
        {splitEnabled ? "Enabled" : "Disabled"}
      </button>
    </div>
    <p class="split-desc">Route specific applications through a VPN tunnel while other traffic goes direct.</p>

    <div class="split-add">
      <input type="text" bind:value={newProcess} placeholder="Process path (e.g. /usr/bin/firefox)" class="split-input" />
      <select bind:value={newTunnel} class="split-select">
        <option value="">Select tunnel...</option>
        {#each tunnels as t}
          <option value={t.name}>{t.name}{t.active ? " (active)" : ""}</option>
        {/each}
      </select>
      <button class="add-route-btn" onclick={addSplitRoute} disabled={!newProcess.trim() || !newTunnel}>Add Route</button>
    </div>

    {#if splitRoutes.length > 0}
      <div class="split-routes">
        {#each splitRoutes as route}
          <div class="route-row">
            <span class="route-process">{route.process_path}</span>
            <span class="route-arrow">&rarr;</span>
            <span class="route-tunnel">{route.tunnel_name}</span>
            <button class="route-remove" onclick={() => removeSplitRoute(route.process_path)}>&times;</button>
          </div>
        {/each}
      </div>
    {:else}
      <div class="split-empty">No split tunneling routes configured</div>
    {/if}
  </div>

  <div class="section-divider"></div>
  <div class="header">
    <h3>Multi-Hop Chains</h3>
    <button class="import-btn" onclick={() => { showAddChain = !showAddChain; }}>
      {showAddChain ? "Cancel" : "+ Add Chain"}
    </button>
  </div>

  {#if showAddChain}
    <div class="import-card">
      <div class="form-field">
        <label for="chain-name">Chain Name</label>
        <input id="chain-name" type="text" bind:value={chainName} placeholder="e.g. double-hop-uk" />
      </div>
      <div class="form-field">
        <label for="chain-tunnels">Tunnel Names (comma-separated, in order)</label>
        <input id="chain-tunnels" type="text" bind:value={chainTunnels} placeholder="entry-tunnel, exit-tunnel" />
        <span class="hint">Enter at least 2 tunnel names. Traffic routes: first → second → ... → internet</span>
      </div>
      {#if chainError}
        <div class="error">{chainError}</div>
      {/if}
      <button class="import-submit" onclick={addChain}>Create Chain</button>
    </div>
  {/if}

  {#if chains.length > 0}
    <div class="tunnel-grid">
      {#each chains as chain}
        <div class="tunnel-card" class:active={chain.active}>
          <div class="tunnel-name">{chain.name}</div>
          <div class="tunnel-details">
            <div class="detail-row">
              <span class="detail-label">Hops</span>
              <span class="detail-value">{chain.hops.length}</span>
            </div>
            {#each chain.hops as hop, i}
              <div class="detail-row">
                <span class="detail-label">Hop {i + 1}</span>
                <span class="detail-value">{hop.tunnel_name} → {hop.endpoint || "—"}</span>
              </div>
            {/each}
          </div>
          <div class="tunnel-actions">
            <button
              class="toggle-btn"
              class:connect={!chain.active}
              class:disconnect={chain.active}
              onclick={() => chain.active ? disconnectChain(chain.name) : connectChain(chain.name)}
            >
              {chain.active ? "Disconnect" : "Connect"}
            </button>
            <button class="remove-btn" onclick={() => removeChain(chain.name)} disabled={chain.active}>Remove</button>
          </div>
        </div>
      {/each}
    </div>
  {:else if !showAddChain}
    <div class="empty-chains">
      <p class="muted">No multi-hop chains configured. Create a chain to route traffic through multiple VPN servers.</p>
    </div>
  {/if}
</div>

<style>
  .vpn-view {
    display: flex;
    flex-direction: column;
    height: 100%;
    overflow-y: auto;
  }

  .header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 1rem;
  }

  h2 { margin: 0; font-weight: 600; }

  .header-actions { display: flex; gap: 0.5rem; }

  .import-btn {
    background: #1f6feb;
    color: white;
    border: none;
    border-radius: 6px;
    padding: 0.4rem 0.75rem;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
  }
  .import-btn:hover { background: #388bfd; }

  .refresh {
    background: #21262d;
    color: #e1e4e8;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.4rem 0.75rem;
    font-size: 0.8rem;
    cursor: pointer;
  }
  .refresh:hover { background: #30363d; }

  .import-card {
    background: #161b22;
    border: 1px solid #30363d;
    border-radius: 8px;
    padding: 1rem;
    margin-bottom: 1rem;
  }

  .form-row { display: flex; gap: 0.75rem; margin-bottom: 0.75rem; }
  .form-field { display: flex; flex-direction: column; gap: 0.3rem; flex: 1; }
  .form-field label { font-size: 0.75rem; color: #8b949e; font-weight: 600; }
  .form-field input {
    background: #0d1117;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.45rem 0.75rem;
    color: #e1e4e8;
    font-size: 0.85rem;
  }
  .form-field input:focus { outline: none; border-color: #58a6ff; }

  .config-textarea {
    width: 100%;
    background: #0d1117;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.5rem 0.75rem;
    color: #e1e4e8;
    font-family: monospace;
    font-size: 0.8rem;
    resize: vertical;
  }
  .config-textarea:focus { outline: none; border-color: #58a6ff; }

  .import-result {
    padding: 0.5rem 0.75rem;
    border-radius: 6px;
    font-size: 0.8rem;
    margin-bottom: 0.5rem;
  }
  .import-result.success { background: rgba(35, 134, 54, 0.15); color: #3fb950; border: 1px solid rgba(35, 134, 54, 0.3); }
  .import-result.error { background: rgba(248, 81, 73, 0.15); color: #f85149; border: 1px solid rgba(248, 81, 73, 0.3); }

  .form-actions { display: flex; gap: 0.5rem; }
  .save-btn {
    background: #238636;
    color: white;
    border: none;
    border-radius: 6px;
    padding: 0.4rem 0.75rem;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
  }
  .save-btn:hover { background: #2ea043; }
  .save-btn:disabled { opacity: 0.5; cursor: not-allowed; }

  .error-banner {
    background: rgba(248, 81, 73, 0.15);
    color: #f85149;
    border: 1px solid rgba(248, 81, 73, 0.3);
    border-radius: 6px;
    padding: 0.5rem 0.75rem;
    font-size: 0.8rem;
    margin-bottom: 1rem;
  }

  .empty { padding: 3rem; text-align: center; color: #8b949e; }

  .empty-state {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 4rem 2rem;
    text-align: center;
    color: #8b949e;
  }
  .empty-icon { font-size: 2.5rem; margin-bottom: 1rem; }
  .empty-state p { margin: 0.3rem 0; }
  .empty-hint { font-size: 0.8rem; color: #585b70; }

  .tunnel-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
    gap: 1rem;
  }

  .tunnel-card {
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 10px;
    padding: 1rem;
    transition: border-color 0.2s;
  }
  .tunnel-card.active { border-color: #238636; }

  .tunnel-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 0.75rem;
  }

  .tunnel-name {
    font-weight: 700;
    font-size: 1rem;
    color: #e1e4e8;
  }

  .tunnel-status {
    font-size: 0.7rem;
    font-weight: 600;
    padding: 0.15rem 0.5rem;
    border-radius: 10px;
    text-transform: uppercase;
    background: rgba(139, 148, 158, 0.15);
    color: #8b949e;
  }
  .tunnel-status.on { background: rgba(35, 134, 54, 0.2); color: #3fb950; }

  .tunnel-details { margin-bottom: 0.75rem; }
  .detail-row {
    display: flex;
    justify-content: space-between;
    padding: 0.2rem 0;
    font-size: 0.8rem;
  }
  .detail-label { color: #585b70; }
  .detail-value { color: #a6adc8; }
  .detail-value.mono { font-family: "SF Mono", "Fira Code", monospace; font-size: 0.75rem; }

  .tunnel-actions {
    display: flex;
    gap: 0.5rem;
    margin-top: 0.5rem;
  }

  .toggle-btn {
    flex: 1;
    padding: 0.4rem;
    border: none;
    border-radius: 6px;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
  }
  .toggle-btn.connect { background: #238636; color: white; }
  .toggle-btn.connect:hover { background: #2ea043; }
  .toggle-btn.disconnect { background: #da3633; color: white; }
  .toggle-btn.disconnect:hover { background: #f85149; }

  .remove-btn {
    background: #21262d;
    color: #8b949e;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.4rem 0.75rem;
    font-size: 0.8rem;
    cursor: pointer;
  }
  .remove-btn:hover { background: #30363d; color: #f85149; }

  .split-section {
    margin-top: 2rem;
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 10px;
    padding: 1rem;
  }

  .split-header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 0.5rem;
  }

  .split-header h3 { margin: 0; font-size: 1rem; font-weight: 600; }

  .split-toggle {
    padding: 0.25rem 0.75rem;
    border-radius: 20px;
    border: 1px solid #30363d;
    font-size: 0.75rem;
    font-weight: 600;
    cursor: pointer;
    background: #21262d;
    color: #8b949e;
  }
  .split-toggle.on { background: rgba(35, 134, 54, 0.2); color: #3fb950; border-color: rgba(35, 134, 54, 0.3); }

  .split-desc { font-size: 0.8rem; color: #585b70; margin: 0 0 1rem; }

  .split-add {
    display: flex;
    gap: 0.5rem;
    margin-bottom: 1rem;
  }

  .split-input {
    flex: 1;
    background: #0d1117;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.4rem 0.75rem;
    color: #e1e4e8;
    font-size: 0.8rem;
    font-family: monospace;
  }
  .split-input:focus { outline: none; border-color: #58a6ff; }

  .split-select {
    background: #0d1117;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.4rem 0.75rem;
    color: #e1e4e8;
    font-size: 0.8rem;
  }

  .add-route-btn {
    background: #238636;
    color: white;
    border: none;
    border-radius: 6px;
    padding: 0.4rem 0.75rem;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
    white-space: nowrap;
  }
  .add-route-btn:hover { background: #2ea043; }
  .add-route-btn:disabled { opacity: 0.5; cursor: not-allowed; }

  .split-routes { display: flex; flex-direction: column; gap: 0.3rem; }

  .route-row {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.4rem 0.75rem;
    background: #0d1117;
    border-radius: 6px;
    font-size: 0.8rem;
  }

  .route-process { font-family: monospace; color: #89b4fa; flex: 1; }
  .route-arrow { color: #585b70; }
  .route-tunnel { color: #a6e3a1; font-weight: 600; }
  .route-remove {
    background: none;
    border: none;
    color: #585b70;
    font-size: 1rem;
    cursor: pointer;
    padding: 0 0.3rem;
  }
  .route-remove:hover { color: #f85149; }

  .split-empty { color: #585b70; font-size: 0.8rem; padding: 0.5rem 0; }

  .section-divider {
    border-top: 1px solid #21262d;
    margin: 1.5rem 0 1rem;
  }

  .empty-chains {
    text-align: center;
    padding: 1.5rem;
  }

  .hint {
    font-size: 0.75rem;
    color: #585b70;
    margin-top: 0.25rem;
  }

  .error {
    color: #f85149;
    font-size: 0.8rem;
    margin: 0.25rem 0;
  }
</style>
