import AxeBuilder from "@axe-core/playwright";
import { expect, test as base, type Locator, type Page } from "@playwright/test";
import type { MenuItem, MenuProductUpdate, Order } from "../../src/workspaces/commerce/api";
import { operatorFixtures, type OperatorJourney } from "./operator-fixtures";
import { operatorProviderFixtures } from "./operator-provider-fixtures";
import { operatorUsersFixtures } from "./operator-users-fixtures";
import { operatorOutreachFixture, outreachEndpoint } from "./operator-outreach-fixtures";
import { operatorAdvertisementsFixtures } from "./operator-advertisements-fixtures";

export const locality = "Greenwood Residency";
export const longLocality = "Greenwood Residency Phase Two, East Courtyard Apartments";
export const business = "Greenwood Laundry";
const secondBusiness = "East Courtyard Kitchen";
const laundry = { offering_slug: "laundry", name: "Laundry pickup", provider_id: "laundry-shop", provider_name: business };
const meals = { offering_slug: "meals", name: "Home-style meals", provider_id: "meal-shop", provider_name: secondBusiness };
const item: MenuItem = {
  provider_id: laundry.provider_id, offering_slug: laundry.offering_slug,
  id: "laundry-item", product_id: "wash-and-fold", name: "Wash and fold",
  description: "Pickup from your doorstep", variant: "1 kg", price_minor: 7900,
  currency: "INR", published: true, version: 1
};
const firstOrder: Order = {
  id: "laundry-order", purchase_id: "LAUN-104", provider_id: laundry.provider_id, provider_name: business,
  geo_zone_id: "greenwood", offering_slug: "laundry", offering_name: "Laundry pickup",
  status: "submitted", fulfillment_details: "Collect from the reception desk.",
  currency: "INR", total_minor: 7900, created_at: "2026-12-10T05:30:00Z",
  lines: [{ line_number: 1, offering_name: "Wash and fold", quantity: 1, line_total_minor: 7900 }]
};
const secondOrder: Order = {
  ...firstOrder, id: "meal-order", purchase_id: "MEAL-105", provider_id: meals.provider_id, provider_name: secondBusiness,
  geo_zone_id: "east", offering_slug: "meals", offering_name: "Home-style meals"
};
const businesses = [
  { id: laundry.provider_id, name: business, active: true, provider_type: "external" },
  { id: meals.provider_id, name: secondBusiness, active: true, provider_type: "external" }
];

type Scenario = {
  journey?: "activity" | "checkout" | "menus" | "coverage" | "providers" | "users" | "outreach" | "advertisements" | OperatorJourney;
  longName?: boolean;
  multipleZones?: boolean;
  activeOrder?: boolean;
  pagedActivity?: "later-match" | "other-locality" | "all-completed";
  empty?: boolean;
  failRead?: boolean;
  failRefresh?: boolean;
  feedbackAlreadySubmitted?: boolean;
  menuConflict?: boolean;
  multipleBusinesses?: boolean;
  failUpdate?: boolean;
  retryCheckout?: boolean;
  waterCanCart?: boolean;
  businessTimeZone?: string;
  readOnly?: boolean;
  operator?: boolean;
  fullOperatorNavigation?: boolean;
};

