import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ProviderPage } from "./ProviderPage";

const api = vi.hoisted(() => ({
  getProviderContext: vi.fn(),
  listOperatorOfferings: vi.fn(),
  listProviderOfferingAccess: vi.fn(),
  requestProviderOfferingAccess: vi.fn(),
  setProviderOfferingAccess: vi.fn(),
  listBusinessTools: vi.fn(),
  listProviderMembers: vi.fn(),
  listOfferings: vi.fn(),
  listProviderTools: vi.fn(),
  createProvider: vi.fn()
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
  api.createProvider.mockResolvedValue({ id: "provider-1", name: "New Provider", description: "", active: true, created_at: "", updated_at: "" });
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

it("shows only enabled business tools on the provider tools tab", async () => {
  api.listProviderTools.mockResolvedValue([
    { provider_id: "provider-1", tool_id: "service-planning", name: "Service planning", description: "Plan service work.", category: "operations", enabled: true, configuration: {} },
    { provider_id: "provider-1", tool_id: "business-records", name: "Business records", description: "Keep business records.", category: "operations", enabled: false, configuration: {} }
  ]);

  await act(async () => {
    root.render(<ProviderPage pathname="/provider/tools" />);
  });

  expect(element.textContent).toContain("Service planning");
  expect(element.textContent).not.toContain("Business records");
  expect(element.querySelector("button")?.textContent).toBe("Disable");
  expect(element.textContent).toContain("View all platform tools");
});

it("renders the complete platform business-tool catalog on the deeper page", async () => {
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
    root.render(<ProviderPage pathname="/provider/tools/catalog" />);
  });

  expect(element.textContent).toContain("Service planning");
  expect(element.textContent).toContain("available to enable");
  expect(element.querySelector("button")?.textContent).toBe("Enable");
  expect(element.textContent).toContain("Back to enabled tools");
});

it("shows the platform business-tool catalog before provider profile completion", async () => {
  api.getProviderContext.mockResolvedValue({
    user_id: "provider-applicant",
    role: undefined,
    operator: false,
    providers: [],
  });
  api.listBusinessTools.mockResolvedValue([{
    tool_id: "customer-communications",
    name: "Customer communications",
    description: "Manage service updates.",
    category: "communications"
  }]);

  await act(async () => {
    root.render(<ProviderPage pathname="/provider/tools/catalog" />);
  });

  expect(element.textContent).toContain("Customer communications");
  expect(element.textContent).toContain("available to enable");
  expect(element.querySelector("button")?.textContent).not.toBe("Enable");
});

it("creates a provider directly when the profile is completed", async () => {
  api.getProviderContext
    .mockResolvedValueOnce({ user_id: "provider-user", role: undefined, operator: false, providers: [] })
    .mockResolvedValueOnce({ user_id: "provider-user", role: "provider-admin", operator: false, providers: [{ id: "provider-1", name: "New Provider", description: "", active: true, created_at: "", updated_at: "" }] });

  await act(async () => {
    root.render(<ProviderPage pathname="/provider" />);
  });

  const inputs = element.querySelectorAll("input");
  const nameInput = inputs[0] as HTMLInputElement;
  await act(async () => {
    const valueSetter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set;
    valueSetter?.call(nameInput, "New Provider");
    nameInput.dispatchEvent(new Event("input", { bubbles: true }));
    element.querySelector("form")?.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
  });

  expect(api.createProvider).toHaveBeenCalledWith({ name: "New Provider", description: "" });
  expect(element.textContent).toContain("Provider profile saved");
});

it("shows only approved operator offerings in the provider offerings tab", async () => {
  api.listOperatorOfferings.mockResolvedValue([
    { slug: "water-can", name: "Water can service", description: "Water delivery", enabled: true, updated_at: "" },
    { slug: "monthly-fee", name: "Monthly fee", description: "Monthly fee collection", enabled: true, updated_at: "" }
  ]);
  api.listProviderOfferingAccess.mockResolvedValue([
    { id: "request-1", provider_id: "provider-1", operator_account_id: "default-operator-account", catalog_slug: "water-can", requested_by: "provider-user", status: "approved", enabled: true, requested_at: "", updated_at: "" }
  ]);

  await act(async () => {
    root.render(<ProviderPage pathname="/provider/offerings" />);
  });

  expect(element.textContent).toContain("Water can service");
  expect(element.textContent).not.toContain("Monthly fee");
  expect(element.textContent).toContain("Enabled offerings");
  expect(element.textContent).toContain("Disable");
  expect(element.textContent).toContain("Enable offering +");
});

it("enables an approved offering from the full operator catalog", async () => {
  api.listOperatorOfferings.mockResolvedValue([
    { slug: "water-can", name: "Water can service", description: "Water delivery", enabled: true, updated_at: "" }
  ]);
  api.listProviderOfferingAccess.mockResolvedValue([
    { id: "request-1", provider_id: "provider-1", operator_account_id: "default-operator-account", catalog_slug: "water-can", requested_by: "provider-user", status: "approved", enabled: false, requested_at: "", updated_at: "" }
  ]);
  api.setProviderOfferingAccess.mockResolvedValue({
    id: "request-1", provider_id: "provider-1", operator_account_id: "default-operator-account", catalog_slug: "water-can", requested_by: "provider-user", status: "approved", enabled: true, requested_at: "", updated_at: ""
  });

  await act(async () => {
    root.render(<ProviderPage pathname="/provider/operator-offerings" />);
  });

  const toggle = element.querySelector('[role="switch"]') as HTMLButtonElement;
  expect(toggle.getAttribute("aria-checked")).toBe("false");
  await act(async () => {
    toggle.click();
  });

  expect(api.setProviderOfferingAccess).toHaveBeenCalledWith("provider-1", "water-can", true);
  expect(element.textContent).toContain("Water can service enabled");
});

it("lets a provider request an unapproved operator offering from the deeper catalog", async () => {
  api.listOperatorOfferings.mockResolvedValue([
    { slug: "water-can", name: "Water can service", description: "Water delivery", enabled: true, updated_at: "" }
  ]);
  api.requestProviderOfferingAccess.mockResolvedValue({
    id: "request-1", provider_id: "provider-1", operator_account_id: "default-operator-account", catalog_slug: "water-can", requested_by: "provider-user", status: "pending", enabled: false, requested_at: "", updated_at: ""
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
