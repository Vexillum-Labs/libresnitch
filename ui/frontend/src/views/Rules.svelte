<script lang="ts">
  import { getBackend } from "../lib/wails";
  import Tooltip from "../components/Tooltip.svelte";

  const OPERATOR_TIPS: Record<string, string> = {
    "process_path": "Matches the full filesystem path of the application binary (e.g. /usr/bin/firefox)",
    "process_name": "Matches the short name of the process (e.g. firefox, chrome, python3)",
    "dest_host": "Matches the destination domain name. Supports wildcards like *.google.com",
    "dest_ip": "Matches the destination IP address. Supports CIDR notation like 192.168.0.0/16 for entire subnets",
    "dest_port": "Matches the destination port number (e.g. 443 for HTTPS, 80 for HTTP)",
    "regexp": "Matches using a regular expression pattern — advanced, for complex matching rules",
    "simple": "Matches against process path, destination host, or IP — tries all three",
  };

  let rules: any[] = $state([]);
  let loading = $state(true);
  let showForm = $state(false);
  let searchQuery = $state("");
  let groupBy = $state("none");
  let filterAction = $state("all");
  let formName = $state("");
  let formAction = $state("allow");
  let formOperator = $state("process_path");
  let formOperand = $state("");
  let formError = $state("");
  let formShadow = $state(false);
  let formTrial = $state(false);
  let now = $state(Date.now() / 1000);

  // Bulk import state
  let showBulkImport = $state(false);
  let bulkAction = $state("deny");
  let bulkOperator = $state("dest_host");
  let bulkFormat = $state("lines");
  let bulkText = $state("");
  let bulkPriority = $state(50);
  let bulkResult: any = $state(null);
  let bulkImporting = $state(false);

  let nowTimer: number;

  $effect(() => {
    nowTimer = window.setInterval(() => { now = Date.now() / 1000; }, 1000);
    return () => clearInterval(nowTimer);
  });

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

  async function confirmRule(id: string) {
    const backend = getBackend();
    if (!backend) return;
    try {
      await backend.ConfirmRule(id);
      await loadRules();
    } catch (e) {
      console.error("confirm rule:", e);
    }
  }

  function trialRemaining(expiresAt: number): string {
    const secs = Math.max(0, Math.floor(expiresAt - now));
    if (secs <= 0) return "expiring...";
    const m = Math.floor(secs / 60);
    const s = secs % 60;
    return m > 0 ? `${m}m ${s}s` : `${s}s`;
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

  async function bulkImport() {
    if (!bulkText.trim()) return;
    const backend = getBackend();
    if (!backend) return;
    bulkImporting = true;
    bulkResult = null;
    try {
      bulkResult = await backend.BulkAddRules(bulkAction, bulkOperator, bulkFormat, bulkText, bulkPriority);
      if (bulkResult.ok) {
        await loadRules();
      }
    } catch (e: any) {
      bulkResult = { ok: false, message: e?.message ?? String(e) };
    }
    bulkImporting = false;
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
      await backend.AddRuleEx(formName, formAction, formOperator, formOperand, "always", formShadow, formTrial);
      formName = "";
      formOperand = "";
      formShadow = false;
      formTrial = false;
      showForm = false;
      await loadRules();
    } catch (e: any) {
      formError = e?.message ?? String(e);
    }
  }

  function extractAppName(rule: any): string {
    if (rule.operator === "process_path" && rule.operand) {
      const parts = rule.operand.split("/");
      return parts[parts.length - 1] || rule.operand;
    }
    if (rule.operator === "process_name" && rule.operand) {
      return rule.operand;
    }
    const name = (rule.name ?? "").toLowerCase();
    const match = name.match(/^(?:allow|deny|block)\s+(.+?)(?:\s+to\s+|\s*$)/i);
    if (match) return match[1];
    return "";
  }

  function extractDomain(rule: any): string {
    if (rule.operator === "dest_host" && rule.operand) {
      return rule.operand.replace(/^\*\./, "");
    }
    if (rule.operator === "simple" && rule.operand && rule.operand.includes(".") && !rule.operand.startsWith("/")) {
      return rule.operand;
    }
    return "";
  }

  let filteredRules = $derived.by(() => {
    let items = rules;
    if (filterAction === "allow") items = items.filter((r: any) => r.action === "ACTION_ALLOW");
    else if (filterAction === "deny") items = items.filter((r: any) => r.action === "ACTION_DENY");
    if (searchQuery) {
      const q = searchQuery.toLowerCase();
      items = items.filter((r: any) =>
        (r.name ?? "").toLowerCase().includes(q) ||
        (r.operand ?? "").toLowerCase().includes(q) ||
        (r.operator ?? "").toLowerCase().includes(q) ||
        extractAppName(r).toLowerCase().includes(q) ||
        extractDomain(r).toLowerCase().includes(q)
      );
    }
    return items;
  });

  type RuleGroup = { name: string; rules: any[]; allowCount: number; denyCount: number };

  let groupedRules = $derived.by((): RuleGroup[] => {
    if (groupBy === "none") return [];
    const map = new Map<string, any[]>();
    for (const rule of filteredRules) {
      let key = "";
      if (groupBy === "app") {
        key = extractAppName(rule) || "(no process)";
      } else if (groupBy === "domain") {
        key = extractDomain(rule) || "(no domain)";
      } else if (groupBy === "operator") {
        key = rule.operator || "unknown";
      }
      if (!map.has(key)) map.set(key, []);
      map.get(key)!.push(rule);
    }
    return [...map.entries()]
      .map(([name, rules]) => ({
        name,
        rules,
        allowCount: rules.filter((r: any) => r.action === "ACTION_ALLOW").length,
        denyCount: rules.filter((r: any) => r.action === "ACTION_DENY").length,
      }))
      .sort((a, b) => b.rules.length - a.rules.length);
  });

  let expandedGroup: string | null = $state(null);

  let stats = $derived({
    total: rules.length,
    allow: rules.filter((r: any) => r.action === "ACTION_ALLOW").length,
    deny: rules.filter((r: any) => r.action === "ACTION_DENY").length,
    active: rules.filter((r: any) => r.enabled).length,
    shadow: rules.filter((r: any) => r.shadow).length,
    trial: rules.filter((r: any) => r.trial).length,
    byProcess: rules.filter((r: any) => r.operator === "process_path" || r.operator === "process_name").length,
    byDomain: rules.filter((r: any) => r.operator === "dest_host").length,
    byPort: rules.filter((r: any) => r.operator === "dest_port").length,
    byIP: rules.filter((r: any) => r.operator === "dest_ip").length,
  });

  if (typeof window !== "undefined") {
    loadRules();
  }
