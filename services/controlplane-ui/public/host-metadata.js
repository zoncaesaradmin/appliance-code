(() => {
  const hostname = window.location.hostname.toLowerCase();
  const hosts = window.ZON_WORKSPACE_HOSTS;
  const path = window.location.pathname || "/";
  // Explicit audience routes also work on LAN IPs and other audience hosts.
  if (/^\/(app|geo)(\/|$)/.test(path)) return;
  const matches = (configured, prefix) => hosts ? !!configured && hostname === configured.toLowerCase() : hostname.startsWith(prefix);
  const providerPath = /^\/provider(\/|$)/.test(path);
  const operatorPath = /^\/operator(\/|$)/.test(path);
  const hostAlias = ["/", "/home", "/console", "/console/login", "/login"].includes(path.replace(/\/$/, "") || "/");
  const providerHost = providerPath || (!operatorPath && hostAlias && matches(hosts?.provider, "provider."));
  const operatorHost = operatorPath || (!providerPath && hostAlias && matches(hosts?.operator, "operator."));
  if (!providerHost && !operatorHost) return;

  const title = providerHost ? "Zonited Provider" : "Zonited Operator";
  document.title = title;
  document.querySelector('meta[name="application-name"]')?.setAttribute("content", title);
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", providerHost ? "#D9B238" : "#7F1D3D");
  document.querySelector('meta[name="description"]')?.setAttribute(
    "content",
    providerHost
      ? "Zonited Provider — manage your local services and provider operations."
      : "Zonited Operator — coordinate providers, offerings, and local service coverage."
  );
  if (providerHost) {
    document.querySelector('link[rel="manifest"]')?.setAttribute("href", "/provider-manifest.webmanifest");
    document.querySelector('link[rel="icon"][sizes="16x16"]')?.setAttribute("href", "/zonited-provider-favicon-16.png");
    document.querySelector('link[rel="icon"][sizes="32x32"]')?.setAttribute("href", "/zonited-provider-favicon-32.png");
    document.querySelector('link[rel="apple-touch-icon"]')?.setAttribute("href", "/zonited-provider-apple-touch-icon.png");
  }
})();
