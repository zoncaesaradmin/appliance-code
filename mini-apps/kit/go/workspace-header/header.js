const roleLabels = {
  admin: "Admin",
  staff: "Staff",
  "provider-admin": "Admin",
  "provider-operator": "Staff",
  "provider-viewer": "Viewer",
  resident: "Resident",
  non_resident: "Non-resident"
};

function element(tag, className) {
  const node = document.createElement(tag);
  node.className = className;
  return node;
}

export function createWorkspaceBack({ label, href, onBack }) {
  const control = element(href ? "a" : "button", "zon-workspace-back");
  if (href) control.href = href;
  else {
    control.type = "button";
    control.onclick = onBack;
  }
  control.setAttribute("aria-label", label);
  control.title = label;
  const icon = element("img", "zon-workspace-back__icon");
  icon.src = new URL("back.svg", import.meta.url).href;
  icon.alt = "";
  icon.width = 20;
  icon.height = 20;
  control.append(icon);
  return control;
}

// Supply context only after resolving the active scope from a platform read.
export function mountWorkspaceHeader(header, { backHref, backLabel = "Dashboard", title, actions }) {
  const inner = element("div", "zon-workspace-header__inner");
  const logo = element("img", "zon-workspace-header__logo");
  const logoFile = window.location.pathname.startsWith("/provider/") ? "provider-logo-square.png" : "logo-circle.png";
  logo.src = new URL(logoFile, import.meta.url).href;
  logo.alt = "";
  logo.width = 40;
  logo.height = 40;
  const back = element("a", "zon-workspace-header__back");
  const shortcut = element("span", "zon-workspace-header__shortcut");
  const icon = element("img", "zon-workspace-header__icon");
  icon.src = new URL("dashboard.svg", import.meta.url).href;
  icon.alt = "";
  icon.width = 20;
  icon.height = 20;
  const destination = document.createElement("span");
  shortcut.append(icon, destination);
  back.append(logo, shortcut);

  const context = element("div", "zon-workspace-header__context");
  const roleLabel = element("strong", "zon-workspace-header__role");
  const scopeName = element("span", "zon-workspace-header__scope");
  context.setAttribute("aria-live", "polite");
  context.append(roleLabel, scopeName);
  inner.append(back);
  if (title) {
    title.classList.add("zon-workspace-header__title");
    inner.append(title);
  }
  if (actions) {
    actions.classList.add("zon-workspace-header__actions");
    inner.append(actions);
  }
  inner.append(context);
  header.classList.add("zon-workspace-header");
  header.replaceChildren(inner);

  function setBack(href, label = backLabel) {
    back.href = href;
    destination.textContent = label;
  }

  function setContext(role, name) {
    const label = Object.hasOwn(roleLabels, role) ? roleLabels[role] : "";
    roleLabel.textContent = name && label ? `${label} · ` : label;
    scopeName.textContent = name || "";
    context.hidden = !name && !label;
  }

  setBack(backHref);
  setContext();
  return { setBack, setContext };
}
