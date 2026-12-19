import { createCookieRequest } from "../platform/api/cookieRequest";
import { createCookieSession } from "../platform/api/cookieSession";

export interface ProviderSessionStatus {
  authenticated: boolean;
  work_type?: "" | "office" | "service-provider";
}

const providerMessages = new Set([
  "Enter a valid mobile number with country code.",
  "Too many attempts. Try again later.",
  "Could not send a code. Try again.",
  "The code is invalid or expired.",
  "Could not verify the code. Try again.",
  "Sign-in is unavailable.",
  "Provider access is not available for this session."
]);

export class ProviderAuthError extends Error {
  readonly status: number;

  constructor(status: number, message: string, public readonly code?: string, public readonly requestId?: string) {
    super(message);
    this.name = "ProviderAuthError";
    this.status = status;
  }
}

export function presentedProviderAuthError(reason: unknown, fallback: string): string {
  return reason instanceof ProviderAuthError ? reason.message : fallback;
}

const request = createCookieRequest(ProviderAuthError, providerMessages);
const cookieSession = createCookieSession("provider", ProviderAuthError);

export const providerAuth = {
  session(): Promise<ProviderSessionStatus> {
    return cookieSession.session(() => request<ProviderSessionStatus>("/api/provider/v1/auth/session", "Sign-in is unavailable."));
  },
  challenge(phone: string): Promise<{ challenge_id: string }> {
    return request<{ challenge_id: string }>("/api/provider/v1/auth/otp/challenges", "Could not send a code. Try again.", {
      method: "POST",
      headers: { Origin: window.location.origin },
      body: JSON.stringify({ phone })
    });
  },
  verify(challengeID: string, code: string): Promise<void> {
    return cookieSession.verify(() => request<void>("/api/provider/v1/auth/otp/verify", "Could not verify the code. Try again.", {
      method: "POST",
      headers: { Origin: window.location.origin },
      body: JSON.stringify({ challenge_id: challengeID, code })
    }));
  },
  logout(): Promise<void> {
    return cookieSession.logout(() => request<void>("/api/provider/v1/auth/logout", "Could not sign out. Try again.", {
      method: "POST",
      headers: { Origin: window.location.origin },
      body: "{}"
    }));
  }
};
