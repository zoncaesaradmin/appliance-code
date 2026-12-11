import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { ProviderBilling } from "./ProviderBilling";
import { ResourceBoundary, useResourceClient } from "../../platform/ResourceBoundary";
import { CustomerBills } from "./CustomerBills";

const api = vi.hoisted(() => ({ provider: vi.fn(), issue: vi.fn(), bills: vi.fn() }));
vi.mock("./api", () => ({ monthlyFee: api }));
vi.mock("../../workspaces/provider/ProviderContext", () => ({ useProviderContext: () => ({ provider: { active: true, id: "provider" } }) }));

it("issues to the reviewed recipient selection and shows the issued bills", async () => {
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  const element = document.createElement("div");
  document.body.append(element);
  const root = createRoot(element);
  const bill = { id: 1, month: "2026-12", due_date: "2026-12-31", description: "Monthly fee", amount_minor: 25000, provider_name: "Local Services", zonity_name: "North Court" };
  const preview = {
    zonities: [{ id: "north", name: "North Court", active: true }],
    can_issue: true, can_record: true, revision: "reviewed",
    recipients: [{ id: "member-a", phone_suffix: "1111", excluded: false }, { id: "member-b", phone_suffix: "2222", excluded: false }],
    bills: []
  };
  api.provider.mockResolvedValue(preview);
  api.issue.mockImplementation(async () => api.provider.mockResolvedValue({ ...preview, bills: [bill] }));
  api.bills.mockResolvedValue({ bills: [bill], due_count: 1 });
  const setInput = (selector: string, value: string) => {
    const input = element.querySelector<HTMLInputElement>(selector)!;
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(input, value);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  };
  try {
    await act(async () => root.render(<ProviderBilling />));
    await act(async () => {
      setInput('input[type="month"]', "2026-12");
      const select = element.querySelector("select")!;
      select.value = "north";
      select.dispatchEvent(new Event("change", { bubbles: true }));
    });
    await act(async () => {
      setInput('input[type="number"]', "250");
      setInput('input[type="date"]', "2026-12-31");
      element.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')[1].click();
    });
    const submit = async () => act(async () => element.querySelector("form")!.requestSubmit());
    await submit();
    expect(api.issue).not.toHaveBeenCalled();
    expect(element.textContent).toContain("Issue 1 bill for 2026-12");
    await submit();
    expect(api.issue).toHaveBeenCalledExactlyOnceWith("provider", {
      amount_minor: 25000, due_date: "2026-12-31", description: "Monthly fee", excluded: ["member-b"], zonity_id: "north", month: "2026-12", revision: "reviewed"
    });
    expect(element.textContent).toContain("Issued bills");
    await act(async () => root.render(<CustomerBills />));
    expect(element.textContent).toContain("Local Services · North Court");
    expect(element.textContent).toContain("Pay Local Services directly.");
  } finally {
    act(() => root.unmount());
    element.remove();
  }
});

it("refreshes a loaded bill page and follows the latest first-page cursor", async () => {
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  const element = document.createElement("div");
  document.body.append(element);
  const root = createRoot(element);
  const bill = { id: 3, month: "2026-12", due_date: "2026-12-31", description: "December bill", amount_minor: 25000, provider_name: "Local Services", zonity_name: "North Court" };
  const older = { ...bill, id: 2, description: "November bill" };
  const newest = { ...bill, id: 4, description: "January bill" };
  api.bills.mockImplementation(async (cursor?: number) => cursor
    ? { bills: [older], due_count: 2 }
    : { bills: [bill], next_cursor: bill.id, due_count: 2 });
  let client: ReturnType<typeof useResourceClient>;
  function History() {
    client = useResourceClient();
    return <CustomerBills />;
  }
  try {
    await act(async () => root.render(<ResourceBoundary><History /></ResourceBoundary>));
    await act(async () => [...element.querySelectorAll("button")].find(button => button.textContent === "More bills")!.click());
    expect(element.textContent).toContain("November bill");

    api.bills.mockImplementation(async (cursor?: number) => cursor
      ? { bills: [bill, { ...older, paid_at: "2026-12-20T00:00:00Z", payment_reference: "Receipt 123" }], due_count: 2 }
      : { bills: [newest], next_cursor: newest.id, due_count: 2 });
    await act(async () => { await client?.invalidate([["customer", "monthly-bills"]]); });
    expect(api.bills).toHaveBeenCalledWith(newest.id, expect.any(AbortSignal));
    expect(element.querySelectorAll("article")).toHaveLength(3);
    expect(element.textContent).toContain("December bill");
    expect(element.textContent).toContain("Receipt 123");
  } finally {
    act(() => root.unmount());
    element.remove();
  }
});
