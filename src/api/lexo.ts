import { Call } from "@wailsio/runtime";

export function shell<T = void>(method: string, ...args: unknown[]): Promise<T> {
  return Call.ByName(`main.ShellService.${method}`, ...args);
}

// Forward UI cancellation to Wails so the Go context and any pending model
// request are released as soon as the user abandons the action.
export async function cancellable<T>(signal: AbortSignal, method: string, ...args: unknown[]): Promise<T> {
  signal.throwIfAborted();
  const call = Call.ByName(`main.ShellService.${method}`, ...args);
  const cancel = () => { void call.cancel(); };
  signal.addEventListener("abort", cancel, { once: true });
  try {
    return await call;
  } finally {
    signal.removeEventListener("abort", cancel);
  }
}
