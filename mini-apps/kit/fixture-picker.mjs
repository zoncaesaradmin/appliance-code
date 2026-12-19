const endpoint = "/_zon/fixture-cases";

export async function mountFixturePicker(container, { onReset } = {}) {
  const response = await fetch(endpoint);
  if (!response.ok) throw new Error("Could not load fixture cases.");
  const { cases, selected } = await response.json();
  const form = document.createElement("form");
  const label = document.createElement("label");
  label.textContent = "Fixture case";
  const picker = document.createElement("select");
  for (const { id, label } of cases) picker.add(new Option(label, id));
  picker.value = selected;
  label.append(picker);

  const apply = document.createElement("button");
  apply.type = "submit";
  apply.textContent = "Apply case";
  apply.disabled = true;
  const actions = document.createElement("div");
  actions.className = "actions";
  actions.append(apply);

  const notice = document.createElement("div");
  notice.setAttribute("role", "alert");
  const controls = [picker, apply];
  function setBusy(busy) {
    for (const control of controls) control.disabled = busy;
    apply.disabled = busy || picker.value === selected;
  }

  async function refreshAfter(operation, errorMessage) {
    setBusy(true);
    notice.textContent = "";
    try {
      await operation();
      location.reload();
    } catch {
      setBusy(false);
      notice.textContent = errorMessage;
    }
  }

  picker.onchange = () => setBusy(false);
  form.onsubmit = event => {
    event.preventDefault();
    if (apply.disabled) return;
    return refreshAfter(async () => {
      const update = await fetch(`${endpoint}/${encodeURIComponent(picker.value)}`, { method: "POST" });
      if (!update.ok) throw new Error(`Fixture case request failed (${update.status})`);
    }, "Could not switch fixture case. Try again.");
  };

  if (onReset) {
    const reset = document.createElement("button");
    reset.type = "button";
    reset.className = "secondary";
    reset.textContent = "Reset fixture";
    reset.onclick = () => {
      if (confirm("Reset this app’s fixture data?")) {
        return refreshAfter(onReset, "Could not reset fixture data. Try again.");
      }
    };
    controls.push(reset);
    actions.append(reset);
  }

  form.append(label, actions, notice);
  container.replaceChildren(form);
  return selected;
}
