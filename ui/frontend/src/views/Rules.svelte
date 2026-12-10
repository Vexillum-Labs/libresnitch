<script lang="ts">
  import { getBackend } from "../lib/wails";

  let rules: any[] = $state([]);
  let loading = $state(true);
  let showForm = $state(false);
  let searchQuery = $state("");
  let formName = $state("");
  let formAction = $state("allow");
  let formOperator = $state("process_path");
  let formOperand = $state("");
  let formError = $state("");

  async function loadRules() {
    const backend = getBackend();
    if (!backend) return;
    try {
      rules = await backend.GetRules();
    } catch (e) {
      console.error("load rules:", e);
    }
    loading = false;
  }

  async function removeRule(id: string) {
    const backend = getBackend();
    if (!backend) return;
    try {
      await backend.RemoveRule(id);
      await loadRules();
    } catch (e) {
      console.error("remove rule:", e);
    }
  }

  async function toggleRule(id: string) {
    const backend = getBackend();
    if (!backend) return;
    try {
      await backend.ToggleRule(id);
      await loadRules();
    } catch (e) {
      console.error("toggle rule:", e);
    }
  }

  async function addRule() {
    formError = "";
    if (!formName.trim() || !formOperand.trim()) {
      formError = "Name and operand are required.";
      return;
    }
    const backend = getBackend();
    if (!backend) return;
    try {
      await backend.AddRule(formName, formAction, formOperator, formOperand, "always");
      formName = "";
      formOperand = "";
      showForm = false;
      await loadRules();
    } catch (e: any) {
      formError = e?.message ?? String(e);
    }
  }

  let filteredRules = $derived.by(() => {
    if (!searchQuery) return rules;
    const q = searchQuery.toLowerCase();
    return rules.filter((r: any) =>
      (r.name ?? "").toLowerCase().includes(q) ||
      (r.operand ?? "").toLowerCase().includes(q) ||
      (r.operator ?? "").toLowerCase().includes(q)
    );
  });

  if (typeof window !== "undefined") {
    loadRules();
  }
</script>

