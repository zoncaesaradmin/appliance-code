/** Cookie identities are opaque. Login/logout explicitly replace their UI scope. */
export function resetResourceSession(audience: "provider" | "customer", broadcast = true) {
  window.dispatchEvent(new CustomEvent("zon-resource-session", { detail: audience }));
  if (broadcast && typeof window.BroadcastChannel === "function") {
    const channel = new window.BroadcastChannel(`zon-resources:${audience}`);
    channel.postMessage({ resetSession: true });
    channel.close();
  }
}
