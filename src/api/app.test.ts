import { Call, Events, System } from "@wailsio/runtime";
import { describe, expect, it, vi } from "vitest";
import { appApi, listenWindowEvent } from "./app";

vi.mock("@wailsio/runtime", () => ({
  Call: { ByName: vi.fn() },
  Events: { On: vi.fn() },
  System: { IsDesktop: vi.fn() },
}));

describe("desktop adapter", () => {
  it("calls the Wails shell bindings with positional arguments", async () => {
    vi.mocked(Call.ByName).mockResolvedValue(undefined);

    await appApi.hidePopup();
    await appApi.dismissCompose();
    await appApi.openMainDetail(42);
    await appApi.openMainSettings();

    expect(vi.mocked(Call.ByName).mock.calls).toEqual([
      ["main.ShellService.HidePopup"],
      ["main.ShellService.DismissCompose"],
      ["main.ShellService.OpenMainDetail", 42],
      ["main.ShellService.OpenMainSettings"],
    ]);
  });

  it("passes native event data through and returns the unsubscribe function", () => {
    const unsubscribe = vi.fn();
    vi.mocked(Events.On).mockImplementationOnce((name, handler) => {
      handler({ name, data: 42 });
      return unsubscribe;
    });
    const handler = vi.fn();

    const off = listenWindowEvent("main:open-detail", handler);
    expect(Events.On).toHaveBeenCalledWith("main:open-detail", expect.any(Function));
    expect(handler).toHaveBeenCalledWith(42);
    off();
    expect(unsubscribe).toHaveBeenCalledOnce();
  });

  it("reports an unavailable shell action in browser preview", async () => {
    vi.mocked(System.IsDesktop).mockReturnValueOnce(false);
    vi.mocked(Call.ByName).mockRejectedValueOnce(new Error("No native runtime"));
    await expect(appApi.hidePopup()).rejects.toThrow("Window actions require the desktop app");
  });
});
