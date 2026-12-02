<script lang="ts">
  import Dashboard from "./views/Dashboard.svelte";
</script>

<main>
  <nav class="sidebar">
    <div class="logo">
      <h1>LibreSnitch</h1>
      <span class="version">v0.1.0</span>
    </div>
    <ul>
      <li class="active">Dashboard</li>
      <li>Connections</li>
      <li>Rules</li>
      <li>Processes</li>
      <li>Settings</li>
    </ul>
  </nav>
  <section class="content">
    <Dashboard />
  </section>
</main>

<style>
  :global(body) {
    margin: 0;
    font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
    background: #0f1117;
    color: #e1e4e8;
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

  .content {
    flex: 1;
    padding: 1.5rem;
    overflow-y: auto;
  }
</style>
