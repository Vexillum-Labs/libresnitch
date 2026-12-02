<script lang="ts">
  let rules: any[] = $state([]);
  let loading = $state(true);

  async function loadRules() {
    const backend = (window as any).go?.app?.App;
    if (!backend) return;
    try {
      rules = await backend.GetRules();
    } catch (e) {
      console.error("load rules:", e);
    }
    loading = false;
  }

  async function removeRule(id: string) {
    const backend = (window as any).go?.app?.App;
    if (!backend) return;
    try {
      await backend.RemoveRule(id);
      await loadRules();
    } catch (e) {
      console.error("remove rule:", e);
    }
  }

  if (typeof window !== "undefined") {
    loadRules();
  }
</script>

<div class="rules">
  <div class="header">
    <h2>Firewall Rules</h2>
    <button class="refresh" onclick={loadRules}>Refresh</button>
  </div>

  {#if loading}
    <div class="empty">Loading rules...</div>
  {:else if rules.length === 0}
    <div class="empty">
      No rules configured yet. Rules are created when you allow or deny connections.
    </div>
  {:else}
    <table>
      <thead>
        <tr>
          <th>Name</th>
          <th>Action</th>
          <th>Operator</th>
          <th>Operand</th>
          <th>Status</th>
          <th></th>
        </tr>
      </thead>
      <tbody>
        {#each rules as rule (rule.id)}
          <tr>
            <td>{rule.name}</td>
            <td>
              <span class="badge" class:allow={rule.action === "ACTION_ALLOW"} class:deny={rule.action === "ACTION_DENY"}>
                {rule.action === "ACTION_ALLOW" ? "Allow" : "Deny"}
              </span>
            </td>
            <td class="mono">{rule.operator}</td>
            <td class="mono">{rule.operand}</td>
            <td>{rule.enabled ? "Active" : "Disabled"}</td>
            <td>
              <button class="remove" onclick={() => removeRule(rule.id)}>Remove</button>
            </td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</div>

<style>
  .header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 1rem;
  }

  h2 {
    margin: 0;
    font-weight: 600;
  }

  .refresh {
    background: #21262d;
    color: #e1e4e8;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.4rem 0.75rem;
    font-size: 0.8rem;
    cursor: pointer;
  }

  .refresh:hover {
    background: #30363d;
  }

  .empty {
    background: #161b22;
    border: 1px dashed #21262d;
    border-radius: 8px;
    padding: 3rem;
    text-align: center;
    color: #8b949e;
  }

  table {
    width: 100%;
    border-collapse: collapse;
  }

  th {
    text-align: left;
    padding: 0.5rem 0.75rem;
    font-size: 0.75rem;
    text-transform: uppercase;
    color: #8b949e;
    border-bottom: 1px solid #21262d;
  }

  td {
    padding: 0.5rem 0.75rem;
    border-bottom: 1px solid #161b22;
    font-size: 0.85rem;
  }

  .mono {
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.8rem;
  }

  .badge {
    display: inline-block;
    padding: 0.15rem 0.5rem;
    border-radius: 4px;
    font-size: 0.75rem;
    font-weight: 600;
  }

  .badge.allow {
    background: rgba(35, 134, 54, 0.2);
    color: #3fb950;
  }

  .badge.deny {
    background: rgba(218, 54, 51, 0.2);
    color: #f85149;
  }

  .remove {
    background: none;
    border: 1px solid #30363d;
    color: #8b949e;
    border-radius: 4px;
    padding: 0.2rem 0.5rem;
    font-size: 0.75rem;
    cursor: pointer;
  }

  .remove:hover {
    color: #f85149;
    border-color: #f85149;
  }
</style>