<div class="rules">
  <div class="header">
    <h2>Firewall Rules</h2>
    <div class="header-right">
      <span class="count">{filteredRules.length} of {rules.length}</span>
      <button class="add-btn" onclick={() => (showForm = !showForm)}>
        {showForm ? "Cancel" : "+ Add Rule"}
      </button>
      <button class="refresh" onclick={loadRules}>Refresh</button>
    </div>
  </div>

  <input
    class="search"
    type="text"
    placeholder="Filter by name, operand, or match type..."
    bind:value={searchQuery}
  />

  {#if showForm}
    <div class="form-card">
      <div class="form-row">
        <div class="form-field">
          <label for="rule-name">Name</label>
          <input id="rule-name" type="text" bind:value={formName} placeholder="e.g. Allow Firefox" />
        </div>
        <div class="form-field">
          <label for="rule-action">Action</label>
          <select id="rule-action" bind:value={formAction}>
            <option value="allow">Allow</option>
            <option value="deny">Deny</option>
          </select>
        </div>
      </div>
      <div class="form-row">
        <div class="form-field">
          <label for="rule-operator">Match type</label>
          <select id="rule-operator" bind:value={formOperator}>
            <option value="process_path">Process path</option>
            <option value="process_name">Process name</option>
            <option value="dest_host">Destination host (supports *.domain.com)</option>
            <option value="dest_ip">Destination IP</option>
            <option value="dest_port">Destination port</option>
            <option value="regexp">Regexp</option>
            <option value="simple">Simple (any match)</option>
          </select>
        </div>
        <div class="form-field flex-1">
          <label for="rule-operand">Value</label>
          <input id="rule-operand" type="text" bind:value={formOperand} placeholder="e.g. /usr/lib/firefox/firefox" />
        </div>
      </div>
      {#if formError}
        <div class="form-error">{formError}</div>
      {/if}
      <div class="form-actions">
        <button class="save-btn" onclick={addRule}>Save Rule</button>
      </div>
    </div>
  {/if}

  {#if loading}
    <div class="empty">Loading rules...</div>
  {:else if filteredRules.length === 0}
    <div class="empty">
      {rules.length === 0 ? "No rules configured yet. Rules are created when you allow or deny connections, or use the form above." : "No rules match your filter."}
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
        {#each filteredRules as rule (rule.id)}
          <tr class:disabled={!rule.enabled}>
            <td>{rule.name}</td>
            <td>
              <span class="badge" class:allow={rule.action === "ACTION_ALLOW"} class:deny={rule.action === "ACTION_DENY"}>
                {rule.action === "ACTION_ALLOW" ? "Allow" : "Deny"}
              </span>
            </td>
            <td class="mono">{rule.operator}</td>
            <td class="mono">{rule.operand}</td>
            <td>
              <button class="toggle-btn" class:active={rule.enabled} onclick={() => toggleRule(rule.id)}>
                {rule.enabled ? "Active" : "Disabled"}
              </button>
            </td>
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

  .header-right {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }

  .count {
    font-size: 0.8rem;
    color: #8b949e;
    margin-right: 0.5rem;
  }

  .search {
    width: 100%;
    background: #0d1117;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.45rem 0.75rem;
    color: #e1e4e8;
    font-size: 0.85rem;
    margin-bottom: 1rem;
  }

  .search:focus {
    outline: none;
    border-color: #58a6ff;
  }

  .search::placeholder {
    color: #484f58;
  }

  .add-btn {
    background: #238636;
    color: white;
    border: none;
    border-radius: 6px;
    padding: 0.4rem 0.75rem;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
  }

  .add-btn:hover {
    background: #2ea043;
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

  .form-card {
    background: #161b22;
    border: 1px solid #30363d;
    border-radius: 8px;
    padding: 1rem 1.25rem;
    margin-bottom: 1rem;
  }

  .form-row {
    display: flex;
    gap: 1rem;
    margin-bottom: 0.75rem;
  }

  .form-field {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    min-width: 160px;
  }

  .form-field.flex-1 {
    flex: 1;
  }

  .form-field label {
    font-size: 0.75rem;
    color: #8b949e;
  }

  .form-field input,
  .form-field select {
    background: #161b22;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.4rem 0.6rem;
    color: #e1e4e8;
    font-size: 0.85rem;
  }

  .form-field select {
    -webkit-appearance: none;
    appearance: none;
    background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='12' viewBox='0 0 12 12'%3E%3Cpath fill='%238b949e' d='M3 5l3 3 3-3'/%3E%3C/svg%3E");
    background-repeat: no-repeat;
    background-position: right 8px center;
    padding-right: 24px;
  }

  .form-field select option {
    background: #161b22;
    color: #e1e4e8;
  }

  .form-field input:focus,
  .form-field select:focus {
    outline: none;
    border-color: #58a6ff;
  }

  .form-error {
    color: #f85149;
    font-size: 0.8rem;
    margin-bottom: 0.5rem;
  }

  .form-actions {
    display: flex;
    justify-content: flex-end;
  }

  .save-btn {
    background: #238636;
    color: white;
    border: none;
    border-radius: 6px;
    padding: 0.4rem 1rem;
    font-size: 0.8rem;
    font-weight: 600;
    cursor: pointer;
  }

  .save-btn:hover {
    background: #2ea043;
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

  tr.disabled td {
    opacity: 0.5;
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

  .toggle-btn {
    background: none;
    border: 1px solid #30363d;
    color: #8b949e;
    border-radius: 4px;
    padding: 0.2rem 0.5rem;
    font-size: 0.75rem;
    cursor: pointer;
  }

  .toggle-btn.active {
    color: #3fb950;
    border-color: #238636;
  }

  .toggle-btn:hover {
    background: #21262d;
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
