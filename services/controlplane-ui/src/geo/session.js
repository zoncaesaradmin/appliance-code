import { clearAuth } from "../auth.ts";
import { workspaceSignInPath } from "../lib/workspace.ts";

export function returnToGeoSignIn() {
  clearAuth();
  const { pathname, search, hash } = window.location;
  window.location.replace(workspaceSignInPath("/geo/login", pathname + search + hash));
}

export function redirectIfGeoSessionExpired(error) {
  if (error?.status !== 401) return false;
  returnToGeoSignIn();
  return true;
}
