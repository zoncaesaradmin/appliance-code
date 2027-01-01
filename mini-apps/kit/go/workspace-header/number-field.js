let nextFieldID = 0;

// Attach workspace step controls to a native number input. Keep its original
// validation step and advance by a whole unit when that step divides one unit.
export function appendNumberField(parent, title, input) {
  const field = document.createElement("div");
  field.className = "zon-number-field";
  input.id ||= `zon-number-field-${++nextFieldID}`;
  const label = document.createElement("label");
  label.htmlFor = input.id;
  label.textContent = title;
  const controls = document.createElement("div");
  controls.className = "zon-number-input";

  function adjust(direction) {
    if (input.matches(":disabled") || input.readOnly) return;
    const before = input.value;
    if (input.step === "any") {
      const min = input.min === "" ? -Infinity : Number(input.min);
      const max = input.max === "" ? Infinity : Number(input.max);
      const current = Number.isFinite(input.valueAsNumber) ? input.valueAsNumber : 0;
      const [mantissa, exponent = "0"] = input.value.toLowerCase().split("e");
      const decimals = Math.min(100, Math.max(0, (mantissa.split(".")[1]?.length ?? 0) - Number(exponent)));
      const next = Number((current + direction).toFixed(decimals));
      input.valueAsNumber = Math.min(max, Math.max(min, next));
    } else {
      const stepsPerUnit = 1 / Number(input.step || 1);
      const steps = Number.isSafeInteger(stepsPerUnit) && stepsPerUnit > 1 ? stepsPerUnit : 1;
      if (direction === 1) input.stepUp(steps);
      else input.stepDown(steps);
    }
    if (input.value !== before) {
      input.dispatchEvent(new Event("input", { bubbles: true }));
      input.dispatchEvent(new Event("change", { bubbles: true }));
    }
  }

  function stepButton(direction, description, symbol) {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = symbol;
    button.setAttribute("aria-label", `${description} ${title}`);
    button.onclick = () => adjust(direction);
    return button;
  }

  input.addEventListener("keydown", event => {
    if (!event.defaultPrevented && !event.altKey && !event.ctrlKey && !event.metaKey && !event.shiftKey &&
      (event.key === "ArrowUp" || event.key === "ArrowDown")) {
      event.preventDefault();
      adjust(event.key === "ArrowUp" ? 1 : -1);
    }
  });
  const decrease = stepButton(-1, "Decrease", "−");
  const increase = stepButton(1, "Increase", "+");
  function syncDisabled() {
    decrease.disabled = increase.disabled = input.disabled || input.readOnly;
  }
  new MutationObserver(syncDisabled).observe(input, { attributes: true, attributeFilter: ["disabled", "readonly"] });
  syncDisabled();
  controls.append(decrease, input, increase);
  field.append(label, controls);
  parent.append(field);
  return input;
}
