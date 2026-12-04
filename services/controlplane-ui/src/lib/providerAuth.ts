export interface ProviderSessionStatus {
  authenticated: boolean;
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

  constructor(status: number, message: string) {
    super(message);
    this.name = "ProviderAuthError";
    this.status = status;
  }
}

export function presentedProviderAuthError(reason: unknown, fallback: string): string {
  return reason instanceof ProviderAuthError ? reason.message : fallback;
}

async function request<T>(path: string, fallback: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set("Accept", "application/json");
  if (init.body) headers.set("Content-Type", "application/json");
  let response: Response;
  try {
    response = await fetch(path, { ...init, headers, credentials: "include" });
  } catch {
    throw new ProviderAuthError(0, fallback);
  }
  if (!response.ok) {
    let message = "";
    try {
      const body = (await response.json()) as { message?: unknown };
      if (typeof body.message === "string") message = body.message.trim();
    } catch {
      message = "";
    }
    throw new ProviderAuthError(response.status, providerMessages.has(message) ? message : fallback);
  }
  try {
    return (await response.json()) as T;
  } catch {
    throw new ProviderAuthError(response.status, fallback);
  }
}

export const providerAuth = {
  session(): Promise<ProviderSessionStatus> {
    return request<ProviderSessionStatus>("/api/provider/v1/auth/session", "Sign-in is unavailable.");
  },
  challenge(phone: string): Promise<{ challenge_id: string }> {
    return request<{ challenge_id: string }>("/api/provider/v1/auth/otp/challenges", "Could not send a code. Try again.", {
      method: "POST",
      headers: { Origin: window.location.origin },
      body: JSON.stringify({ phone })
    });
  },
  verify(challengeID: string, code: string): Promise<void> {
    return request<void>("/api/provider/v1/auth/otp/verify", "Could not verify the code. Try again.", {
      method: "POST",
      headers: { Origin: window.location.origin },
      body: JSON.stringify({ challenge_id: challengeID, code })
    }).then(() => undefined);
  },
  logout(): Promise<void> {
    return request<void>("/api/provider/v1/auth/logout", "Could not sign out. Try again.", {
      method: "POST",
      headers: { Origin: window.location.origin },
      body: "{}"
    }).then(() => undefined);
  }
};
