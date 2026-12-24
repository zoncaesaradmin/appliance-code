import { accessibility, capture, expect, noOverflow, test } from "./fixtures";

const reads = [
  { audience: "customer", path: "/app/activity", endpoint: "/api/offering/v1/purchases", label: "activity", empty: "No activity yet.", journey: "activity" },
  { audience: "provider", path: "/provider/work", endpoint: "/api/provider/v1/offering/work", label: "orders", empty: "No orders yet." },
  { audience: "operator", path: "/operator/users", endpoint: "/api/v1/operators", label: "operator users", empty: "No operator users yet.", journey: "users" }
] as const;

test.describe("Touch or accessibility activation during a background read", () => {
  test.use({ hasTouch: true });

  for (const entry of reads) {
    for (const moveAway of [false, true]) {
      test(`${entry.audience} keeps the correct focus after a resumed read (${moveAway ? "user moves away" : "retry activated"})`, async ({ page, arrange }) => {
        await arrange({ journey: entry.journey, failRead: true });
        const resumed = Promise.withResolvers<void>();
        let requests = 0;
        await page.route(url => url.pathname === entry.endpoint, async route => {
          if (route.request().method() === "GET" && ++requests === 2) await resumed.promise;
          await route.fallback();
        });

        const retry = page.getByRole("button", { name: `Retry ${entry.label}`, exact: true });
        const main = page.getByRole("main");
        const heading = main.getByRole("heading", { name: {
          customer: "Activity", provider: "Activity", operator: "Team members"
        }[entry.audience], exact: true });
        const skip = page.getByRole("link", { name: "Skip to main content" });
        const loaded = main.getByRole("status").filter({ hasText: `Loaded ${entry.label}.` });
        try {
          await page.setViewportSize({ width: 320, height: 760 });
          await page.goto(entry.path);
          await expect(retry).toBeEnabled();
          const originalTarget = await retry.boundingBox();

          // A touch can focus the WebView before the click reaches Retry.
          await page.evaluate(() => window.dispatchEvent(new Event("focus")));
          await expect(retry).toBeDisabled();
          expect(await retry.boundingBox()).toEqual(originalTarget);
          // Dispatch the touch on the retained aria-disabled button. Some browsers
          // still deliver this click when the gesture began before the read.
          await page.touchscreen.tap(...await retry.evaluate(node => {
            const box = node.getBoundingClientRect();
            return [box.x + box.width / 2, box.y + box.height / 2] as const;
          }));
          await expect(retry).toBeFocused();

          if (moveAway) await skip.focus();
          else await heading.evaluate((target, retryName) => {
            const button = Array.from(document.querySelectorAll("button")).find(item => item.textContent === retryName);
            target.addEventListener("focus", () => {
              target.dataset.retryConnectedAtFocus = String(button?.isConnected);
            }, { once: true });
          }, `Retry ${entry.label}`);

          resumed.resolve();
          await expect(loaded).toHaveText(`Loaded ${entry.label}.`);
          await expect(retry).toHaveCount(0);
          expect(requests).toBe(2);
          if (moveAway) await expect(skip).toBeFocused();
          else {
            await expect(heading).toHaveAttribute("data-retry-connected-at-focus", "true");
            await expect(heading).toBeFocused();
          }
        } finally {
          resumed.resolve();
        }
      });
    }
  }
});

