import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { ApiError } from "../../platform/api/transport";
import { ProviderBilling } from "./ProviderBilling";

const api = vi.hoisted(() => ({ provider: vi.fn(), issue: vi.fn() }));
vi.mock("./api", () => ({ monthlyFee: api }));
vi.mock("../../workspaces/provider/ProviderContext", () => ({
  useProviderContext: () => ({ provider: { id: "provider-one", active: true } })
}));

it("keeps bill details and recipient edits but asks for a new review after the roster changes", async () => {
  const zonities = [{ id: "north", name: "North Court", active: true }];
  const first = { id: "member-one", phone_suffix: "0101", excluded: false };
  const second = { id: "member-two", phone_suffix: "0202", excluded: false };
  let recipients = [first, second];
  let revision = "original";
  api.provider.mockImplementation(async (_provider, zone) => ({
    zonities, bills: [], recipients: zone ? recipients : [], revision, can_issue: Boolean(zone), can_record: true
  }));
  api.issue.mockImplementationOnce(async () => {
    recipients = [first, second, { id: "member-three", phone_suffix: "0303", excluded: false }];
    revision = "updated";
    throw new ApiError(409, "Billing records changed");
  });

  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  function click(label: string) {
    const button = [...container.querySelectorAll("button")].find(item => item.textContent === label);
    expect(button).toBeDefined();
    button!.click();
  }
  function input(selector: string, value: string) {
    const field = container.querySelector<HTMLInputElement>(selector)!;
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(field, value);
    field.dispatchEvent(new Event("input", { bubbles: true }));
  }

  try {
    await act(async () => root.render(<ProviderBilling />));
    await act(async () => {
      const zone = container.querySelector("select")!;
      zone.value = "north";
      zone.dispatchEvent(new Event("change", { bubbles: true }));
    });
    await act(async () => {
      input('input[type="number"]', "120");
      const month = container.querySelector<HTMLInputElement>('input[type="month"]')!.value;
      input('input[type="date"]', month + "-20");
      container.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
    });
    await act(async () => click("Review bills"));
    expect(container.textContent).toContain("Issue 1 bill");
    await act(async () => click("Issue bills"));
    expect(api.issue).toHaveBeenCalledTimes(1);
    expect(container.querySelector<HTMLInputElement>('input[type="number"]')?.value).toBe("120");
    expect(container.textContent).toContain("Recipients · 2 of 3");
    expect([...container.querySelectorAll<HTMLInputElement>('input[type="checkbox"]')].map((input) => input.checked)).toEqual([false, true, true]);
    expect(container.textContent).toContain("Review bills");
    expect(container.textContent).not.toContain("Issue bills");
  } finally {
    act(() => root.unmount());
    container.remove();
  }
});

it("keeps the Zonity picker and draft usable after a failed period refresh", async () => {
  const zonities = [{ id: "north", name: "North Court", active: true }, { id: "south", name: "South Court", active: true }];
  const preview = {
    zonities, bills: [], can_issue: true, can_record: true, revision: "original",
    recipients: [{ id: "member-one", phone_suffix: "0101", excluded: false }]
  };
  api.provider.mockImplementation(async (_provider, zone) => {
    if (zone === "south") throw new ApiError(503, "Could not load South Court");
    return preview;
  });
  api.issue.mockImplementationOnce(async () => {
    api.provider.mockImplementationOnce(async () => { throw new ApiError(503, "Could not refresh the bill"); });
    throw new ApiError(503, "Could not issue the bill");
  });
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  async function select(zone: string) {
    await act(async () => {
      const field = container.querySelector("select")!;
      field.value = zone;
      field.dispatchEvent(new Event("change", { bubbles: true }));
    });
  }
  try {
    await act(async () => root.render(<ProviderBilling />));
    await select("south");
    expect(container.querySelector('[role="alert"]')?.textContent).toContain("South Court");
    expect([...container.querySelectorAll("option")].map(option => option.value)).toEqual(["", "north", "south"]);
    await select("north");
    await act(async () => {
      const month = container.querySelector<HTMLInputElement>('input[type="month"]')!.value;
      for (const [type, value] of [["number", "120"], ["date", month + "-20"]]) {
        const field = container.querySelector<HTMLInputElement>(`input[type="${type}"]`)!;
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(field, value);
        field.dispatchEvent(new Event("input", { bubbles: true }));
      }
      container.querySelector("form")!.requestSubmit();
    });
    await act(async () => container.querySelector("form")!.requestSubmit());
    expect(container.textContent).toContain("Could not refresh the bill");
    expect(container.querySelector<HTMLInputElement>('input[type="number"]')?.value).toBe("120");
    expect(container.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(true);
    await act(async () => [...container.querySelectorAll("button")].find(button => button.textContent === "Retry monthly bills")!.click());
    expect(container.querySelector<HTMLInputElement>('input[type="number"]')?.value).toBe("120");
    expect(container.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(false);
  } finally {
    act(() => root.unmount());
    container.remove();
  }
});
