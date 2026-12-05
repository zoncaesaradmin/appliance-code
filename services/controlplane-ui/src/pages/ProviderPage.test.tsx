import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ProviderPage } from "./ProviderPage";

const api = vi.hoisted(() => ({
  getProviderContext: vi.fn(),
  listProviderOfferingCatalog: vi.fn(),
  listProviderMembers: vi.fn(),
  listOfferings: vi.fn(),
  listProviderTools: vi.fn(),
  listProviderChannels: vi.fn()
}));

vi.mock("../lib/api", () => ({ client: api }));
vi.mock("../components", () => ({
  Card: ({ title, children }: { title: string; children: React.ReactNode }) => <section><h2>{title}</h2>{children}</section>,
  EmptyState: ({ message }: { message: string }) => <p>{message}</p>
}));

let element: HTMLDivElement;
let root: Root;

beforeEach(() => {
  vi.clearAllMocks();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div");
  document.body.append(element);
  root = createRoot(element);
  api.getProviderContext.mockResolvedValue({
    user_id: "provider-user",
    role: "provider-admin",
    operator: false,
    providers: [{ id: "provider-1", name: "Local Services", description: "", active: true, created_at: "", updated_at: "" }]
  });
  api.listProviderOfferingCatalog.mockResolvedValue([]);
  api.listProviderMembers.mockResolvedValue([]);
  api.listOfferings.mockResolvedValue([]);
  api.listProviderTools.mockResolvedValue([]);
  api.listProviderChannels.mockResolvedValue([]);
});

afterEach(() => {
  act(() => root.unmount());
  element.remove();
});

it("uses the scoped provider context without rendering an organization selector", async () => {
  await act(async () => {
    root.render(<ProviderPage pathname="/provider" />);
  });

  expect(api.getProviderContext).toHaveBeenCalledTimes(1);
  expect(element.querySelector("select")).toBeNull();
  expect(element.querySelector("h1")?.textContent).toBe("Local Services");
  expect(element.textContent).not.toContain("Select a provider");
});
