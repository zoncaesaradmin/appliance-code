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

export function createWorkspaceTile({ href, label, icon }) {
  if (typeof href !== "string" || !href.trim() || typeof label !== "string" || !label.trim()) {
    throw new TypeError("A workspace tile needs a destination and a short label");
  }
  if (!(icon instanceof SVGElement || icon instanceof HTMLImageElement)) {
    throw new TypeError("A workspace tile needs an SVG or image icon");
  }
  const link = element("a", "zon-workspace-tile");
  link.href = href;
  const art = element("span", "zon-workspace-tile__art");
  art.setAttribute("aria-hidden", "true");
  art.inert = true;
  art.append(icon.cloneNode(true));
  const caption = element("span", "zon-workspace-tile__label");
  caption.textContent = label.trim();
  link.append(art, caption);
  return link;
}

function previousEntryURL() {
  const navigation = window.navigation;
  return navigation?.entries()[(navigation.currentEntry?.index ?? 0) - 1]?.url;
}

// Resolve local launchers, with a normal link available on direct entry.
export function workspaceBackDestination(sources, fallback) {
  const previous = previousEntryURL() ?? document.referrer;
  if (!previous) return fallback;
  const url = new URL(previous);
  return url.origin === location.origin && Object.hasOwn(sources, url.pathname)
    ? { href: url.pathname + url.search + url.hash, label: sources[url.pathname] }
    : fallback;
}

export function createWorkspaceBack({ label, href, onBack }) {
  const control = element(href ? "a" : "button", "zon-workspace-back");
  if (href) {
    control.href = href;
    control.onclick = event => {
      if (control.ariaDisabled === "true") {
        event.preventDefault();
        return;
      }
      if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      if (previousEntryURL() === control.href) {
        event.preventDefault();
        history.back();
      }
    };
  } else {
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
  const heading = element("div", "zon-workspace-header__heading");
  let previous;
  if (title) {
    title.classList.add("zon-workspace-header__title");
    heading.append(title);
    inner.append(heading);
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

  function setPrevious(destination) {
    previous?.remove();
    previous = destination ? createWorkspaceBack(destination) : undefined;
    if (previous) heading.prepend(previous);
    return previous;
  }

  function setContext(role, name) {
    const label = Object.hasOwn(roleLabels, role) ? roleLabels[role] : "";
    roleLabel.textContent = name && label ? `${label} · ` : label;
    scopeName.textContent = name || "";
    context.hidden = !name && !label;
  }

  setBack(backHref);
  setContext();
  return { setBack, setContext, setPrevious };
}
