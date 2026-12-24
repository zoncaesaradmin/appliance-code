import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ResourceBoundary } from "../platform/ResourceBoundary";
import { OperatorAdvertisementsPage } from "./OperatorAdvertisementsPage";

const api = vi.hoisted(() => ({
  listAdvertisements: vi.fn(), createAdvertisement: vi.fn(), updateAdvertisement: vi.fn(), deleteAdvertisement: vi.fn(),
  replaceAdvertisementImage: vi.fn(), advertisementImage: vi.fn(), listZonityAdvertisements: vi.fn(), replaceZonityAdvertisements: vi.fn(),
  listZonityAdministrators: vi.fn()
}));
vi.mock("../workspaces/operator/api", () => ({ operatorClient: api }));

const water = {
  id: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", title: "Water can delivery", href: "/app/offerings/water-can",
  enabled: true, sponsored: false, has_image: false, version: 1
};
const bills = {
  id: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", title: "Bills", href: "/app/offerings/bills",
  enabled: true, sponsored: false, has_image: false, version: 1
};

let element: HTMLDivElement;
let root: Root;
beforeEach(() => {
  vi.resetAllMocks();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
  api.listAdvertisements.mockResolvedValue({ advertisements: [water, bills] });
  api.listZonityAdministrators.mockResolvedValueOnce({
    zonities: [{ id: "north", name: "North Court", revision: "unassigned" }], next_offset: 25
  }).mockResolvedValueOnce({
    zonities: [{ id: "south", name: "South Court", revision: "unassigned" }]
  });
  api.listZonityAdvertisements.mockResolvedValue({
    geo_zone_id: "south", version: 1, advertisements: [
      { ...water, sort_order: 0, assigned: true },
      { ...bills, sort_order: 1, assigned: true }
    ]
  });
  api.replaceZonityAdvertisements.mockResolvedValue({ geo_zone_id: "south", version: 2, advertisements: [] });
  vi.stubGlobal("fetch", vi.fn());
});
afterEach(() => { act(() => root.unmount()); element.remove(); vi.unstubAllGlobals(); });

async function render() {
  await act(async () => root.render(<ResourceBoundary><OperatorAdvertisementsPage /></ResourceBoundary>));
}

it("pages through owned Zonities and saves a reordered list for the selected one", async () => {
  await render();
  expect(api.listZonityAdministrators).not.toHaveBeenCalled();
  expect(element.querySelector("form")).toBeNull();
  await act(async () => Array.from(element.querySelectorAll("button")).find(button => button.textContent === "Zonity placements")!.click());
  expect(api.listZonityAdministrators).toHaveBeenNthCalledWith(1, "", 0, expect.any(AbortSignal));
  expect(api.listZonityAdministrators).toHaveBeenCalledTimes(1);
  await act(async () => Array.from(element.querySelectorAll("button")).find(button => button.textContent === "More Zonities")!.click());
  expect(api.listZonityAdministrators).toHaveBeenNthCalledWith(2, "", 25);
  const picker = element.querySelector("select")!;
  expect(Array.from(picker.options, option => option.label)).toEqual(["Choose a Zonity", "North Court", "South Court"]);
  await act(async () => {
    picker.value = "south";
    picker.dispatchEvent(new Event("change", { bubbles: true }));
  });
  expect(api.listZonityAdvertisements).toHaveBeenCalledExactlyOnceWith("south", expect.any(AbortSignal));
  const moveDown = element.querySelector<HTMLButtonElement>('button[aria-label="Move down Water can delivery"]')!;
  await act(async () => moveDown.click());
  await act(async () => Array.from(element.querySelectorAll("button")).find(button => button.textContent === "Save Zonity list")!.click());
  expect(api.replaceZonityAdvertisements).toHaveBeenCalledWith("south", {
    version: 1,
    advertisements: [{ id: bills.id, enabled: true }, { id: water.id, enabled: true }]
  });
});
