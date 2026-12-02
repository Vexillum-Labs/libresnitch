<script lang="ts">
  import Dashboard from "./views/Dashboard.svelte";
  import Connections from "./views/Connections.svelte";
  import Processes from "./views/Processes.svelte";
  import Rules from "./views/Rules.svelte";
  import Settings from "./views/Settings.svelte";
  import Prompt from "./components/Prompt.svelte";
  import StatusBar from "./components/StatusBar.svelte";

  let currentView = $state("dashboard");
  let pendingConnection: any = $state(null);

  if (typeof window !== "undefined" && (window as any).runtime) {
    const rt = (window as any).runtime;

    rt.EventsOn("connection:new", (conn: any) => {
      pendingConnection = conn;
    });
  }

  function handleVerdict(action: string, duration: string) {
    if (pendingConnection && (window as any).go?.app?.App) {
      (window as any).go.app.App.SubmitVerdict(
        pendingConnection.id,
        action,
        duration
      );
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
      <h1>LibreSnitch</h1>
      <span class="version">v0.1.0</span>
    </div>
    <ul>
      <li
        class:active={currentView === "dashboard"}
        onclick={() => (currentView = "dashboard")}
      >
        Dashboard
      </li>
      <li
        class:active={currentView === "connections"}
        onclick={() => (currentView = "connections")}
      >
        Connections
      </li>
      <li
        class:active={currentView === "processes"}
        onclick={() => (currentView = "processes")}
      >
        Processes
      </li>
      <li
        class:active={currentView === "rules"}
        onclick={() => (currentView = "rules")}
      >
        Rules
      </li>
      <li
        class:active={currentView === "settings"}
        onclick={() => (currentView = "settings")}
      >
        Settings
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
    padding: 0 1rem 1rem;
    border-bottom: 1px solid #21262d;
  }

  .logo h1 {
    margin: 0;
    font-size: 1.25rem;
    color: #58a6ff;
  }

  .version {
    font-size: 0.75rem;
    color: #8b949e;
  }

  ul {
    list-style: none;
    padding: 0.5rem 0;
    margin: 0;
  }

  li {
    padding: 0.5rem 1rem;
    cursor: pointer;
    color: #8b949e;
    transition: all 0.15s;
  }

  li:hover {
    color: #e1e4e8;
    background: #21262d;
  }

  li.active {
    color: #58a6ff;
    background: rgba(88, 166, 255, 0.1);
    border-left: 2px solid #58a6ff;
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
