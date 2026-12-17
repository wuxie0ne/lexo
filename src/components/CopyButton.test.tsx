import { act, fireEvent, render, screen } from "@testing-library/react";
import { Clipboard } from "@wailsio/runtime";
import { afterEach, expect, it, vi } from "vitest";
import { CopyButton } from "./CopyButton";
import { Study } from "./Study";

vi.mock("@wailsio/runtime", () => ({ Clipboard: { SetText: vi.fn() } }));
const write = vi.mocked(Clipboard.SetText);
afterEach(() => write.mockReset());

it("copies the chosen language verbatim without requesting analysis", async () => {
  write.mockResolvedValue(undefined);
  render(<Study english={"Hi,\nAlex!"} translation="你好，Alex！" auto={false} />);
  await act(async () => fireEvent.click(screen.getByText("复制英文")));
  await act(async () => fireEvent.click(screen.getByText("复制中文")));
  expect(write.mock.calls).toEqual([["Hi,\nAlex!"], ["你好，Alex！"]]);
  expect(screen.getAllByText("已复制")).toHaveLength(2);
});

it("ignores old completions after navigation and supports retrying a failed copy", async () => {
  let finish!: () => void;
  write.mockReturnValueOnce(new Promise<void>(resolve => { finish = resolve; }))
    .mockRejectedValueOnce(Error()).mockResolvedValue(undefined);
  const { rerender } = render(<CopyButton label="复制英文" text="first" />);
  fireEvent.click(screen.getByText("复制英文"));
  rerender(<CopyButton label="复制英文" text="second" />);
  await act(async () => finish());
  fireEvent.click(screen.getByText("复制英文"));
  fireEvent.click(await screen.findByText("复制失败"));
  expect(await screen.findByText("已复制")).toBeVisible();
  expect(write.mock.calls).toEqual([["first"], ["second"], ["second"]]);
});