</script>

<div class="rules" style="display:flex;flex-direction:column;height:100%">
  <div class="header">
    <h2>Firewall Rules</h2>
    <div class="header-right">
      <span class="count">{filteredRules.length} of {rules.length}</span>
      <button class="add-btn" onclick={() => { showForm = !showForm; showBulkImport = false; }}>
        {showForm ? "Cancel" : "+ Add Rule"}
      </button>
      <button class="import-btn" onclick={() => { showBulkImport = !showBulkImport; showForm = false; }}>
        {showBulkImport ? "Cancel" : "Import List"}
      </button>
      <button class="refresh" onclick={loadRules}>Refresh</button>
    </div>
  </div>

  <div class="stats-row">
    <div class="stat-card">
      <span class="stat-value" style:color="#89b4fa">{stats.total}</span>
      <Tooltip text="Total number of firewall rules configured. Rules decide whether connections are allowed or blocked.">
        <span class="stat-label">Total Rules</span>
      </Tooltip>
    </div>
    <div class="stat-card">
      <span class="stat-value" style:color="#a6e3a1">{stats.allow}</span>
      <Tooltip text="Rules that permit connections through the firewall">
        <span class="stat-label">Allow Rules</span>
      </Tooltip>
    </div>
    <div class="stat-card">
      <span class="stat-value" style:color="#f38ba8">{stats.deny}</span>
      <Tooltip text="Rules that block connections from reaching the internet">
        <span class="stat-label">Deny Rules</span>
      </Tooltip>
    </div>
    <div class="stat-card">
      <span class="stat-value" style:color="#f9e2af">{stats.active}</span>
      <Tooltip text="Rules that are currently enabled and being enforced">
        <span class="stat-label">Active</span>
      </Tooltip>
    </div>
  </div>

  <div class="breakdown-row">
    <Tooltip text="Rules matching by application binary path or process name">
      <button class="breakdown-chip" class:active={groupBy === "app"} onclick={() => { groupBy = groupBy === "app" ? "none" : "app"; expandedGroup = null; }}>
        By Process <span class="chip-count">{stats.byProcess}</span>
      </button>
    </Tooltip>
    <Tooltip text="Rules matching by destination domain name (e.g. *.google.com)">
      <button class="breakdown-chip" class:active={groupBy === "domain"} onclick={() => { groupBy = groupBy === "domain" ? "none" : "domain"; expandedGroup = null; }}>
        By Domain <span class="chip-count">{stats.byDomain}</span>
      </button>
    </Tooltip>
    <Tooltip text="Rules matching by destination port number">
      <button class="breakdown-chip" onclick={() => { searchQuery = "dest_port"; groupBy = "none"; }}>
        By Port <span class="chip-count">{stats.byPort}</span>
      </button>
    </Tooltip>
    <Tooltip text="Rules matching by destination IP address or subnet">
      <button class="breakdown-chip" onclick={() => { searchQuery = "dest_ip"; groupBy = "none"; }}>
        By IP <span class="chip-count">{stats.byIP}</span>
      </button>
    </Tooltip>
    <Tooltip text="Group rules by their match type (process, domain, port, etc.)">
      <button class="breakdown-chip" class:active={groupBy === "operator"} onclick={() => { groupBy = groupBy === "operator" ? "none" : "operator"; expandedGroup = null; }}>
        By Type
      </button>
    </Tooltip>
  </div>

  <div class="toolbar">
    <input
      class="search"
      type="text"
      placeholder="Filter by name, app, domain, operand..."
      bind:value={searchQuery}
    />
    <div class="filter-btns">
      <button class="filter-btn" class:active={filterAction === "all"} onclick={() => filterAction = "all"}>All</button>
      <button class="filter-btn allow" class:active={filterAction === "allow"} onclick={() => filterAction = "allow"}>Allow</button>
      <button class="filter-btn deny" class:active={filterAction === "deny"} onclick={() => filterAction = "deny"}>Deny</button>
    </div>
  </div>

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
          <label for="rule-operator">
            <Tooltip text="How this rule decides which connections to match">
              <span class="form-label-tip">Match type</span>
            </Tooltip>
          </label>
          <select id="rule-operator" bind:value={formOperator}>
            <option value="process_path">Process path</option>
            <option value="process_name">Process name</option>
            <option value="dest_host">Destination host (supports *.domain.com)</option>
            <option value="dest_ip">Destination IP (supports CIDR like 10.0.0.0/8)</option>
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
      {#if OPERATOR_TIPS[formOperator]}
        <div class="form-hint">{OPERATOR_TIPS[formOperator]}</div>
      {/if}
      <div class="form-row mode-row">
        <label class="mode-toggle" class:active={formShadow}>
          <input type="checkbox" bind:checked={formShadow} onchange={() => { if (formShadow) formTrial = false; }} />
          <Tooltip text="Monitor only — the rule matches and counts hits, but does not enforce. Use this to test what a rule would do before activating it.">
            <span class="mode-label">Monitor only</span>
          </Tooltip>
        </label>
        <label class="mode-toggle" class:active={formTrial}>
          <input type="checkbox" bind:checked={formTrial} onchange={() => { if (formTrial) formShadow = false; }} />
          <Tooltip text="Trial mode — the rule enforces for 10 minutes. If you don't confirm it in the Rules list, it auto-reverts. Safe way to test permanent rules.">
            <span class="mode-label">Trial (10 min)</span>
          </Tooltip>
        </label>
      </div>
      {#if formError}
        <div class="form-error">{formError}</div>
      {/if}
      <div class="form-actions">
        <button class="save-btn" onclick={addRule}>Save Rule</button>
      </div>
    </div>
  {/if}

  {#if showBulkImport}
    <div class="form-card">
      <h3 class="bulk-title">Import Domain/IP List</h3>
      <div class="form-row">
        <div class="form-field">
          <label for="bulk-action">Action</label>
          <select id="bulk-action" bind:value={bulkAction}>
            <option value="deny">Deny (block)</option>
            <option value="allow">Allow</option>
          </select>
        </div>
        <div class="form-field">
          <label for="bulk-operator">Type</label>
          <select id="bulk-operator" bind:value={bulkOperator}>
            <option value="dest_host">Domains</option>
            <option value="dest_ip">IP addresses</option>
          </select>
        </div>
        <div class="form-field">
          <label for="bulk-format">Format</label>
          <select id="bulk-format" bind:value={bulkFormat}>
            <option value="lines">One per line</option>
            <option value="hosts">Hosts file (0.0.0.0 domain)</option>
            <option value="csv">CSV (first column)</option>
          </select>
        </div>
      </div>
      <div class="form-field">
        <label for="bulk-text">Paste list below</label>
        <textarea
          id="bulk-text"
          bind:value={bulkText}
          rows="8"
          placeholder={"Example:\nads.example.com\ntracker.net\nmalware.site.org"}
          class="bulk-textarea"
        ></textarea>
        <span class="form-hint">{bulkText.split("\n").filter(l => l.trim() && !l.startsWith("#")).length} entries detected</span>
      </div>
      {#if bulkResult}
        <div class="bulk-result" class:bulk-success={bulkResult.ok} class:bulk-error={!bulkResult.ok}>
          {bulkResult.message}
        </div>
      {/if}
      <div class="form-actions">
        <button class="save-btn" onclick={bulkImport} disabled={bulkImporting || !bulkText.trim()}>
          {bulkImporting ? "Importing..." : "Import Rules"}
        </button>
      </div>
    </div>
  {/if}

  <div class="rules-scroll">
  {#if loading}
    <div class="empty">Loading rules...</div>
  {:else if groupBy !== "none"}
    <!-- Grouped view -->
    {#if groupedRules.length === 0}
      <div class="empty">No rules match your filter.</div>
    {:else}
      <div class="group-list">
        {#each groupedRules as group (group.name)}
          <div class="group-card">
            <div class="group-header" role="button" tabindex="0" onclick={() => expandedGroup = expandedGroup === group.name ? null : group.name} onkeydown={(e) => { if (e.key === 'Enter') expandedGroup = expandedGroup === group.name ? null : group.name; }}>
              <span class="expand">{expandedGroup === group.name ? "▼" : "▶"}</span>
              <span class="group-name">{group.name}</span>
              <span class="group-count">{group.rules.length} rule{group.rules.length !== 1 ? "s" : ""}</span>
              {#if group.allowCount > 0}
                <span class="group-badge allow">{group.allowCount} allow</span>
              {/if}
              {#if group.denyCount > 0}
                <span class="group-badge deny">{group.denyCount} deny</span>
              {/if}
            </div>
            {#if expandedGroup === group.name}
              <div class="group-rules">
                {#each group.rules as rule (rule.id)}
                  <div class="group-rule-row" class:disabled={!rule.enabled} class:shadow-row={rule.shadow} class:trial-row={rule.trial}>
                    <span class="badge" class:allow={rule.action === "ACTION_ALLOW"} class:deny={rule.action === "ACTION_DENY"}>
                      {rule.action === "ACTION_ALLOW" ? "Allow" : "Deny"}
                    </span>
                    <span class="rule-name">{rule.name}</span>
                    {#if rule.shadow}
                      <span class="mode-badge shadow">Monitor ({rule.shadow_hits})</span>
                    {:else if rule.trial}
                      <span class="mode-badge trial">{trialRemaining(rule.expires_at)}</span>
                      <button class="confirm-btn" onclick={() => confirmRule(rule.id)}>Confirm</button>
                    {/if}
                    <span class="rule-operator">
                      {#if OPERATOR_TIPS[rule.operator]}
                        <Tooltip text={OPERATOR_TIPS[rule.operator]}>
                          <span class="tip-label">{rule.operator}</span>
                        </Tooltip>
                      {:else}
                        {rule.operator}
                      {/if}
                    </span>
                    <span class="rule-operand mono">{rule.operand}</span>
                    <button class="toggle-btn" class:active={rule.enabled} onclick={() => toggleRule(rule.id)}>
                      {rule.enabled ? "Active" : "Off"}
                    </button>
                    <button class="remove" onclick={() => removeRule(rule.id)}>Remove</button>
                  </div>
                {/each}
              </div>
            {/if}
          </div>
        {/each}
      </div>
    {/if}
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
          <th>
            <Tooltip text="How this rule matches connections — by process, domain, IP, port, or pattern">
              <span class="tip-label">Match Type</span>
            </Tooltip>
          </th>
          <th>Value</th>
          <th>Mode</th>
          <th>Status</th>
          <th></th>
        </tr>
      </thead>
      <tbody>
        {#each filteredRules as rule (rule.id)}
          <tr class:disabled={!rule.enabled} class:shadow-row={rule.shadow} class:trial-row={rule.trial}>
            <td>{rule.name}</td>
            <td>
              <span class="badge" class:allow={rule.action === "ACTION_ALLOW"} class:deny={rule.action === "ACTION_DENY"}>
                {rule.action === "ACTION_ALLOW" ? "Allow" : "Deny"}
              </span>
            </td>
            <td class="operator-col">
              {#if OPERATOR_TIPS[rule.operator]}
                <Tooltip text={OPERATOR_TIPS[rule.operator]}>
                  <span class="tip-label mono">{rule.operator}</span>
                </Tooltip>
              {:else}
                <span class="mono">{rule.operator}</span>
              {/if}
            </td>
            <td class="mono">{rule.operand}</td>
            <td>
              {#if rule.shadow}
                <Tooltip text="Monitor only — matches and counts but does not enforce. {rule.shadow_hits} matches so far.">
                  <span class="mode-badge shadow">Monitor ({rule.shadow_hits})</span>
                </Tooltip>
              {:else if rule.trial}
                <span class="mode-badge trial">{trialRemaining(rule.expires_at)}</span>
                <button class="confirm-btn" onclick={() => confirmRule(rule.id)}>Confirm</button>
              {:else}
                <span class="mode-badge enforce">Enforce</span>
              {/if}
            </td>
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
</div>

<style>
  .header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 0.75rem;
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

  .stats-row {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 8px;
    margin-bottom: 0.75rem;
  }

  .stat-card {
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 8px;
    padding: 0.75rem;
    text-align: center;
  }

  .stat-value {
    display: block;
    font-size: 1.3rem;
    font-weight: 700;
  }

  .stat-label {
    font-size: 0.65rem;
    color: #585b70;
    text-transform: uppercase;
    letter-spacing: 0.03em;
  }

  .breakdown-row {
    display: flex;
    gap: 6px;
    margin-bottom: 0.75rem;
    flex-wrap: wrap;
  }

  .breakdown-chip {
    display: flex;
    align-items: center;
    gap: 6px;
    background: #1e1e2e;
    border: 1px solid #313244;
    border-radius: 16px;
    padding: 4px 12px;
    font-size: 0.75rem;
    color: #a6adc8;
    cursor: pointer;
    transition: all 0.15s;
    user-select: none;
  }

  .breakdown-chip:hover {
    border-color: #45475a;
    color: #cdd6f4;
  }

  .breakdown-chip.active {
    background: #313244;
    border-color: #89b4fa;
    color: #89b4fa;
  }

  .chip-count {
    background: #313244;
    padding: 1px 6px;
    border-radius: 10px;
    font-size: 0.65rem;
    color: #585b70;
  }

  .breakdown-chip.active .chip-count {
    background: rgba(137, 180, 250, 0.2);
    color: #89b4fa;
  }

  .toolbar {
    display: flex;
    gap: 0.75rem;
    margin-bottom: 1rem;
    align-items: center;
  }

  .search {
    flex: 1;
    background: #0d1117;
    border: 1px solid #30363d;
    border-radius: 6px;
    padding: 0.45rem 0.75rem;
    color: #e1e4e8;
    font-size: 0.85rem;
  }

  .search:focus {
    outline: none;
    border-color: #58a6ff;
  }

  .search::placeholder {
    color: #484f58;
  }

  .filter-btns {
    display: flex;
    gap: 2px;
    background: #1e1e2e;
    border-radius: 6px;
    padding: 2px;
    border: 1px solid #313244;
  }

  .filter-btn {
    background: transparent;
    color: #6c7086;
    border: none;
    border-radius: 4px;
    padding: 4px 10px;
    font-size: 0.75rem;
    cursor: pointer;
    font-weight: 500;
  }

  .filter-btn:hover { background: #313244; color: #cdd6f4; }
  .filter-btn.active { background: #45475a; color: #cdd6f4; }
  .filter-btn.allow.active { background: rgba(35, 134, 54, 0.3); color: #3fb950; }
  .filter-btn.deny.active { background: rgba(218, 54, 51, 0.3); color: #f85149; }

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

  .bulk-title {
    font-size: 0.95rem;
    font-weight: 600;
    margin: 0 0 0.75rem;
    color: #e1e4e8;
  }

  .bulk-textarea {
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
  .bulk-textarea:focus {
    outline: none;
    border-color: #58a6ff;
  }

  .bulk-result {
    padding: 0.5rem 0.75rem;
    border-radius: 6px;
    font-size: 0.8rem;
    margin-bottom: 0.5rem;
  }
  .bulk-success {
    background: rgba(35, 134, 54, 0.15);
    color: #3fb950;
    border: 1px solid rgba(35, 134, 54, 0.3);
  }
  .bulk-error {
    background: rgba(248, 81, 73, 0.15);
    color: #f85149;
    border: 1px solid rgba(248, 81, 73, 0.3);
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

  .form-label-tip {
    border-bottom: 1px dotted #585b70;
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

  .form-hint {
    font-size: 0.75rem;
    color: #585b70;
    margin-bottom: 0.5rem;
    padding: 4px 0;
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

  .rules-scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    overflow-x: hidden;
    background: #0d1117;
  }

  /* Group view */
  .group-list {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .group-card {
    background: #161b22;
    border: 1px solid #21262d;
    border-radius: 8px;
    overflow: hidden;
  }

  .group-header {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 14px;
    cursor: pointer;
    user-select: none;
  }

  .group-header:hover {
    background: #1c2129;
  }

  .expand {
    color: #585b70;
    font-size: 0.7rem;
    width: 12px;
    flex-shrink: 0;
  }

  .group-name {
    font-weight: 600;
    font-size: 0.85rem;
    color: #cdd6f4;
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .group-count {
    font-size: 0.72rem;
    color: #585b70;
    flex-shrink: 0;
  }

  .group-badge {
    padding: 1px 6px;
    border-radius: 4px;
    font-size: 0.65rem;
    font-weight: 600;
    flex-shrink: 0;
  }

  .group-badge.allow {
    background: rgba(35, 134, 54, 0.2);
    color: #3fb950;
  }

  .group-badge.deny {
    background: rgba(218, 54, 51, 0.2);
    color: #f85149;
  }

  .group-rules {
    border-top: 1px solid #21262d;
  }

  .group-rule-row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 14px 6px 34px;
    font-size: 0.8rem;
  }

  .group-rule-row:hover {
    background: #1c2129;
  }

  .group-rule-row.disabled {
    opacity: 0.5;
  }

  .rule-name {
    color: #cdd6f4;
    min-width: 100px;
    flex-shrink: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .rule-operator {
    color: #585b70;
    font-size: 0.72rem;
    flex-shrink: 0;
  }

  .rule-operand {
    flex: 1;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: #a6adc8;
  }

  .tip-label {
    border-bottom: 1px dotted #585b70;
  }

  /* Table view */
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
    border-collapse: separate;
    border-spacing: 0;
  }

  th {
    text-align: left;
    padding: 0.6rem 0.75rem;
    font-size: 0.75rem;
    text-transform: uppercase;
    color: #8b949e;
    background: #0d1117;
    position: sticky;
    top: 0;
    z-index: 5;
    border-bottom: 2px solid #21262d;
    box-shadow: 0 -20px 0 20px #0d1117;
  }

  tbody tr {
    background: #0d1117;
  }

  td {
    padding: 0.5rem 0.75rem;
    border-bottom: 1px solid #161b22;
    font-size: 0.85rem;
  }

  tbody tr:hover {
    background: #161b22;
  }

  tr.disabled td {
    opacity: 0.5;
  }

  .mono {
    font-family: "SF Mono", "Fira Code", monospace;
    font-size: 0.8rem;
  }

  .operator-col {
    white-space: nowrap;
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
    flex-shrink: 0;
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
    flex-shrink: 0;
  }

  .remove:hover {
    color: #f85149;
    border-color: #f85149;
  }

  /* Shadow & trial mode styles */
  .mode-row {
    gap: 1rem;
    margin-bottom: 0.5rem;
  }

  .mode-toggle {
    display: flex;
    align-items: center;
    gap: 0.4rem;
    font-size: 0.8rem;
    color: #8b949e;
    cursor: pointer;
    padding: 0.3rem 0.6rem;
    border-radius: 6px;
    border: 1px solid #30363d;
    transition: all 0.15s;
  }

  .mode-toggle:hover { background: #21262d; }

  .mode-toggle.active {
    border-color: #89b4fa;
    color: #cdd6f4;
    background: rgba(137, 180, 250, 0.08);
  }

  .mode-toggle input { display: none; }

  .mode-label {
    border-bottom: 1px dotted #585b70;
  }

  .mode-badge {
    display: inline-block;
    padding: 0.1rem 0.4rem;
    border-radius: 4px;
    font-size: 0.65rem;
    font-weight: 600;
    white-space: nowrap;
  }

  .mode-badge.enforce {
    background: rgba(137, 180, 250, 0.1);
    color: #585b70;
  }

  .mode-badge.shadow {
    background: rgba(203, 166, 247, 0.15);
    color: #cba6f7;
  }

  .mode-badge.trial {
    background: rgba(249, 226, 175, 0.15);
    color: #f9e2af;
  }

  .shadow-row td:first-child,
  .shadow-row .rule-name {
    font-style: italic;
  }

  .trial-row {
    border-left: 2px solid #f9e2af;
  }

  .confirm-btn {
    background: #238636;
    color: white;
    border: none;
    border-radius: 4px;
    padding: 0.15rem 0.5rem;
    font-size: 0.7rem;
    font-weight: 600;
    cursor: pointer;
    flex-shrink: 0;
  }

  .confirm-btn:hover { background: #2ea043; }

  @media (max-width: 900px) {
    .stats-row { grid-template-columns: repeat(2, 1fr); }
    .breakdown-row { gap: 4px; }
    .toolbar { flex-direction: column; }
    .group-rule-row { padding-left: 20px; flex-wrap: wrap; }
  }
</style>
