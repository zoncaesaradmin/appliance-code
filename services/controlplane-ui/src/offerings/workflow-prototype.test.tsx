import React, { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it } from "vitest";
import { Prototype } from "../__prototype__/prototype";

it("lets a customer choose a later provider, submit, and track the provider's confirmation", async () => {
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  const element = document.createElement("div"); document.body.append(element);
  const root = createRoot(element);
  const click = async (label: string) => {
    const button = Array.from(element.querySelectorAll("button")).find((node) => node.textContent?.includes(label));
    expect(button, `button ${label}`).toBeDefined();
    await act(async () => button!.click());
  };
  const fill = async (index: number, value: string) => {
    const input = element.querySelectorAll("input")[index];
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(input, value);
      input.dispatchEvent(new Event("input", { bubbles: true }));
    });
  };
  await act(async () => root.render(<Prototype />));
  await click("Water cans");
  expect(element.textContent).toContain("Spring Water");
  expect(element.textContent).toContain("Temporarily unavailable");
  expect(element.textContent).not.toContain("Lake Services");
  await click("Show more providers");
  await click("Choose Lake Services");
  await fill(0, "42 Lake Road"); await fill(1, "Tomorrow morning"); await fill(2, "2");
  await click("Review request");
  expect(element.textContent).toContain("Lake Services");
  expect(element.textContent).toContain("₹90");
  await click("Submit request");
  expect(element.textContent).toContain("DEMO-1");
  await act(async () => {
    const restored = new Promise<void>((resolve) => window.addEventListener("popstate", () => resolve(), { once: true }));
    window.history.back();
    await restored;
  });
  expect(element.textContent).toContain("Lake Services");
  expect(element.textContent).toContain("View submitted request");
  await click("View submitted request");
  expect(element.textContent).toContain("DEMO-1");
  await click("Provider view");
  await act(async () => { const select = element.querySelector("select")!; select.value = "lake"; select.dispatchEvent(new Event("change", { bubbles: true })); });
  expect(element.textContent).toContain("1 to review");
  const summary = (title: string) => {
    const card = Array.from(element.querySelectorAll("section.card")).find((row) => row.querySelector("h2")?.textContent === title);
    return Array.from(card?.querySelectorAll("dd") ?? [], (count) => count.textContent);
  };
  expect(summary("Water cans")).toEqual(["1", "1", "0"]);
  expect(summary("Laundry")).toEqual(["0", "0", "0"]);
  await click("View Water cans statistics");
  expect(element.textContent).toContain("Received this month");
  expect(element.textContent).toContain("By status");
  await click("View work"); await click("Open request"); await click("Confirm request");
  expect(element.textContent).toContain("Status: Confirmed");
  await click("Mark completed");
  expect(element.textContent).toContain("Status: Completed");
  await click("Dashboard");
  expect(summary("Water cans")).toEqual(["1", "0", "1"]);
  await click("Customer view"); await click("Activity");
  expect(element.textContent).toContain("DEMO-1 · Completed");
  expect(element.textContent).not.toContain("DEMO-2");
  await click("Open request");
  expect(element.textContent).toContain("42 Lake Road");
  expect(element.textContent).toContain("Status: Completed");
  await act(async () => root.unmount()); element.remove();
});

it("shows a distinct laundry pickup form and estimate", async () => {
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  const element = document.createElement("div"); document.body.append(element);
  const root = createRoot(element);
  const click = async (label: string) => {
    const button = Array.from(element.querySelectorAll("button")).find((node) => node.textContent?.includes(label));
    expect(button).toBeDefined(); await act(async () => button!.click());
  };
  await act(async () => root.render(<Prototype />));
  await click("Laundry"); await click("Choose Fresh Laundry");
  expect(element.textContent).toContain("Pickup address");
  expect(element.textContent).toContain("Pickup time");
  expect(element.textContent).not.toContain("Number of cans");
  await act(async () => root.unmount()); element.remove();
});
