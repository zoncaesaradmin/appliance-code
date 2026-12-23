import { accessibility, capture, expect, noOverflow, test } from "./fixtures";

const savePath = "**/api/v1/geo/editor/rpc/save_zone";
const listPath = "**/api/v1/geo/zones?**";
const zoneID = "2ddd1784-e279-4767-a247-79ec8ad46454";

for (const viewport of [{ width: 320, height: 760 }, { width: 1440, height: 900 }]) {
  const touch = viewport.width === 320;
  test.describe(`Geo editor at ${viewport.width}px`, () => {
    test.use({ viewport, hasTouch: touch, isMobile: touch });

    test("draws, keeps the draft, saves, and reopens the boundary", async ({ page, arrange }) => {
      await arrange({ operator: true });
      await page.route("**/api/v1/auth/session", route => route.fulfill({ json: { permissions: ["geo.read", "geo.write"] } }));
      let saved: Record<string, unknown> | undefined;
      let failList = false;
      let writes = 0;
      await page.route(listPath, route => failList
        ? route.fulfill({ status: 503, body: "Zone data unavailable" })
        : route.fulfill({ json: saved ? [saved] : [] }));
      await page.route(savePath, async route => {
        expect(route.request().method()).toBe("POST");
        const body = route.request().postDataJSON();
        expect(body).toMatchObject({
          p_id: null, p_revision: null, p_name: "Field test zone", p_description: "Surveyed from the east",
          p_zone_type: "residential", p_access_scope: "operator", p_geometry: { type: "Polygon" }
        });
        const [ring] = body.p_geometry.coordinates;
        expect(ring).toHaveLength(4);
        expect(ring[0]).toEqual(ring.at(-1));
        expect(new Set(ring.slice(0, -1).map((point: number[]) => point.join(","))).size).toBe(3);
        if (++writes === 1) return route.fulfill({ status: 409, body: "Zone write temporarily unavailable" });
        saved = {
          id: zoneID, name: body.p_name, description: body.p_description, geometry: body.p_geometry,
          access_scope: body.p_access_scope, zone_type: body.p_zone_type, area_sq_m: 111, perimeter_m: 222, revision: 1
        };
        // A committed save stays confirmed when the following list read fails.
        failList = touch;
        return route.fulfill({ json: zoneID });
      });

      await page.goto("/geo");
      const zones = page.getByRole("complementary", { name: "Zones", exact: true });
      const zoneDetails = page.getByRole("complementary", { name: "Zone details" });
      const showZones = page.getByRole("button", { name: "Zones", exact: true });
      const showDetails = page.getByRole("button", { name: "Details", exact: true });
      const newZone = page.getByRole("button", { name: "New zone" });
      const finish = page.getByRole("button", { name: "Finish boundary" });
      await expect(newZone).toBeEnabled();
      await expect(zones).toBeHidden();
      await expect(zoneDetails).toBeHidden();
      await noOverflow(page);
      // Wait for the first rendered map frame before taking evidence.
      await expect(page.getByText("Offline coordinate map", { exact: false }).last()).toBeVisible();
      await capture(page, `geo-editor-map-${viewport.width}`);

      await showZones.click();
      await expect(zones.getByText("No saved microzones yet.")).toBeVisible();
      await expect(zones.getByRole("link", { name: "Snapshots" })).toHaveAttribute("href", "/geo/snapshots");
      await accessibility(page, "#zones-panel");
      await capture(page, `geo-editor-zones-${viewport.width}`);
      await page.keyboard.press("Escape");
      await expect(zones).toBeHidden();
      await expect(showZones).toBeFocused();

      await newZone.click();
      await expect(zoneDetails).toBeHidden();
      await expect(finish).toBeDisabled();
      const canvas = await page.locator(".maplibregl-canvas").boundingBox();
      expect(canvas).toBeTruthy();
      const place = (horizontal: number, vertical: number) => {
        const x = Math.round(canvas!.x + canvas!.width * horizontal);
        const y = Math.round(canvas!.y + canvas!.height * vertical);
        return touch ? page.touchscreen.tap(x, y) : page.mouse.click(x, y);
      };
      await place(.20, .30);
      await expect(page.locator("#draw-help")).toContainText("1 of 3");
      await place(.76, .32);
      await expect(finish).toBeDisabled();
      await place(.70, .55);
      await expect(finish).toBeEnabled();
      await page.getByRole("button", { name: "Undo" }).click();
      await expect(page.locator("#draw-help")).toContainText("2 of 3");
      await expect(finish).toBeDisabled();
      await place(.54, .60);
      await expect(finish).toBeEnabled();
      await capture(page, `geo-editor-drawing-${viewport.width}`);
      await finish.click();
      await expect(zoneDetails).toBeVisible();
      await expect(zones).toBeHidden();

      const name = zoneDetails.getByRole("textbox", { name: "Microzone name" });
      const save = zoneDetails.getByRole("button", { name: "Save microzone" });
      await name.fill("Field test zone");
      await zoneDetails.getByRole("textbox", { name: "Description" }).fill("Surveyed from the east");
      await zoneDetails.getByLabel("Access scope").selectOption("operator");
      await zoneDetails.getByRole("button", { name: "Close zone details" }).click();
      await expect(showDetails).toBeFocused();
      await expect(zoneDetails).toBeHidden();
      await showDetails.click();
      await expect(name).toHaveValue("Field test zone");
      await expect(save).toBeInViewport({ ratio: 1 });
      await noOverflow(page);
      await accessibility(page, "#details-panel");
      await capture(page, `geo-editor-details-${viewport.width}`);

      await save.click();
      await expect(zoneDetails.getByRole("status")).toHaveText("Zone write temporarily unavailable");
      await expect(name).toHaveValue("Field test zone");
      await save.click();
      await expect(zoneDetails.getByRole("status")).toContainText("Microzone created.");
      expect(writes).toBe(2);
      if (touch) {
        await expect(save).toBeDisabled();
        await showZones.click();
        await expect(zones.getByRole("status")).toContainText("Could not load zones");
        failList = false;
        await zones.getByRole("button", { name: "Refresh" }).click();
        await expect(zones.getByRole("button", { name: /Field test zone/ })).toBeVisible();
      } else {
        await expect(zoneDetails.getByRole("button", { name: "Update microzone" })).toBeEnabled();
      }

      await page.reload();
      await expect(zones).toBeHidden();
      await expect(zoneDetails).toBeHidden();
      await showZones.click();
      await zones.getByRole("button", { name: /Field test zone/ }).click();
      await expect(zones).toBeHidden();
      await expect(zoneDetails).toBeHidden();
      await showDetails.click();
      await expect(name).toHaveValue("Field test zone");
      await expect(zoneDetails.getByText("111 m² · 222 m perimeter")).toBeVisible();
      await expect(zoneDetails.getByRole("button", { name: "Update microzone" })).toBeEnabled();
    });
  });
}

