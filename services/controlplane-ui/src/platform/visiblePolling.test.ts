import { afterEach, expect, it, vi } from "vitest";
import { pollVisible } from "./visiblePolling";
afterEach(() => vi.useRealTimers());

it("does not overlap a slow operation and stops on disposal", async () => {
  vi.useFakeTimers();
  let finish!: () => void;
  const task = vi.fn(() => new Promise<void>((resolve) => { finish = resolve; }));
  const stop = pollVisible(task, 1000);
  await vi.advanceTimersByTimeAsync(3000);
  expect(task).toHaveBeenCalledTimes(1);
  finish(); await vi.advanceTimersByTimeAsync(1000);
  expect(task).toHaveBeenCalledTimes(2);
  const signal = task.mock.calls[0] as unknown as [AbortSignal];
  stop(); expect(signal[0].aborted).toBe(true);
  await vi.advanceTimersByTimeAsync(5000);
  expect(task).toHaveBeenCalledTimes(2);
});
