<script lang="ts">
  import Dashboard from "./views/Dashboard.svelte";
  import Connections from "./views/Connections.svelte";
  import Processes from "./views/Processes.svelte";
  import Rules from "./views/Rules.svelte";
  import Analytics from "./views/Analytics.svelte";
  import Settings from "./views/Settings.svelte";
  import DNS from "./views/DNS.svelte";
  import SQLConsole from "./views/SQLConsole.svelte";
  import Logs from "./views/Logs.svelte";
  import VPN from "./views/VPN.svelte";
  import Prompt from "./components/Prompt.svelte";
  import StatusBar from "./components/StatusBar.svelte";
  import { getBackend, getRuntime } from "./lib/wails";
  import { appLog } from "./lib/logs";

  let currentView = $state("dashboard");
  let pendingConnection: any = $state(null);
  let promptQueue: any[] = $state([]);
  let promptOnly = $state(false);
  let logoMenuOpen = $state(false);
  let paused = $state(false);
  let sidebarCollapsed = $state(false);
  let settingsOpen = $state(false);

  let visited: Record<string, boolean> = $state({
    dashboard: true, connections: false, dns: false, processes: false,
    rules: false, analytics: false, vpn: false, sql: false, logs: false,
    "settings-general": false, "settings-dns": false, "settings-network": false, "settings-storage": false, "settings-advanced": false,
    settings: false,
  });

  $effect(() => {
    visited[currentView] = true;
    if (currentView.startsWith("settings")) settingsOpen = true;
  });

  appLog.info("App", "LibreSnitch UI starting");

  const rt = getRuntime();
  if (rt) {
    rt.EventsOn("connection:prompt", async (conn: any) => {
      appLog.info("Prompt", `Connection prompt: ${conn.process?.comm ?? "?"} → ${conn.dst_host || conn.dst_ip}:${conn.dst_port}`);
      const api = getBackend();
      if (api) {
        try { promptOnly = await api.IsPromptOnly(); } catch {}
      }
      if (pendingConnection) {
        promptQueue = [...promptQueue, conn];
      } else {
        pendingConnection = conn;
      }
    });
    rt.EventsOn("daemon:info", (info: any) => {
      if (info.paused !== undefined) paused = info.paused;
    });
    rt.EventsOn("daemon:status", (s: any) => {
      if (s.connected) {
        appLog.info("Daemon", "Connected to daemon");
      } else {
        appLog.warn("Daemon", `Disconnected${s.error ? ": " + s.error : ""}`);
      }
    });
    rt.EventsOn("stats:update", () => {
      // silent
    });
  } else {
    appLog.error("App", "Wails runtime not available");
  }

  async function handleVerdict(action: string, duration: string, ruleInfo?: { scope: string; action: string; processPath: string; destHost: string; wildcardDomain: string; destPort: string }) {
    const api = getBackend();
    if (pendingConnection && api) {
      api.SubmitVerdict(pendingConnection.id, action, duration);
    }

    if (ruleInfo && promptQueue.length > 0) {
      promptQueue = promptQueue.filter(conn => !matchesNewRule(conn, ruleInfo));
    }

    if (promptQueue.length > 0) {
      pendingConnection = promptQueue[0];
      promptQueue = promptQueue.slice(1);
    } else {
      pendingConnection = null;
      const api = getBackend();
      if (api) {
        try { await api.PromptDismissed(); } catch {}
      }
      promptOnly = false;
    }
  }

  async function handleBatchVerdict(action: string, connectionIds: number[]) {
    const api = getBackend();
    if (!api) return;
    const idSet = new Set(connectionIds);
    for (const conn of promptQueue) {
      if (idSet.has(conn.id)) {
        api.SubmitVerdict(conn.id, action, "once");
      }
    }
    promptQueue = promptQueue.filter(conn => !idSet.has(conn.id));
  }

  function matchesNewRule(conn: any, ruleInfo: { scope: string; processPath: string; destHost: string; wildcardDomain: string; destPort: string }): boolean {
    switch (ruleInfo.scope) {
      case "process":
        return conn.process?.path === ruleInfo.processPath;
      case "dest": {
        const connHost = conn.dst_host || conn.dst_ip;
        return connHost === ruleInfo.destHost;
      }
      case "domain": {
        if (!ruleInfo.wildcardDomain) return false;
        const suffix = ruleInfo.wildcardDomain.substring(1);
        const h = conn.dst_host || "";
        return h.endsWith(suffix) || h === ruleInfo.wildcardDomain.substring(2);
      }
      case "port":
        return String(conn.dst_port || "") === ruleInfo.destPort;
      case "process_dest":
        return conn.process?.path === ruleInfo.processPath;
      default:
        return false;
    }
  }

  async function togglePause() {
    const api = getBackend();
    if (!api) return;
    try {
      await api.SetPaused(!paused);
      paused = !paused;
    } catch {}
    logoMenuOpen = false;
  }

  function quit() {
    const api = getBackend();
    if (api) api.Quit();
  }

  function openURL(url: string) {
    const r = getRuntime();
    if (r) r.BrowserOpenURL(url);
  }

  $effect(() => {
    if (!logoMenuOpen) return;
    function closeMenu(e: MouseEvent) {
      const target = e.target as HTMLElement;
      if (!target.closest(".logo-area")) {
        logoMenuOpen = false;
      }
    }
    const timer = setTimeout(() => document.addEventListener("click", closeMenu), 10);
    return () => {
      clearTimeout(timer);
      document.removeEventListener("click", closeMenu);
    };
  });
