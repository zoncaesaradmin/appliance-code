(() => {
  const hostname = window.location.hostname.toLowerCase();
  const providerHost = hostname === "provider.zonited.com" || hostname.startsWith("provider.");
  const operatorHost = hostname === "operator.zonited.com" || hostname.startsWith("operator.");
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
