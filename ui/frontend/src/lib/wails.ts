declare global {
  interface Window {
    go: {
      app: {
        App: {
          GetVersion(): Promise<string>;
          GetDaemonStatus(): Promise<Record<string, unknown>>;
          GetStatistics(): Promise<Record<string, unknown>>;
          GetRules(): Promise<Record<string, unknown>[]>;
          SubmitVerdict(
            connectionID: number,
            action: string,
            duration: string
          ): Promise<void>;
        };
      };
    };
  }
}

export const backend = typeof window !== "undefined" ? window.go?.app?.App : undefined;
