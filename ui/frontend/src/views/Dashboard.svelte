<script lang="ts">
  let stats = {
    total: 0,
    allowed: 0,
    denied: 0,
    rules: 0,
  };
</script>

<div class="dashboard">
  <h2>Dashboard</h2>

  <div class="stats-grid">
    <div class="stat-card">
      <span class="stat-value">{stats.total}</span>
      <span class="stat-label">Total Connections</span>
    </div>
    <div class="stat-card allowed">
      <span class="stat-value">{stats.allowed}</span>
      <span class="stat-label">Allowed</span>
    </div>
    <div class="stat-card denied">
      <span class="stat-value">{stats.denied}</span>
      <span class="stat-label">Denied</span>
    </div>
    <div class="stat-card">
      <span class="stat-value">{stats.rules}</span>
      <span class="stat-label">Active Rules</span>
    </div>
  </div>

  <div class="section">
    <h3>Recent Connections</h3>
    <div class="placeholder">
      Connect to the LibreSnitch daemon to see live connections.
    </div>
  </div>
</div>

<style>
  .dashboard h2 {
    margin: 0 0 1.5rem;
    font-weight: 600;
  }

  .stats-grid {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 1rem;
    margin-bottom: 2rem;
  }

  .stat-card {
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 8px;
    padding: 1.25rem;
    text-align: center;
  }

  .stat-value {
    display: block;
    font-size: 2rem;
    font-weight: 700;
    color: #e1e4e8;
  }

  .stat-label {
    display: block;
    font-size: 0.8rem;
    color: #8b949e;
    margin-top: 0.25rem;
  }

  .stat-card.allowed .stat-value {
    color: #3fb950;
  }

  .stat-card.denied .stat-value {
    color: #f85149;
  }

  .section h3 {
    font-weight: 600;
    margin: 0 0 1rem;
  }

  .placeholder {
    background: #161b22;
    border: 1px dashed #21262d;
    border-radius: 8px;
    padding: 3rem;
    text-align: center;
    color: #8b949e;
  }
</style>
