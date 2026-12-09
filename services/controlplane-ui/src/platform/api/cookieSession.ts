import { resetResourceSession } from "../resourceSession";

type Audience = "customer" | "provider";
type SessionError = new (status: number, message: string, code?: string) => Error;

/** One serializer per cookie audience. Never abort a cookie-changing fetch:
 * its response headers must settle before another write can replace the cookie.
 * Waiting work belongs to its original scope and is never replayed after reset.
 */
export function createCookieSession(audience: Audience, ErrorType: SessionError) {
  let generation = 0;
  let pending: Promise<void> | undefined;
  const invalidate = (event: Event) => {
    if ((event as CustomEvent<string>).detail === audience) generation++;
  };
  window.addEventListener("zon-resource-session", invalidate);
  window.addEventListener("zon-resource-expired", invalidate);

  function assertCurrent(expected: number) {
    if (expected !== generation) throw new ErrorType(401, "The sign-in session changed. Please try again.", "session_changed");
  }

  function run<T>(operation: () => Promise<T>, complete?: () => void, waitForLock = false): Promise<T> {
    const expected = generation;
    const execute = async () => {
      assertCurrent(expected);
      let value: T;
      try {
        value = await operation();
      } catch (error) {
        assertCurrent(expected);
        throw error;
      }
      assertCurrent(expected);
      complete?.();
      return value;
    };
    // Only credential-free logout waits across documents. Verify/session refuse
    // a busy lock; every local or browser-lock wait retains its original scope.
    const start = async (): Promise<T> => typeof navigator.locks?.request === "function"
      ? await navigator.locks.request(`zon-cookie-session:${audience}`, { ifAvailable: !waitForLock }, (lock) => {
        if (!lock) throw new ErrorType(409, "Sign-in is busy. Please try again.", "session_busy");
        return execute();
      })
      : execute();
    const result = pending ? pending.then(start) : start();
    const settled = result.then(() => undefined, () => undefined);
    pending = settled;
    void settled.then(() => { if (pending === settled) pending = undefined; });
    return result;
  }

  return {
    session<T>(operation: () => Promise<T>): Promise<T> { return run(operation); },
    verify(operation: () => Promise<void>): Promise<void> {
      return run(operation, () => resetResourceSession(audience));
    },
    logout(operation: () => Promise<void>): Promise<void> {
      resetResourceSession(audience);
      return run(operation, undefined, true);
    }
  };
}
