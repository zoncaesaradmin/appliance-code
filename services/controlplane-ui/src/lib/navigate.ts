export function navigate(path: string, replace = false): void {
  // Geo is a separate HTML entry point, so history-only navigation would
  // leave the console application mounted and its auth guard would redirect.
  if (requiresDocumentNavigation(path)) {
    if (replace) {
      window.location.replace(path);
    } else {
      window.location.assign(path);
    }
    return;
  }
  // Redirect effects and repeated tab selections must not create render loops
  // or duplicate history entries when the destination is already current.
  if (path === window.location.pathname + window.location.search + window.location.hash) return;
  if (replace) {
    window.history.replaceState({ workspacePrevious: window.history.state?.workspacePrevious }, "", path);
  } else {
    window.history.pushState({ workspacePrevious: window.location.href }, "", path);
  }
  window.dispatchEvent(new PopStateEvent("popstate"));
}

export function requiresDocumentNavigation(path: string): boolean {
  return /^\/(?:geo|(?:app|provider)\/mini-apps)(?:[/?#]|$)/.test(path);
}