test("opens a linked zone with Geo read permission and hides the write controls", async ({ page, arrange }) => {
  await arrange({ operator: true });
  await page.route("**/api/v1/auth/session", route => route.fulfill({ json: { permissions: ["geo.read"] } }));
  await page.route(listPath, route => route.fulfill({ json: [{
    id: zoneID, name: "Existing zone", geometry: { type: "Polygon", coordinates: [[[77.59, 12.97], [77.60, 12.97], [77.60, 12.98], [77.59, 12.97]]] },
    area_sq_m: 111, perimeter_m: 222, revision: 1
  }] }));
  await page.goto(`/geo?zone=${zoneID}`);
  await expect(page.getByRole("button", { name: "New zone" })).toBeHidden();
  const zoneDetails = page.getByRole("complementary", { name: "Zone details" });
  await expect(zoneDetails).toBeHidden();
  await page.getByRole("button", { name: "Details", exact: true }).click();
  await expect(zoneDetails.getByRole("textbox", { name: "Microzone name" })).toHaveValue("Existing zone");
  await expect(zoneDetails.getByRole("textbox", { name: "Microzone name" })).toBeDisabled();
  await expect(zoneDetails.getByRole("button", { name: "Edit vertices" })).toBeHidden();
  await expect(zoneDetails.getByRole("button", { name: "Update microzone" })).toBeHidden();
  await expect(zoneDetails.getByRole("button", { name: "Export GeoJSON" })).toBeEnabled();
});
