type LogLevel = "info" | "warn" | "error";

export type LogEntry = {
  timestamp: number;
  level: LogLevel;
  source: string;
  message: string;
};

const MAX_LOGS = 500;
let entries: LogEntry[] = [];
let listeners: Array<() => void> = [];

function add(level: LogLevel, source: string, message: string) {
  entries = [{ timestamp: Date.now(), level, source, message }, ...entries.slice(0, MAX_LOGS - 1)];
  for (const fn of listeners) fn();
}

export const appLog = {
  info: (source: string, message: string) => add("info", source, message),
  warn: (source: string, message: string) => add("warn", source, message),
  error: (source: string, message: string) => add("error", source, message),
  getAll: () => entries,
  subscribe: (fn: () => void) => {
    listeners.push(fn);
    return () => { listeners = listeners.filter(l => l !== fn); };
  },
  clear: () => { entries = []; for (const fn of listeners) fn(); },
};