export const test = base.extend<{ arrange: (scenario?: Scenario) => Promise<void> }>({
  arrange: async ({ page, baseURL }, use) => {
    const unexpected: string[] = [];
    const pageErrors: string[] = [];
    page.on("pageerror", error => pageErrors.push(error.message));
    await use(async (scenario = {}) => {
      let failRead = !!scenario.failRead;
      let failUpdate = !!scenario.failUpdate;
      let orderStatus = firstOrder.status;
      const { journey } = scenario;
      let activity = journey === "activity" ? (scenario.empty ? [] : [{ ...firstOrder, status: "fulfilled" }])
        : scenario.activeOrder ? [{ ...firstOrder, status: "accepted" }] : [];
      let failActivityContinuation = !!scenario.pagedActivity && !!scenario.failRefresh;
      let quantity = journey === "checkout" ? 1 : 0;
      let cartVersion = 1;
      const cartItem = scenario.waterCanCart ? {
        ...item, provider_id: "water-supply", offering_slug: "water-can",
        id: "water-can-item", product_id: "water-can", name: "Drinking water can",
        description: "", variant: "25 Litre", price_minor: 4800,
        base_price_minor: 4000, customer_adjustment_minor: 800
      } : item;
      const cartProvider = scenario.waterCanCart ? "Greenwood Waters" : business;
      let price = cartItem.price_minor;
      let menuItems = scenario.empty ? [] : [item];
      let enabled = false;
      let failCoverageRefresh = journey === "coverage" && !!scenario.failRefresh;
      const quote = () => `cart-quote-${cartVersion}`;
      const search = { latitude: 12.97, longitude: 77.59, radius_km: 10 };
      const menuOffering = {
        slug: laundry.offering_slug, name: laundry.name, menu_enabled: true, enabled: true,
        authorized_actions: [], participation: { status: "approved", enabled: true }
      };
      const origin = new URL(baseURL!).origin;
      const operator = journey === "providers" ? operatorProviderFixtures(failRead, failUpdate)
        : journey === "requests" || journey === "catalog" || journey === "overview"
          ? operatorFixtures(journey, failRead, failUpdate, scenario.empty) : undefined;
      const operatorUsers = journey === "users" ? operatorUsersFixtures(scenario) : undefined;
      const outreach = journey === "outreach" ? operatorOutreachFixture(failUpdate) : undefined;
      const advertisements = journey === "advertisements" ? operatorAdvertisementsFixtures() : undefined;
      if (scenario.operator || operator || operatorUsers || outreach || advertisements) {
        // A synthetic session is scoped to this fixture origin.
        await page.addInitScript(expectedOrigin => {
          if (location.origin === expectedOrigin) sessionStorage.setItem("appliance.controlplane-ui.auth", JSON.stringify({
            accessToken: "browser-test", refreshToken: "browser-test", accessExpiresAt: "2099-01-01T00:00:00Z"
          }));
        }, origin);
      }
      await page.route("**/*", async route => {
        const request = route.request();
        const url = new URL(request.url());
        if (url.origin !== origin) {
          unexpected.push(`External request: ${url.origin}`);
          return route.abort();
        }
        const path = url.pathname;
        const method = request.method();
        if (operatorUsers && path === "/api/v1/operators" && (method === "GET" || method === "POST")) return operatorUsers(route);
        if (outreach && path === outreachEndpoint && method === "POST") return outreach(route);
        if (!path.startsWith("/api/") && path !== "/version" && !path.startsWith("/health/")) return route.continue();
        if (operator && path.startsWith("/api/v1/operator/")) {
          const handled = await operator(route, url);
          if (handled) return;
        }
        if (advertisements && path.startsWith("/api/v1/operator/")) {
          const handled = await advertisements(route, url);
          if (handled) return;
        }
        const reply = (json: unknown, status = 200) => route.fulfill({ status, json });
        const unavailable = () => reply({ title: "Temporarily unavailable", status: 503 }, 503);
        if (method === "GET") {
          switch (path) {
            case "/api/v1/setup/status": return reply({ initialized: true });
            case "/api/v1/capabilities": return reply({ profile: "application-core", capabilities: [] });
            case "/version":
            case "/api/v1/version": return reply({ version: "0.1.0-test" });
            case "/health/ready": return reply({ status: "ok" });
            case "/api/app/v1/auth/session":
            case "/api/provider/v1/auth/session": return reply({ authenticated: true });
            case "/api/app/v1/onboarding/memberships":
              return reply({ memberships: [
                { zone_id: "greenwood", operator_account_id: "test-operator", membership_type: "resident", name: scenario.longName ? longLocality : locality },
                ...(scenario.multipleZones ? [{ zone_id: "east", operator_account_id: "test-operator", membership_type: "non_resident", name: "East Courtyard" }] : [])
              ] });
            case "/api/offering/v1/cart":
              if (journey === "checkout" && failRead) { failRead = false; return unavailable(); }
              return reply({
                version: cartVersion,
                lines: quantity ? [{ ...cartItem, price_minor: price, quantity, available: true }] : [],
                groups: quantity ? [{ provider_id: cartItem.provider_id, provider_name: cartProvider,
                  currency: cartItem.currency, total_minor: price * quantity, quote: quote(), available: true }] : []
              });
            case "/api/offering/v1/advertisements": {
              const zone = url.searchParams.get("geo_zone_id") || "greenwood";
              return reply({ geo_zone_id: zone, advertisements: [
                { id: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", title: "Water can delivery", href: `/app/offerings/water-can?zone_id=${zone}`, sponsored: false, image_url: `/api/offering/v1/advertisements/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/image?geo_zone_id=${zone}` },
                { id: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", title: "Bills", href: `/app/offerings/bills?zone_id=${zone}`, sponsored: false, image_url: `/api/offering/v1/advertisements/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb/image?geo_zone_id=${zone}` },
                { id: "cccccccccccccccccccccccccccccccc", title: "Common fund", href: `/app/offerings/common-fund?zone_id=${zone}`, sponsored: false, image_url: `/api/offering/v1/advertisements/cccccccccccccccccccccccccccccccc/image?geo_zone_id=${zone}` },
                { id: "dddddddddddddddddddddddddddddddd", title: "See nearby services", href: `/app/offerings?zone_id=${zone}`, sponsored: false, image_url: `/api/offering/v1/advertisements/dddddddddddddddddddddddddddddddd/image?geo_zone_id=${zone}` }
              ] });
            }
            case "/api/offering/v1/menus": {
              const slug = url.searchParams.get("offering_slug");
              const zone = url.searchParams.get("geo_zone_id");
              if (failRead && !slug) { failRead = false; return unavailable(); }
              const menus = scenario.empty ? [] : zone === "greenwood" ? [laundry, meals] : zone === "east" ? [meals] : [];
              return reply({
                menus: slug ? menus.filter(menu => menu.offering_slug === slug) : menus,
                items: zone === "greenwood" && slug === "laundry" ? [item] : []
              });
            }
            case "/api/offering/v1/purchases": {
              if (scenario.pagedActivity) {
                const cursor = url.searchParams.get("cursor");
                if (!cursor) {
                  const inProgress = scenario.pagedActivity === "later-match" ? 2 : scenario.pagedActivity === "other-locality" ? 1 : 0;
                  return reply({ orders: [{ ...secondOrder, status: inProgress ? "submitted" : "fulfilled" }],
                    next_cursor: "older-receipts", summary: { total: 4, in_progress: inProgress, completed: 4 - inProgress } });
                }
                if (scenario.pagedActivity === "other-locality" && cursor === "older-receipts") {
                  return reply({ orders: [{ ...firstOrder, status: "fulfilled" }] });
                }
                if (scenario.pagedActivity === "later-match" && cursor === "older-receipts") {
                  if (failActivityContinuation) { failActivityContinuation = false; return unavailable(); }
                  return reply({ orders: [{ ...firstOrder, id: "completed-order", status: "fulfilled" }], next_cursor: "oldest-active-receipt" });
                }
                if (scenario.pagedActivity === "later-match" && cursor === "oldest-active-receipt") {
                  return reply({ orders: [{ ...firstOrder, status: "accepted" }], next_cursor: "older-completed-receipt" });
                }
                break;
              }
              if (journey === "activity" && failRead) { failRead = false; return unavailable(); }
              return reply({ orders: activity, summary: {
                total: activity.length, in_progress: activity.filter(order => order.status !== "fulfilled").length,
                completed: activity.filter(order => order.status === "fulfilled").length
              } });
            }
            case "/api/provider/v1/provider/me": {
              const choices = scenario.multipleBusinesses ? businesses : businesses.slice(0, 1);
              const providers = journey === "coverage" ? choices.map(choice => ({ ...choice, settings: {
                zonities: { search },
                ...(scenario.businessTimeZone && { business: { time_zone: scenario.businessTimeZone } })
              } })) : choices;
              const provider = url.searchParams.get("provider_id") || (providers.length === 1 ? providers[0].id : "");
              const role = scenario.readOnly || provider === meals.provider_id ? "provider-viewer" : "provider-admin";
              return reply({ user_id: "fixture-staff", providers, ...(provider ? { selected_provider_id: provider, role } : {}) });
            }
            case "/api/provider/v1/offering/operator-offerings":
              return reply({ offerings: journey === "menus" || journey === "coverage" ? [menuOffering] : [] });
            case "/api/provider/v1/offering/menu-items":
              if (journey !== "menus") break;
              if (failRead) { failRead = false; return unavailable(); }
              return reply({ items: menuItems });
            case "/api/provider/v1/offering/menu-zonities":
              if (journey !== "coverage") break;
              return reply({ zonities: [{ id: "greenwood", name: locality, distance_km: 1.2 }], total: 1, radius_km: search.radius_km });
            case "/api/provider/v1/offering/zonity-coverage":
              if (journey !== "coverage") break;
              if (failRead) { failRead = false; return unavailable(); }
              return reply({
                enabled: [...(enabled ? [{ zonity_id: "greenwood", offering_slug: "laundry" }] : []),
                  { zonity_id: "west", offering_slug: "laundry" }],
                outside_range: [{ id: "west", name: "West Garden Apartments", distance_km: 14 }]
              });
            case "/api/provider/v1/offering/work": {
              if (failRead) { failRead = false; return unavailable(); }
              const provider = url.searchParams.get("provider_id");
              const status = url.searchParams.get("status");
              const offering = url.searchParams.get("offering_slug");
              const orders = provider === laundry.provider_id ? [{ ...firstOrder, status: orderStatus }]
                : provider === meals.provider_id ? [secondOrder] : [];
              return reply({ orders: scenario.empty ? [] : orders.filter(order =>
                (!status || order.status === status || (status === "open" && ["submitted", "acknowledged", "accepted"].includes(order.status))) &&
                (!offering || order.offering_slug === offering)) });
            }
            case "/api/v1/auth/session":
              return reply({
                operatorUserId: "fixture-operator", username: "fixture-operator", domain: "local", authMethod: "password",
                ...(scenario.fullOperatorNavigation ? { displayName: "Greenwood Service Network Coordinator" } : {}),
                permissions: ["providers.manage", ...(operatorUsers || scenario.fullOperatorNavigation ? ["operators.read"] : []),
                  ...(operatorUsers && !scenario.readOnly ? ["operators.create"] : []),
                  ...((outreach && !scenario.readOnly) || scenario.fullOperatorNavigation ? ["outreach.send"] : [])]
              });
            case "/api/v1/operator/offerings":
              return reply({ offerings: [{ slug: "laundry", name: "Laundry pickup", description: "Laundry services", provider_type: "external", enabled: true, runnable: false, version: 1, updated_at: firstOrder.created_at, authorized_actions: ["set_availability"] }] });
            case "/api/v1/operator/providers":
              return reply({ providers: businesses });
            case "/api/v1/operator/offering-access-requests":
              return reply({ requests: [] });
          }
        }
        if (journey === "activity" && method === "PATCH" && path === "/api/offering/v1/purchases") {
          const { order_id, ...feedback } = request.postDataJSON();
          if (order_id === firstOrder.id) {
            if (failUpdate) { failUpdate = false; return unavailable(); }
            if (scenario.feedbackAlreadySubmitted) {
              activity = activity.map(order => order.id === order_id ? {
                ...order, feedback: { rating: 4, not_served: false, comment: "Feedback from the other tab." }
              } : order);
              return route.fulfill({ status: 409, contentType: "application/problem+json", json: {
                code: "feedback_already_submitted", detail: "Feedback has already been submitted for this order."
              } });
            }
            activity = activity.map(order => order.id === order_id ? { ...order, feedback } : order);
            if (scenario.failRefresh) failRead = true;
            return route.fulfill({ status: 204 });
          }
        }
        if (journey === "checkout" && method === "PUT" && path === "/api/offering/v1/cart") {
          const body = request.postDataJSON();
          if (body.geo_zone_id === "greenwood" && body.item_id === cartItem.id && body.version === cartVersion) {
            quantity = body.quantity;
            cartVersion++;
            return route.fulfill({ status: 204 });
          }
        }
        if (journey === "checkout" && method === "POST" && path === "/api/offering/v1/purchases") {
          const body = request.postDataJSON();
          if (quantity > 0 && body.geo_zone_id === "greenwood" && body.provider_id === cartItem.provider_id &&
              body.quote === quote() && request.headers()["idempotency-key"]) {
            if (failUpdate) {
              failUpdate = false;
              if (scenario.retryCheckout) return unavailable();
              price += 1000;
              cartVersion++;
              return reply({ title: "Quote changed", status: 409 }, 409);
            }
            const total = price * quantity;
            activity = [{ ...firstOrder, provider_id: cartItem.provider_id, provider_name: cartProvider,
              offering_slug: cartItem.offering_slug, offering_name: scenario.waterCanCart ? "Water Can" : firstOrder.offering_name,
              total_minor: total, fulfillment_details: body.fulfillment_details,
              lines: [{ ...firstOrder.lines[0], offering_name: cartItem.name, quantity, line_total_minor: total }] }];
            quantity = 0;
            cartVersion++;
            return reply({ id: firstOrder.purchase_id }, 201);
          }
        }
        if (journey === "menus" && method === "POST" && path === "/api/provider/v1/offering/menu-products") {
          const body: MenuProductUpdate = request.postDataJSON();
          if (!scenario.readOnly && body.provider_id === laundry.provider_id && body.offering_slug === laundry.offering_slug) {
            if (failUpdate) {
              failUpdate = false;
              if (scenario.menuConflict) {
                menuItems = menuItems.map(row => ({ ...row, name: `${row.name} updated`, version: row.version + 1 }));
                return reply({ title: "Menu item changed", status: 409 }, 409);
              }
              if (scenario.failRefresh) failRead = true;
              return unavailable();
            }
            const productID = body.product_id ?? "added-item";
            const items = body.variants.map((variant, index) => ({
              ...item, id: variant.id ?? `added-variant-${index}`, product_id: productID, name: body.name,
              description: body.description ?? "", variant: variant.name, currency: variant.currency,
              price_minor: variant.price_minor, version: (variant.version ?? 0) + 1,
              published: menuItems.find(row => row.id === variant.id)?.published ?? false
            }));
            menuItems = [...menuItems.filter(row => row.product_id !== productID), ...items];
            return reply({ items });
          }
        }
        if (journey === "menus" && method === "DELETE" && path === "/api/provider/v1/offering/menu-products") {
          const body = request.postDataJSON();
          if (!scenario.readOnly && body.provider_id === laundry.provider_id && body.offering_slug === laundry.offering_slug && body.product_id === item.product_id) {
            if (failUpdate) { failUpdate = false; return unavailable(); }
            menuItems = menuItems.filter(row => row.product_id !== body.product_id);
            return route.fulfill({ status: 204 });
          }
        }
        if (journey === "coverage" && method === "PUT" && path === "/api/provider/v1/offering/zonity-coverage") {
          const body = request.postDataJSON();
          if (!scenario.readOnly && body.provider_id === laundry.provider_id && body.zonity_id === "greenwood" &&
              body.offering_slug === laundry.offering_slug && typeof body.enabled === "boolean") {
            if (failUpdate) { failUpdate = false; return unavailable(); }
            enabled = body.enabled;
            if (failCoverageRefresh) {
              failCoverageRefresh = false;
              failRead = true;
            }
            return route.fulfill({ status: 204 });
          }
        }
        if (method === "PATCH" && path === "/api/provider/v1/offering/work") {
          const body = request.postDataJSON();
          if (scenario.readOnly || body.provider_id !== laundry.provider_id || body.order_id !== firstOrder.id) {
            unexpected.push("Unexpected work mutation scope");
            return reply({ title: "Forbidden", status: 403 }, 403);
          }
          if (failUpdate) { failUpdate = false; return unavailable(); }
          if (body.status !== orderStatus) return reply({ title: "Order changed", status: 409 }, 409);
          orderStatus = body.next_status;
          return route.fulfill({ status: 204 });
        }
        if (method === "GET" && path.startsWith("/api/offering/v1/advertisements/") && path.endsWith("/image")) {
          return route.fulfill({ status: 200, contentType: "image/jpeg", body: Buffer.from("/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAP//////////////////////////////////////////////////////////////////////////////////////wgALCAABAAEBAREA/8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABPxA=", "base64") });
        }
        unexpected.push(`${method} ${path}`);
        return reply({ title: "Missing browser fixture", status: 501 }, 501);
      });
    });
    expect(unexpected, "All API calls must be handled by local fixtures").toEqual([]);
    expect(pageErrors, "No uncaught browser errors").toEqual([]);
  }
});

export async function capture(page: Page, name: string, { fullPage = false } = {}) {
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
  const path = test.info().outputPath(`${name}.png`);
  await page.screenshot({ path, fullPage, animations: "disabled", caret: "hide" });
  await test.info().attach(name, { path, contentType: "image/png" });
}

export async function expectIconControl(control: Locator, label: string) {
  await expect(control).toHaveAccessibleName(label);
  await expect(control).toHaveCSS("inline-size", "44px");
  await expect(control).toHaveCSS("block-size", "44px");
  const icon = control.locator(":scope > svg");
  await expect(icon).toHaveAttribute("aria-hidden", "true");
  await expect(icon).toHaveCSS("inline-size", "20px");
  await expect(icon).toHaveCSS("block-size", "20px");
  const target = (await control.boundingBox())!;
  const glyph = (await icon.boundingBox())!;
  expect(glyph.x + glyph.width / 2).toBeCloseTo(target.x + target.width / 2, 0);
  expect(glyph.y + glyph.height / 2).toBeCloseTo(target.y + target.height / 2, 0);
}

export async function noOverflow(page: Page) {
  await expect.poll(() => page.evaluate(() =>
    document.documentElement.scrollWidth - document.documentElement.clientWidth
  )).toBeLessThanOrEqual(1);
}

export async function accessibility(page: Page, scope?: string) {
  const builder = new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]);
  if (scope) builder.include(scope);
  const result = await builder.analyze();
  expect(result.violations, JSON.stringify(result.violations.map(issue => ({
    id: issue.id, nodes: issue.nodes.map(node => node.target)
  })))).toEqual([]);
}

export { expect };
