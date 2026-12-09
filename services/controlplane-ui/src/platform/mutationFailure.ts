import { ApiError } from "./api/transport";
import type { ResourceClient } from "./resources";

/** Reconcile uncertain writes, never replay them. HTTP rejection statuses stay
 * distinct from lost acknowledgements (network, unreadable response or 5xx). */
export async function reconcileMutationFailure(reason: unknown, scope: ResourceClient | undefined, reconcile?: () => unknown): Promise<void> {
  if (scope && !scope.current()) return;
  if (reason instanceof ApiError) {
    if (reason.status === 401) {
      scope?.expire();
      return;
    }
    if (![0, 403, 409].includes(reason.status) && !(reason.status >= 500 && reason.status < 600)) return;
  }
  try { await reconcile?.(); } catch { /* Keep the original mutation failure. */ }
}