</script>

<main>
  {#if pendingConnection}
    <Prompt connection={pendingConnection} onverdict={handleVerdict} queueSize={promptQueue.length} compact={promptOnly} queue={promptQueue} onbatchverdict={handleBatchVerdict} />
  {/if}

  <nav class="sidebar" class:collapsed={sidebarCollapsed} class:hidden-prompt-only={promptOnly && pendingConnection}>
    <div class="logo-area">
      <button class="logo-btn" onclick={() => logoMenuOpen = !logoMenuOpen}>
        <img src="/icon.svg" alt="LibreSnitch" class="logo-icon" />
        <div class="logo-text">
          <h1>LibreSnitch</h1>
          <span class="version">v0.1.0-beta.1</span>
        </div>
        <svg class="logo-chevron" class:open={logoMenuOpen} viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.5">
          <path d="M3 5l3 3 3-3" />
        </svg>
      </button>
      {#if logoMenuOpen}
        <div class="logo-menu">
          <button class="menu-item" onclick={togglePause}>
            {#if paused}
              <svg class="menu-icon" viewBox="0 0 16 16" fill="currentColor"><polygon points="4,2 14,8 4,14" /></svg>
              Resume Firewall
            {:else}
              <svg class="menu-icon" viewBox="0 0 16 16" fill="currentColor"><rect x="3" y="2" width="3.5" height="12" rx="1" /><rect x="9.5" y="2" width="3.5" height="12" rx="1" /></svg>
              Pause Firewall
            {/if}
          </button>
          <button class="menu-item" onclick={() => { currentView = "settings-general"; logoMenuOpen = false; }}>
            <svg class="menu-icon" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><circle cx="8" cy="8" r="2.5" /><path d="M8 1.5l1 2 2.5-.8-.3 2.5 2.3 1.3-1.5 2 1.5 2-2.3 1.3.3 2.5-2.5-.8-1 2-1-2-2.5.8.3-2.5L2.5 10.3 4 8.3 2.5 6.3l2.3-1.3-.3-2.5 2.5.8z" /></svg>
            Settings
          </button>
          <div class="menu-divider"></div>
          <button class="menu-item" onclick={() => { currentView = "dashboard"; logoMenuOpen = false; }}>
            <svg class="menu-icon" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><rect x="1.5" y="1.5" width="5.5" height="5.5" rx="1" /><rect x="9" y="1.5" width="5.5" height="3" rx="1" /><rect x="1.5" y="9" width="5.5" height="3" rx="1" /><rect x="9" y="6.5" width="5.5" height="8" rx="1" /></svg>
            Dashboard
          </button>
          <div class="menu-divider"></div>
          <div class="menu-about">
            <span class="about-name">LibreSnitch</span>
            <a class="about-link" href="https://github.com/Vexillum-Labs/libresnitch/releases" target="_blank" onclick={(e) => { e.stopPropagation(); openURL("https://github.com/Vexillum-Labs/libresnitch/releases"); e.preventDefault(); }}>
              v0.1.0-beta.1 &middot; GPL-3.0
            </a>
          </div>
          <div class="menu-divider"></div>
          <button class="menu-item danger" onclick={quit}>
            <svg class="menu-icon" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3"><path d="M6 2H3a1 1 0 00-1 1v10a1 1 0 001 1h3M11 11l3-3-3-3M14 8H6" /></svg>
            Quit
          </button>
        </div>
      {/if}
    </div>
    <ul>
      <li class:active={currentView === "dashboard"}>
        <button type="button" onclick={() => (currentView = "dashboard")} title="Dashboard">
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <rect x="2" y="2" width="7" height="7" rx="1.5" /><rect x="11" y="2" width="7" height="4" rx="1.5" /><rect x="2" y="11" width="7" height="4" rx="1.5" /><rect x="11" y="8" width="7" height="10" rx="1.5" />
          </svg>
          <span class="nav-label">Dashboard</span>
        </button>
      </li>
      <li class:active={currentView === "connections"}>
        <button type="button" onclick={() => (currentView = "connections")} title="Connections">
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="4" cy="10" r="2" /><circle cx="16" cy="4" r="2" /><circle cx="16" cy="16" r="2" /><line x1="6" y1="9" x2="14" y2="5" /><line x1="6" y1="11" x2="14" y2="15" />
          </svg>
          <span class="nav-label">Connections</span>
        </button>
      </li>
      <li class:active={currentView === "dns"}>
        <button type="button" onclick={() => (currentView = "dns")} title="DNS">
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="10" cy="10" r="7.5" /><ellipse cx="10" cy="10" rx="3" ry="7.5" /><line x1="2.5" y1="10" x2="17.5" y2="10" /><line x1="10" y1="2.5" x2="10" y2="17.5" />
          </svg>
          <span class="nav-label">DNS</span>
        </button>
      </li>
      <li class:active={currentView === "processes"}>
        <button type="button" onclick={() => (currentView = "processes")} title="Processes">
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <rect x="3" y="3" width="14" height="14" rx="2" /><line x1="3" y1="7" x2="17" y2="7" /><line x1="7" y1="7" x2="7" y2="17" />
          </svg>
          <span class="nav-label">Processes</span>
        </button>
      </li>
      <li class:active={currentView === "rules"}>
        <button type="button" onclick={() => (currentView = "rules")} title="Rules">
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <path d="M10 2 L17 6 L17 11 C17 15 13 18 10 19 C7 18 3 15 3 11 L3 6 Z" /><polyline points="7 10 9 12 13 8" />
          </svg>
          <span class="nav-label">Rules</span>
        </button>
      </li>
      <li class:active={currentView === "analytics"}>
        <button type="button" onclick={() => (currentView = "analytics")} title="Analytics">
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <rect x="2" y="12" width="3" height="6" rx="0.5" /><rect x="7" y="8" width="3" height="10" rx="0.5" /><rect x="12" y="4" width="3" height="14" rx="0.5" /><path d="M3.5 6 L8.5 3 L13.5 1" />
          </svg>
          <span class="nav-label">Analytics</span>
        </button>
      </li>
      <li class:active={currentView === "vpn"}>
        <button type="button" onclick={() => (currentView = "vpn")} title="VPN">
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <rect x="2" y="6" width="16" height="8" rx="4" /><circle cx="14" cy="10" r="2.5" fill="currentColor" opacity="0.3" /><line x1="5" y1="10" x2="10" y2="10" />
          </svg>
          <span class="nav-label">VPN</span>
        </button>
      </li>
      <li class:active={currentView === "sql"}>
        <button type="button" onclick={() => (currentView = "sql")} title="SQL Console">
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <ellipse cx="10" cy="5" rx="7.5" ry="3" />
            <path d="M2.5 5v5c0 1.66 3.36 3 7.5 3s7.5-1.34 7.5-3V5" />
            <path d="M2.5 10v5c0 1.66 3.36 3 7.5 3s7.5-1.34 7.5-3v-5" />
          </svg>
          <span class="nav-label">SQL Console</span>
        </button>
      </li>
      <li class:active={currentView === "logs"}>
        <button type="button" onclick={() => (currentView = "logs")} title="Logs">
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <rect x="3" y="2" width="14" height="16" rx="1.5" /><line x1="6" y1="6" x2="14" y2="6" /><line x1="6" y1="10" x2="14" y2="10" /><line x1="6" y1="14" x2="10" y2="14" />
          </svg>
          <span class="nav-label">Logs</span>
        </button>
      </li>
      <li class="nav-parent" class:open={settingsOpen} class:active={currentView.startsWith("settings")}>
        <button type="button" onclick={() => settingsOpen = !settingsOpen} title="Settings">
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="10" cy="10" r="3" /><path d="M10 1.5 L11.5 4 L14.5 3 L14 6 L17 7.5 L15 10 L17 12.5 L14 14 L14.5 17 L11.5 16 L10 18.5 L8.5 16 L5.5 17 L6 14 L3 12.5 L5 10 L3 7.5 L6 6 L5.5 3 L8.5 4 Z" />
          </svg>
          <span class="nav-label">Settings</span>
          <svg class="nav-chevron" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.5"><path d="M3 4.5L6 7.5L9 4.5" /></svg>
        </button>
        {#if settingsOpen}
          <ul class="nav-sub">
            <li class:active={currentView === "settings-general"}>
              <button type="button" onclick={() => (currentView = "settings-general")} title="General">
                <span class="nav-label">General</span>
              </button>
            </li>
            <li class:active={currentView === "settings-dns"}>
              <button type="button" onclick={() => (currentView = "settings-dns")} title="DNS Config">
                <span class="nav-label">DNS</span>
              </button>
            </li>
            <li class:active={currentView === "settings-network"}>
              <button type="button" onclick={() => (currentView = "settings-network")} title="Network & Proxy">
                <span class="nav-label">Network</span>
              </button>
            </li>
            <li class:active={currentView === "settings-storage"}>
              <button type="button" onclick={() => (currentView = "settings-storage")} title="Storage">
                <span class="nav-label">Storage</span>
              </button>
            </li>
            <li class:active={currentView === "settings-advanced"}>
              <button type="button" onclick={() => (currentView = "settings-advanced")} title="Advanced">
                <span class="nav-label">Advanced</span>
              </button>
            </li>
          </ul>
        {/if}
      </li>
    </ul>
    <button class="collapse-toggle" onclick={() => sidebarCollapsed = !sidebarCollapsed} title={sidebarCollapsed ? "Expand sidebar" : "Collapse sidebar"}>
      <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" class="collapse-icon" class:flipped={sidebarCollapsed}>
        <path d="M10 3L5 8l5 5" />
      </svg>
    </button>
  </nav>

  <div class="main-panel" class:hidden-prompt-only={promptOnly && pendingConnection}>
    <section class="content" class:no-pad={currentView === "sql"}>
      <div class="view view-hidden-scroll" class:active={currentView === "dashboard"}><Dashboard /></div>
      {#if visited.connections}<div class="view view-no-scroll" class:active={currentView === "connections"}><Connections /></div>{/if}
      {#if visited.dns}<div class="view view-no-scroll" class:active={currentView === "dns"}><DNS /></div>{/if}
      {#if visited.processes}<div class="view view-no-scroll" class:active={currentView === "processes"}><Processes /></div>{/if}
      {#if visited.rules}<div class="view view-no-scroll" class:active={currentView === "rules"}><Rules /></div>{/if}
      {#if visited.analytics}<div class="view view-hidden-scroll" class:active={currentView === "analytics"}><Analytics /></div>{/if}
      {#if visited.vpn}<div class="view view-hidden-scroll" class:active={currentView === "vpn"}><VPN /></div>{/if}
      {#if visited.sql}<div class="view view-no-scroll" class:active={currentView === "sql"} class:view-no-pad={true}><SQLConsole /></div>{/if}
      {#if visited.logs}<div class="view view-no-scroll" class:active={currentView === "logs"}><Logs /></div>{/if}
      {#if visited["settings-general"] || visited.settings}<div class="view view-hidden-scroll" class:active={currentView === "settings-general" || currentView === "settings"}><Settings section="general" /></div>{/if}
      {#if visited["settings-dns"]}<div class="view view-hidden-scroll" class:active={currentView === "settings-dns"}><Settings section="dns" /></div>{/if}
      {#if visited["settings-network"]}<div class="view view-hidden-scroll" class:active={currentView === "settings-network"}><Settings section="network" /></div>{/if}
      {#if visited["settings-storage"]}<div class="view view-hidden-scroll" class:active={currentView === "settings-storage"}><Settings section="storage" /></div>{/if}
      {#if visited["settings-advanced"]}<div class="view view-hidden-scroll" class:active={currentView === "settings-advanced"}><Settings section="advanced" /></div>{/if}
    </section>
    <StatusBar />
  </div>
</main>

<style>
  :global(html), :global(body) {
    margin: 0;
    padding: 0;
    width: 100%;
    height: 100%;
    overflow: hidden;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
    background: #1e1e2e;
    color: #e1e4e8;
  }

  :global(*) {
    box-sizing: border-box;
  }

  main {
    display: flex;
    width: 100%;
    height: 100vh;
    overflow: hidden;
  }

  .sidebar {
    width: 220px;
    background: #161b22;
    border-right: 1px solid #21262d;
    padding: 0;
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
    transition: width 0.2s ease;
  }

  .sidebar.collapsed {
    width: 56px;
  }

  .sidebar.collapsed .logo-btn {
    padding: 0.75rem 0.5rem;
  }

  .sidebar.collapsed .logo-icon {
    width: 36px;
    height: 36px;
  }

  .sidebar.collapsed .logo-text,
  .sidebar.collapsed .logo-chevron,
  .sidebar.collapsed .nav-label {
    display: none;
  }

  .sidebar.collapsed li button {
    justify-content: center;
    padding: 0.6rem;
  }

  .sidebar.collapsed .logo-menu {
    left: 56px;
    top: 0;
    right: auto;
    min-width: 200px;
  }

  .logo-area {
    position: relative;
    border-bottom: 1px solid #21262d;
  }

  .logo-btn {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.4rem;
    width: 100%;
    padding: 1rem 1rem 0.75rem;
    background: none;
    border: none;
    cursor: pointer;
    text-align: center;
    color: inherit;
    position: relative;
  }

  .logo-btn:hover {
    background: rgba(88, 166, 255, 0.05);
  }

  .logo-icon {
    width: 96px;
    height: 96px;
    flex-shrink: 0;
  }

  .logo-text {
    display: flex;
    align-items: baseline;
    gap: 0.35rem;
  }

  .logo-btn h1 {
    margin: 0;
    font-size: 1.25rem;
    color: #58a6ff;
    line-height: 1.2;
    font-weight: 700;
  }

  .version {
    font-size: 0.65rem;
    color: #8b949e;
  }

  .logo-chevron {
    width: 10px;
    height: 10px;
    color: #585b70;
    position: absolute;
    top: 8px;
    right: 10px;
    transition: transform 0.15s;
  }

  .logo-chevron.open {
    transform: rotate(180deg);
  }

  .logo-menu {
    position: absolute;
    top: 100%;
    left: 8px;
    right: 8px;
    background: #1e1e2e;
    border: 1px solid #313244;
    border-radius: 8px;
    padding: 4px 0;
    z-index: 200;
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.4);
  }

  .menu-item {
    display: flex;
    align-items: center;
    gap: 8px;
    width: 100%;
    padding: 7px 12px;
    background: none;
    border: none;
    color: #cdd6f4;
    font-size: 0.8rem;
    cursor: pointer;
    text-align: left;
  }

  .menu-item:hover {
    background: #313244;
  }

  .menu-item.danger {
    color: #f38ba8;
  }

  .menu-item.danger:hover {
    background: rgba(243, 139, 168, 0.1);
  }

  .menu-icon {
    width: 14px;
    height: 14px;
    flex-shrink: 0;
    opacity: 0.8;
  }

  .menu-divider {
    height: 1px;
    background: #313244;
    margin: 4px 8px;
  }

  .menu-about {
    padding: 6px 12px;
    display: flex;
    flex-direction: column;
    gap: 1px;
  }

  .about-name {
    font-size: 0.75rem;
    font-weight: 600;
    color: #a6adc8;
  }

  .about-ver {
    font-size: 0.65rem;
    color: #585b70;
  }

  .about-link {
    font-size: 0.65rem;
    color: #58a6ff;
    text-decoration: none;
    cursor: pointer;
  }

  .about-link:hover {
    text-decoration: underline;
    color: #79c0ff;
  }

  ul {
    list-style: none;
    padding: 0.5rem 0;
    margin: 0;
    flex: 1;
  }

  li {
    list-style: none;
  }

  li button {
    display: flex;
    align-items: center;
    gap: 0.6rem;
    width: 100%;
    padding: 0.5rem 1rem;
    background: none;
    border: none;
    border-left: 2px solid transparent;
    cursor: pointer;
    color: #8b949e;
    font-size: inherit;
    text-align: left;
    transition: all 0.15s;
  }

  :global(.nav-icon) {
    width: 16px;
    height: 16px;
    flex-shrink: 0;
    opacity: 0.7;
  }

  li.active :global(.nav-icon) {
    opacity: 1;
    color: #58a6ff;
  }

  li button:hover {
    color: #e1e4e8;
    background: #21262d;
  }

  li.active > button {
    color: #58a6ff;
    background: rgba(88, 166, 255, 0.1);
    border-left-color: #58a6ff;
  }

  .nav-parent > button {
    position: relative;
  }

  .nav-chevron {
    width: 12px;
    height: 12px;
    margin-left: auto;
    opacity: 0.5;
    transition: transform 0.2s;
    flex-shrink: 0;
  }

  .nav-parent.open .nav-chevron {
    transform: rotate(180deg);
  }

  .sidebar.collapsed .nav-chevron,
  .sidebar.collapsed .nav-sub {
    display: none;
  }

  .nav-sub {
    list-style: none;
    padding: 0;
    margin: 0;
  }

  .nav-sub li button {
    padding: 0.35rem 1rem 0.35rem 2.4rem;
    font-size: 0.82rem;
  }

  .nav-sub li.active button {
    color: #58a6ff;
    background: rgba(88, 166, 255, 0.08);
    border-left-color: #58a6ff;
  }

  .main-panel {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-width: 0;
    overflow: hidden;
  }

  .content {
    flex: 1;
    padding: 1.5rem;
    overflow: auto;
    display: flex;
    flex-direction: column;
    min-height: 0;
    min-width: 0;
    scrollbar-gutter: stable;
  }

  .content.no-pad {
    padding: 0;
    overflow: hidden;
  }

  .view {
    display: none;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    min-width: 0;
    overflow-y: auto;
    overflow-x: hidden;
    scrollbar-gutter: stable;
  }

  .view.active {
    display: flex;
  }

  .view.view-no-scroll {
    overflow: hidden;
  }

  .view.view-hidden-scroll {
    scrollbar-width: none;
  }

  .view.view-hidden-scroll::-webkit-scrollbar {
    display: none;
  }

  .view > :global(*) {
    flex-shrink: 0;
  }

  .view.view-no-scroll > :global(*) {
    flex: 1;
    flex-shrink: 1;
    min-height: 0;
  }

  .nav-label {
    transition: opacity 0.15s;
  }

  .collapse-toggle {
    display: flex;
    align-items: center;
    justify-content: center;
    margin: auto 0.75rem 0.5rem;
    padding: 0.4rem;
    background: none;
    border: 1px solid #21262d;
    border-radius: 6px;
    color: #585b70;
    cursor: pointer;
    transition: all 0.15s;
  }

  .collapse-toggle:hover {
    color: #cdd6f4;
    background: #21262d;
  }

  .collapse-icon {
    width: 14px;
    height: 14px;
    transition: transform 0.2s;
  }

  .collapse-icon.flipped {
    transform: rotate(180deg);
  }

  @media (max-width: 640px) {
    .sidebar {
      width: 56px;
    }
    .sidebar .logo-text,
    .sidebar .logo-chevron,
    .sidebar .nav-label {
      display: none;
    }
    .sidebar .logo-btn {
      padding: 0.75rem 0.5rem;
    }
    .sidebar .logo-icon {
      width: 36px;
      height: 36px;
    }
    .sidebar li button {
      justify-content: center;
      padding: 0.6rem;
    }
    .collapse-toggle {
      display: none;
    }
    .content {
      padding: 0.75rem;
    }
  }

  .hidden-prompt-only {
    display: none !important;
  }

  /* Global scrollbar styling for all scroll containers in the app */
  :global(*::-webkit-scrollbar) {
    width: 12px;
    height: 12px;
  }

  :global(*::-webkit-scrollbar-track) {
    background: transparent;
  }

  :global(*::-webkit-scrollbar-thumb) {
    background: #45475a;
    border-radius: 6px;
    border: 4px solid transparent;
    background-clip: content-box;
  }

  :global(*::-webkit-scrollbar-thumb:hover) {
    background: #585b70;
    border: 4px solid transparent;
    background-clip: content-box;
  }

  :global(*::-webkit-scrollbar-corner) {
    background: transparent;
  }
</style>
