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

// Supply role and name only after resolving the active scope from a platform read.
export function mountWorkspaceHeader(header, { backHref, backLabel = "Back to Dashboard" }) {
  const inner = element("div", "zon-workspace-header__inner");
  const logo = element("img", "zon-workspace-header__logo");
  const logoFile = window.location.pathname.startsWith("/provider/") ? "provider-logo-square.png" : "logo-circle.png";
  logo.src = new URL(logoFile, import.meta.url).href;
  logo.alt = "Zonity";
  logo.width = 40;
  logo.height = 40;
  const back = element("a", "zon-workspace-header__back");
  const context = element("div", "zon-workspace-header__context");
  const roleLabel = element("strong", "zon-workspace-header__role");
  const scopeName = element("span", "zon-workspace-header__scope");
  context.setAttribute("aria-live", "polite");
  context.append(roleLabel, scopeName);
  inner.append(logo, back, context);
  header.classList.add("zon-workspace-header");
  header.replaceChildren(inner);

  function setBack(href, label = backLabel) {
    back.href = href;
    back.textContent = label;
  }

  function setContext(role, name) {
    const label = Object.hasOwn(roleLabels, role) ? roleLabels[role] : "";
    roleLabel.textContent = name && label ? `${label} · ` : "";
    scopeName.textContent = name || "";
    context.hidden = !name;
  }

  setBack(backHref);
  setContext();
  return { setBack, setContext };
}