for (const viewport of [{ width: 320, height: 760 }, { width: 1440, height: 900 }]) {
  const width = viewport.width;
  for (const entry of reads) {
    test(`${entry.audience} feedback distinguishes loading, failure and confirmed empty at ${width}px`, async ({ page, arrange }) => {
      await arrange({ journey: "journey" in entry ? entry.journey : undefined, failRead: true, empty: true });
      const first = Promise.withResolvers<void>();
      const second = Promise.withResolvers<void>();
      const third = Promise.withResolvers<void>();
      let requestCount = 0;
      await page.route(url => url.pathname === entry.endpoint, async route => {
        if (route.request().method() === "GET") {
          requestCount++;
          if (requestCount === 1) await first.promise;
          if (requestCount === 2) {
            await second.promise;
            return route.fulfill({ status: 503, json: { title: "Still temporarily unavailable" } });
          }
          if (requestCount === 3) await third.promise;
        }
        await route.fallback();
      });
      const pending = page.getByRole("status").filter({ hasText: `Loading ${entry.label}…` });
      const failure = page.getByRole("alert").filter({ hasText: `Could not load ${entry.label}.` });
      const empty = page.getByRole("status").filter({ hasText: entry.empty });
      const retry = page.getByRole("button", { name: `Retry ${entry.label}`, exact: true });
      try {
        await page.setViewportSize(viewport);
        await page.goto(entry.path);
        await expect(pending).toHaveClass(/workspace-feedback--pending/);
        const initialStatus = await pending.elementHandle();
        await expect(empty).toHaveCount(0);
        await capture(page, `${entry.audience}-loading-${width}`);
        first.resolve();

        await expect(failure).toHaveClass(/workspace-feedback--error/);
        await expect(retry).toHaveCSS("min-block-size", "44px");
        await expect(empty).toHaveCount(0);
        await noOverflow(page);
        await accessibility(page);
        await capture(page, `${entry.audience}-read-error-${width}`);
        if (process.env.UI_COMPARE && width === 320 && entry.audience === "customer") {
          await expect(page).toHaveScreenshot("customer-read-error-320.png");
        }
        // Native accessibility activation can send a click without focusing the control first.
        await retry.evaluate(button => button.click());
        await expect(pending).toBeVisible();
        expect(await pending.evaluate((node, initial) => node === initial, initialStatus)).toBe(true);
        await expect(retry).toBeDisabled();
        await expect(retry).toBeFocused();
        await page.keyboard.press("Enter");
        expect(requestCount).toBe(2);
        second.resolve();
        await expect(failure).toContainText("Still temporarily unavailable");
        expect(await failure.evaluate(node => Array.from(node.childNodes, child => child.textContent)))
          .toEqual([`Could not load ${entry.label}.`, " Still temporarily unavailable"]);
        await expect(retry).toBeFocused();
        await expect(retry).toBeEnabled();
        await page.keyboard.press("Enter");
        await expect(pending).toBeVisible();
        await expect(retry).toBeFocused();
        third.resolve();

        await expect(empty).toHaveClass(/workspace-feedback--empty/);
        expect(await empty.evaluate((node, initial) => node === initial, initialStatus)).toBe(true);
        await expect(failure).toHaveCount(0);
        await expect(retry).toHaveCount(0);
        await expect(page.locator("main :is(h1, h2, h3):focus")).toHaveCount(1);
        await noOverflow(page);
        await capture(page, `${entry.audience}-empty-${width}`);
        if (process.env.UI_COMPARE && width === 320 && entry.audience === "operator") {
          await expect(page).toHaveScreenshot("operator-empty-320.png");
        }
      } finally {
        first.resolve();
        second.resolve();
        third.resolve();
      }
    });
  }

  test(`customer feedback keeps the draft through a failed save and distinguishes refresh failure at ${width}px`, async ({ page, arrange }) => {
    await arrange({ journey: "activity", failUpdate: true, failRefresh: true });
    await page.setViewportSize(viewport);
    await page.goto("/app/activity");
    await page.locator("summary").filter({ hasText: "Laundry pickup" }).press("Enter");
    await page.getByRole("button", { name: "Give feedback" }).click();
    const comment = page.getByRole("textbox", { name: "Feedback (optional)" });
    await comment.fill("Pickup was straightforward.");
    const send = page.getByRole("button", { name: "Send feedback" });
    await send.click();
    await expect(page.getByRole("alert").filter({ hasText: "Temporarily unavailable" })).toHaveClass(/workspace-feedback--error/);
    await expect(comment).toHaveValue("Pickup was straightforward.");
    await send.click();
    const saved = page.getByRole("status").filter({ hasText: "Feedback saved." });
    await expect(saved).toHaveClass(/workspace-feedback--success/);
    const stale = page.getByRole("alert").filter({ hasText: "Could not refresh activity" });
    await expect(stale).toBeVisible();
    await expect(page.getByRole("alert")).toHaveCount(1);
    await stale.scrollIntoViewIfNeeded();
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `customer-saved-refresh-error-${width}`);
    await page.getByRole("button", { name: "Retry activity" }).click();
    await expect(page.getByRole("alert")).toHaveCount(0);
    await expect(saved).toHaveClass(/sr-only/);
    await expect(page.getByText("Feedback submitted", { exact: true })).toBeVisible();
    await expect(page.getByText("Pickup was straightforward.", { exact: true })).toBeVisible();
    await expect(comment).toHaveCount(0);
  });

  test(`provider work distinguishes a failed write from an updated order at ${width}px`, async ({ page, arrange }) => {
    await arrange({ failUpdate: true });
    await page.setViewportSize(viewport);
    await page.goto("/provider/work");
    const order = page.locator("summary").filter({ hasText: "Laundry pickup" });
    await order.press("Enter");
    const accept = page.getByRole("button", { name: "Accept", exact: true });
    await accept.click();
    const failure = page.getByRole("alert").filter({ hasText: /temporarily unavailable/i });
    await expect(failure).toHaveClass(/workspace-feedback--error/);
    await expect(order).toContainText("Submitted");
    await expect(accept).toBeEnabled();
    await accept.click();
    await expect(order).toContainText("Accepted");
    const saved = page.getByRole("status").filter({ hasText: "Status updated." });
    await expect(saved).toHaveClass(/workspace-feedback--success/);
    await expect(failure).toHaveCount(0);
    await expect(saved).toHaveClass(/sr-only/);
    await order.scrollIntoViewIfNeeded();
    await noOverflow(page);
    await accessibility(page);
    await capture(page, `provider-status-saved-${width}`);
    if (process.env.UI_COMPARE && width === 1440) await expect(page).toHaveScreenshot("provider-status-saved-1440.png");
  });
}
