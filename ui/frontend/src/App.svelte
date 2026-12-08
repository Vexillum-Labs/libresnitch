<script lang="ts">
  import Dashboard from "./views/Dashboard.svelte";
  import Connections from "./views/Connections.svelte";
  import Processes from "./views/Processes.svelte";
  import Rules from "./views/Rules.svelte";
  import Settings from "./views/Settings.svelte";
  import DNS from "./views/DNS.svelte";
  import Prompt from "./components/Prompt.svelte";
  import StatusBar from "./components/StatusBar.svelte";
  import { getBackend, getRuntime } from "./lib/wails";

  let currentView = $state("dashboard");
  let pendingConnection: any = $state(null);
  let logoMenuOpen = $state(false);
  let paused = $state(false);

  const rt = getRuntime();
  if (rt) {
    rt.EventsOn("connection:prompt", (conn: any) => {
      pendingConnection = conn;
    });
    rt.EventsOn("daemon:info", (info: any) => {
      if (info.paused !== undefined) paused = info.paused;
    });
  }

  function handleVerdict(action: string, duration: string) {
    const api = getBackend();
    if (pendingConnection && api) {
      api.SubmitVerdict(pendingConnection.id, action, duration);
    }
    pendingConnection = null;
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
    <Prompt connection={pendingConnection} onverdict={handleVerdict} />
  {/if}

  <nav class="sidebar">
    <div class="logo-area">
      <button class="logo-btn" onclick={() => logoMenuOpen = !logoMenuOpen}>
        <img src="/icon.svg" alt="LibreSnitch" class="logo-icon" />
        <div class="logo-text">
          <h1>LibreSnitch</h1>
          <span class="version">v0.1.0</span>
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
          <button class="menu-item" onclick={() => { currentView = "settings"; logoMenuOpen = false; }}>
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
            <span class="about-ver">v0.1.0 &middot; GPL-3.0</span>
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
        <button type="button" onclick={() => (currentView = "dashboard")}>
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <rect x="2" y="2" width="7" height="7" rx="1.5" /><rect x="11" y="2" width="7" height="4" rx="1.5" /><rect x="2" y="11" width="7" height="4" rx="1.5" /><rect x="11" y="8" width="7" height="10" rx="1.5" />
          </svg>
          Dashboard
        </button>
      </li>
      <li class:active={currentView === "connections"}>
        <button type="button" onclick={() => (currentView = "connections")}>
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="4" cy="10" r="2" /><circle cx="16" cy="4" r="2" /><circle cx="16" cy="16" r="2" /><line x1="6" y1="9" x2="14" y2="5" /><line x1="6" y1="11" x2="14" y2="15" />
          </svg>
          Connections
        </button>
      </li>
      <li class:active={currentView === "dns"}>
        <button type="button" onclick={() => (currentView = "dns")}>
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="10" cy="10" r="7.5" /><ellipse cx="10" cy="10" rx="3" ry="7.5" /><line x1="2.5" y1="10" x2="17.5" y2="10" /><line x1="10" y1="2.5" x2="10" y2="17.5" />
          </svg>
          DNS
        </button>
      </li>
      <li class:active={currentView === "processes"}>
        <button type="button" onclick={() => (currentView = "processes")}>
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <rect x="3" y="3" width="14" height="14" rx="2" /><line x1="3" y1="7" x2="17" y2="7" /><line x1="7" y1="7" x2="7" y2="17" />
          </svg>
          Processes
        </button>
      </li>
      <li class:active={currentView === "rules"}>
        <button type="button" onclick={() => (currentView = "rules")}>
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <path d="M10 2 L17 6 L17 11 C17 15 13 18 10 19 C7 18 3 15 3 11 L3 6 Z" /><polyline points="7 10 9 12 13 8" />
          </svg>
          Rules
        </button>
      </li>
      <li class:active={currentView === "settings"}>
        <button type="button" onclick={() => (currentView = "settings")}>
          <svg class="nav-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <circle cx="10" cy="10" r="3" /><path d="M10 1.5 L11.5 4 L14.5 3 L14 6 L17 7.5 L15 10 L17 12.5 L14 14 L14.5 17 L11.5 16 L10 18.5 L8.5 16 L5.5 17 L6 14 L3 12.5 L5 10 L3 7.5 L6 6 L5.5 3 L8.5 4 Z" />
          </svg>
          Settings
        </button>
      </li>
    </ul>
  </nav>

  <div class="main-panel">
    <section class="content">
      {#if currentView === "dashboard"}
        <Dashboard />
      {:else if currentView === "connections"}
        <Connections />
      {:else if currentView === "dns"}
        <DNS />
      {:else if currentView === "processes"}
        <Processes />
      {:else if currentView === "rules"}
        <Rules />
      {:else if currentView === "settings"}
        <Settings />
      {/if}
    </section>
    <StatusBar />
  </div>
</main>

<style>
  :global(body) {
    margin: 0;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
    background: #0f1117;
    color: #e1e4e8;
  }

  :global(*) {
    box-sizing: border-box;
  }

  main {
    display: flex;
    height: 100vh;
  }

  .sidebar {
    width: 220px;
    background: #161b22;
    border-right: 1px solid #21262d;
    padding: 1rem 0;
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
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

  li.active button {
    color: #58a6ff;
    background: rgba(88, 166, 255, 0.1);
    border-left-color: #58a6ff;
  }

  .main-panel {
    flex: 1;
    display: flex;
    flex-direction: column;
  }

  .content {
    flex: 1;
    padding: 1.5rem;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    min-height: 0;
  }

  .content > :global(*) {
    flex-shrink: 0;
  }

  .content > :global(.dns-view) {
    flex: 1;
    flex-shrink: 1;
    min-height: 0;
  }
</style>
