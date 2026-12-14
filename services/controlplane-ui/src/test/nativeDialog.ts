import { afterAll, beforeAll } from "vitest";

// jsdom lacks the native modal methods. Browser tests cover the top layer and keyboard behavior.
export function stubNativeDialog() {
  let installed = false;
  beforeAll(() => {
    const prototype = HTMLDialogElement.prototype;
    if (typeof prototype.showModal === "function") return;
    Object.defineProperties(prototype, {
      showModal: { configurable: true, value(this: HTMLDialogElement) { this.open = true; } },
      close: { configurable: true, value(this: HTMLDialogElement) { this.open = false; } }
    });
    installed = true;
  });
  afterAll(() => {
    if (!installed) return;
    Reflect.deleteProperty(HTMLDialogElement.prototype, "showModal");
    Reflect.deleteProperty(HTMLDialogElement.prototype, "close");
  });
}
