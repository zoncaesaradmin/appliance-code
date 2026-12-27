let nextFieldID = 0;

// Attach the workspace step controls to a native number input. Keep its
// original name, min/max, step, validation and standard form events.
export function appendNumberField(parent, title, input) {
  const field = document.createElement("div");
  field.className = "zon-number-field";
  input.id ||= `zon-number-field-${++nextFieldID}`;
  const label = document.createElement("label");
  label.htmlFor = input.id;
  label.textContent = title;
  const controls = document.createElement("div");
  controls.className = "zon-number-input";

  function stepButton(direction, description, symbol) {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = symbol;
    button.setAttribute("aria-label", `${description} ${title}`);
    button.onclick = () => {
      if (input.matches(":disabled") || input.readOnly) return;
      const before = input.value;
      if (input.step === "any") {
        const min = input.min === "" ? -Infinity : Number(input.min);
        const max = input.max === "" ? Infinity : Number(input.max);
        const current = Number.isFinite(input.valueAsNumber) ? input.valueAsNumber : 0;
        input.valueAsNumber = Math.min(max, Math.max(min, current + direction));
      } else if (direction === 1) input.stepUp();
      else input.stepDown();
      if (input.value !== before) {
        input.dispatchEvent(new Event("input", { bubbles: true }));
        input.dispatchEvent(new Event("change", { bubbles: true }));
      }
    };
    return button;
  }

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
