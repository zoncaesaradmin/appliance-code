import React, { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { BackupOperationCard } from "./BackupRestorePage";
const api = vi.hoisted(() => ({ getSystemBackup: vi.fn() }));
vi.mock("../lib/api", () => ({ client: api }));

it("refreshes only the running operation and stops polling after completion", async () => {
  vi.useFakeTimers(); Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  const node = document.createElement("div"), root = createRoot(node);
  api.getSystemBackup.mockResolvedValueOnce({ id: "fixture", status: "running" }).mockResolvedValue({ id: "fixture", status: "succeeded" });
  try {
    await act(async () => root.render(<BackupOperationCard operation={{ id: "fixture", status: "running" }} />));
    await act(async () => { await vi.advanceTimersByTimeAsync(3000); });
    expect(node.textContent).toContain("succeeded");
    expect(api.getSystemBackup).toHaveBeenCalledTimes(2);
    await act(async () => { await vi.advanceTimersByTimeAsync(6000); });
    expect(api.getSystemBackup).toHaveBeenCalledTimes(2);
  } finally { act(() => root.unmount()); vi.useRealTimers(); }
});
