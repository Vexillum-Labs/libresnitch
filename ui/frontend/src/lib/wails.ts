declare global {
  interface Window {
    go: {
      app: {
        App: {
          GetVersion(): Promise<string>;
          GetDaemonStatus(): Promise<Record<string, unknown>>;
          GetRules(): Promise<Record<string, unknown>[]>;
          GetConnections(limit: number): Promise<Record<string, unknown>[]>;
          SubmitVerdict(
            connectionID: number,
            action: string,
            duration: string
          ): Promise<void>;
          AddRule(
            name: string,
            action: string,
            operator: string,
            operand: string
          ): Promise<void>;
          RemoveRule(id: string): Promise<void>;
          ToggleRule(id: string): Promise<void>;
          IsConnected(): Promise<boolean>;
        };
      };
    };
  }
}

export const backend =
  typeof window !== "undefined" ? window.go?.app?.App : undefined;
