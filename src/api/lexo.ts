import { Call } from "@wailsio/runtime";

export function shell<T = void>(method: string, ...args: unknown[]): Promise<T> {
  return Call.ByName(`main.ShellService.${method}`, ...args);
}
