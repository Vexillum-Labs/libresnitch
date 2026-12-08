<script lang="ts">
  import Dashboard from "./views/Dashboard.svelte";
  import Connections from "./views/Connections.svelte";
  import Processes from "./views/Processes.svelte";
  import Rules from "./views/Rules.svelte";
  import Settings from "./views/Settings.svelte";
  import Prompt from "./components/Prompt.svelte";
  import StatusBar from "./components/StatusBar.svelte";
  import { getBackend, getRuntime } from "./lib/wails";

  let currentView = $state("dashboard");
  let pendingConnection: any = $state(null);

  const rt = getRuntime();
  if (rt) {
    rt.EventsOn("connection:prompt", (conn: any) => {
      pendingConnection = conn;
    });
  }

  function handleVerdict(action: string, duration: string) {
    const api = getBackend();
    if (pendingConnection && api) {
      api.SubmitVerdict(pendingConnection.id, action, duration);
    }
    pendingConnection = null;
  }
</script>

<main>
  {#if pendingConnection}
    <Prompt connection={pendingConnection} onverdict={handleVerdict} />
  {/if}

  <nav class="sidebar">
    <div class="logo">
      <img src="/icon.svg" alt="LibreSnitch" class="logo-icon" />
      <div>
        <h1>LibreSnitch</h1>
        <span class="version">v0.1.0</span>
      </div>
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
  }

  .logo {
    padding: 0.75rem 1rem 1rem;
    border-bottom: 1px solid #21262d;
    display: flex;
    align-items: center;
    gap: 0.6rem;
  }

  .logo-icon {
    width: 64px;
    height: 64px;
    flex-shrink: 0;
  }

  .logo h1 {
    margin: 0;
    font-size: 1.35rem;
    color: #58a6ff;
    line-height: 1.2;
    font-weight: 700;
  }

  .version {
    font-size: 0.7rem;
    color: #8b949e;
  }

  ul {
    list-style: none;
    padding: 0.5rem 0;
    margin: 0;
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
  }
</style>
