declare global {
  interface Window {
    go: {
      app: {
        App: {
          GetVersion(): Promise<string>;
          GetDaemonStatus(): Promise<Record<string, unknown>>;
          GetRules(): Promise<Record<string, unknown>[]>;
          GetConnections(limit: number): Promise<Record<string, unknown>>;
          GetConnectionsFiltered(
            limit: number, offset: number,
            process: string, dstHost: string, dstIP: string, dstPort: number,
            verdict: string, protocol: string, search: string,
            sinceMs: number, untilMs: number
          ): Promise<Record<string, unknown>>;
          SubmitVerdict(
            connectionID: number,
            action: string,
            duration: string
          ): Promise<void>;
          AddRule(
            name: string,
            action: string,
            operator: string,
            operand: string,
            duration: string
          ): Promise<void>;
          AddRuleEx(
            name: string,
            action: string,
            operator: string,
            operand: string,
            duration: string,
            shadow: boolean,
            trial: boolean
          ): Promise<void>;
          RemoveRule(id: string): Promise<void>;
          ToggleRule(id: string): Promise<void>;
          ConfirmRule(id: string): Promise<void>;
          IsConnected(): Promise<boolean>;
          SetPaused(paused: boolean): Promise<void>;
          GetPaused(): Promise<boolean>;
          Quit(): Promise<void>;
          PromptDismissed(): Promise<void>;
          IsPromptOnly(): Promise<boolean>;
          GetStatusText(): Promise<string>;
          LoadSettings(): Promise<Record<string, unknown>>;
          SaveSettings(
            daemonAddr: string,
            defaultAction: string,
            promptTimeout: number,
            startMinimized: boolean
          ): Promise<void>;
          GetDNSRecords(limit: number): Promise<Record<string, unknown>>;
          GetDNSRecordsFiltered(
            limit: number, offset: number,
            domain: string, process: string, ip: string, search: string,
            sinceMs: number, untilMs: number
          ): Promise<Record<string, unknown>>;
          ExportPCAP(
            process: string, dstHost: string, dstIP: string, dstPort: number,
            verdict: string, protocol: string, search: string,
            sinceMs: number, untilMs: number, maxPackets: number
          ): Promise<Record<string, unknown>>;
          GetDBStats(): Promise<Record<string, unknown>>;
          QuerySQL(query: string, maxRows: number): Promise<Record<string, unknown>>;
          SetDBMaxSize(sizeMB: number): Promise<void>;
          GetDNSConfig(): Promise<Record<string, unknown>>;
          SetDNSConfig(enabled: boolean, protocol: string, upstream: string, fallback: string): Promise<void>;
          BulkAddRules(action: string, operator: string, format: string, rawText: string, priority: number): Promise<Record<string, unknown>>;
          GeoLookup(ip: string): Promise<Record<string, unknown> | null>;
          GeoLookupBatch(
            ips: string[]
          ): Promise<Record<string, Record<string, unknown>>>;
          GeoLookupHosts(
            hosts: string[]
          ): Promise<Record<string, Record<string, unknown>>>;
          GeoLookupHome(): Promise<Record<string, unknown>>;
          ListTunnels(): Promise<Record<string, unknown>[]>;
          ImportTunnelConfig(configText: string): Promise<Record<string, unknown>>;
          TunnelUp(name: string): Promise<Record<string, unknown>>;
          TunnelDown(name: string): Promise<Record<string, unknown>>;
          RemoveTunnel(name: string): Promise<Record<string, unknown>>;
          GetSplitRoutes(): Promise<Record<string, unknown>>;
          AddSplitRoute(processPath: string, tunnelName: string): Promise<Record<string, unknown>>;
          RemoveSplitRoute(processPath: string): Promise<Record<string, unknown>>;
          SetSplitEnabled(enabled: boolean): Promise<Record<string, unknown>>;
          ListMultiHopChains(): Promise<Record<string, unknown>[]>;
          AddMultiHopChain(name: string, tunnelNames: string[]): Promise<Record<string, unknown>>;
          RemoveMultiHopChain(name: string): Promise<Record<string, unknown>>;
          ConnectMultiHopChain(name: string): Promise<Record<string, unknown>>;
          DisconnectMultiHopChain(name: string): Promise<Record<string, unknown>>;
          GetDNSCryptStatus(): Promise<Record<string, unknown>>;
          AddDNSCryptServer(name: string, stamp: string): Promise<Record<string, unknown>>;
          RemoveDNSCryptServer(name: string): Promise<Record<string, unknown>>;
          SetDNSCryptDefault(name: string): Promise<Record<string, unknown>>;
          StartDNSCrypt(): Promise<Record<string, unknown>>;
          StopDNSCrypt(): Promise<Record<string, unknown>>;
          GetProxyStatus(): Promise<Record<string, unknown>>;
          SetProxyConfig(
            socks5Enabled: boolean, socks5Addr: string, socks5Upstream: string,
            httpEnabled: boolean, httpAddr: string, httpUpstream: string
          ): Promise<Record<string, unknown>>;
          GetAppCategories(): Promise<Record<string, unknown>[]>;
          GetAppCategory(execPath: string): Promise<Record<string, unknown>>;
        };
      };
    };
    runtime: {
      EventsOn(event: string, callback: (...args: any[]) => void): void;
      EventsOff(event: string): void;
      WindowHide(): void;
      WindowShow(): void;
    };
  }
}

export function getBackend() {
  return typeof window !== "undefined" ? window.go?.app?.App : undefined;
}

export function getRuntime() {
  return typeof window !== "undefined" ? window.runtime : undefined;
}
