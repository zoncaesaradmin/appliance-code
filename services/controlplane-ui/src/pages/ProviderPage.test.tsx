import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ProviderPage } from "./ProviderPage";

const api = vi.hoisted(() => ({
  getProviderContext: vi.fn(),
  listOperatorOfferings: vi.fn(),
  listProviderOfferingAccess: vi.fn(),
  requestProviderOfferingAccess: vi.fn(),
  listBusinessTools: vi.fn(),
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
  api.listOperatorOfferings.mockResolvedValue([]);
  api.listProviderOfferingAccess.mockResolvedValue([]);
  api.requestProviderOfferingAccess.mockResolvedValue({});
  api.listBusinessTools.mockResolvedValue([]);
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

it("renders the platform business tools for the selected provider", async () => {
  api.listProviderTools.mockResolvedValue([{
    provider_id: "provider-1",
    tool_id: "service-planning",
    name: "Service planning",
    description: "Plan service work.",
    category: "operations",
    enabled: false,
    configuration: {}
  }]);

  await act(async () => {
    root.render(<ProviderPage pathname="/provider/tools" />);
  });

  expect(element.textContent).toContain("Service planning");
  expect(element.textContent).toContain("available to enable");
  expect(element.querySelector("button")?.textContent).toBe("Enable");
});

it("shows the platform business-tool catalog before provider approval", async () => {
  api.getProviderContext.mockResolvedValue({
    user_id: "provider-applicant",
    role: undefined,
    operator: false,
    providers: [],
    application: { status: "pending", business_name: "New Provider", description: "", contact_notes: "" }
  });
  api.listBusinessTools.mockResolvedValue([{
    tool_id: "customer-communications",
    name: "Customer communications",
    description: "Manage service updates.",
    category: "communications"
  }]);

  await act(async () => {
    root.render(<ProviderPage pathname="/provider/tools" />);
  });

  expect(element.textContent).toContain("Customer communications");
  expect(element.textContent).toContain("Available after approval");
  expect(element.querySelector("button")?.textContent).not.toBe("Enable");
});

it("shows only approved operator offerings in the provider offerings tab", async () => {
  api.listOperatorOfferings.mockResolvedValue([
    { slug: "water-can", name: "Water can service", description: "Water delivery", enabled: true, updated_at: "" },
    { slug: "monthly-fee", name: "Monthly fee", description: "Monthly fee collection", enabled: true, updated_at: "" }
  ]);
  api.listProviderOfferingAccess.mockResolvedValue([
    { id: "request-1", provider_id: "provider-1", operator_account_id: "default-operator-account", catalog_slug: "water-can", requested_by: "provider-user", status: "approved", requested_at: "", updated_at: "" }
  ]);

  await act(async () => {
    root.render(<ProviderPage pathname="/provider/offerings" />);
  });

  expect(element.textContent).toContain("Water can service");
  expect(element.textContent).not.toContain("Monthly fee");
  expect(element.textContent).toContain("Approved services");
});

it("lets a provider request an unapproved operator offering from the deeper catalog", async () => {
  api.listOperatorOfferings.mockResolvedValue([
    { slug: "water-can", name: "Water can service", description: "Water delivery", enabled: true, updated_at: "" }
  ]);
  api.requestProviderOfferingAccess.mockResolvedValue({
    id: "request-1", provider_id: "provider-1", operator_account_id: "default-operator-account", catalog_slug: "water-can", requested_by: "provider-user", status: "pending", requested_at: "", updated_at: ""
  });

  await act(async () => {
    root.render(<ProviderPage pathname="/provider/operator-offerings" />);
  });

  const requestButton = Array.from(element.querySelectorAll("button")).find((button) => button.textContent === "Request approval");
  expect(requestButton).toBeDefined();
  await act(async () => {
    requestButton?.click();
  });

  expect(api.requestProviderOfferingAccess).toHaveBeenCalledWith("provider-1", "water-can");
  expect(element.textContent).toContain("access request sent to the operator");
});
