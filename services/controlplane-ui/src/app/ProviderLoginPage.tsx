import React, { useState } from "react";
import { providerAuth, presentedProviderAuthError } from "../lib/providerAuth";
import { useVerificationFieldFocus } from "../platform/components/useVerificationFieldFocus";
import {
  DEFAULT_PHONE_COUNTRY,
  PHONE_COUNTRIES,
  VERIFICATION_CODE_LENGTH,
  nationalDigits,
  type PhoneCountry
} from "../lib/phoneNumber";

export function ProviderLoginPage(props: { onAuthenticated: () => void | Promise<void> }): React.JSX.Element {
  const [phoneCountryCode, setPhoneCountryCode] = useState<string>(DEFAULT_PHONE_COUNTRY.code);
  const [phoneNumber, setPhoneNumber] = useState("");
  const [challengeID, setChallengeID] = useState("");
  const currentField = useVerificationFieldFocus(challengeID);
  const errorID = "provider-sign-in-error";
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const phoneCountry: PhoneCountry = PHONE_COUNTRIES.find(({ code: countryCode }) => countryCode === phoneCountryCode) ?? DEFAULT_PHONE_COUNTRY;
  const phoneDigits = nationalDigits(phoneNumber, phoneCountry.maxDigits);
  const codeDigits = nationalDigits(code, VERIFICATION_CODE_LENGTH);

  function setRequestError(reason: unknown, fallback: string): void {
    setError(presentedProviderAuthError(reason, fallback));
  }

  return (
    <main className="provider-login workspace-auth">
      <div className="provider-login__canvas" aria-hidden="true">
        <img src="/provider-login-workshop.jpg" alt="" />
        <div className="provider-login__canvas-note">
          <span className="provider-login__canvas-kicker">Zonited provider network</span>
          <strong>Coordinate the work behind every local service.</strong>
        </div>
      </div>
      <section className="provider-login__panel" aria-label="Provider sign in">
        <div className="provider-login__form-wrap">
          <header className="provider-login__brand" aria-label="Zonited provider access">
            <span className="provider-login__brand-logo">
              <img src="/provider-logo-square.png" alt="Zonited provider" />
            </span>
          </header>
          <h1>{challengeID ? "Verify your number." : "Provider Sign-In"}</h1>
          {!challengeID && <p>Sign in to Zonity Admin Team or Service Provider.</p>}
          {!challengeID ? (
            <form onSubmit={(event) => {
              event.preventDefault();
              if (busy) return;
              if (phoneDigits.length < phoneCountry.minDigits || phoneDigits.length > phoneCountry.maxDigits) {
                setError(`Enter a ${phoneCountry.minDigits}-digit mobile number.`);
                return;
              }
              setError("");
              setBusy(true);
              void providerAuth.challenge(`${phoneCountry.dialCode}${phoneDigits}`)
                .then((result) => {
                  if (!result.challenge_id) {
                    setError("Could not send a code. Try again.");
                    return;
                  }
                  setChallengeID(result.challenge_id);
                })
                .catch((reason: unknown) => setRequestError(reason, "Could not send a code. Try again."))
                .finally(() => setBusy(false));
            }}>
              <div className="provider-login__controls provider-login__controls--phone" style={{ "--national-length": phoneCountry.maxDigits, "--dial-length": phoneCountry.dialCode.length } as React.CSSProperties}>
                <label className="workspace-auth__field-label" htmlFor="provider-phone">Work mobile number</label>
                <div className="provider-login__phone-input">
                  <label className="provider-login__country" htmlFor="provider-country">
                    <span className="provider-login__country-flag" aria-hidden="true">{phoneCountry.flag}</span>
                    <select id="provider-country" className="workspace-input" aria-label={`Country code (${phoneCountry.name})`} title={phoneCountry.name} value={phoneCountry.code} onChange={(event) => {
                      const nextCountry = PHONE_COUNTRIES.find(({ code: countryCode }) => countryCode === event.target.value) ?? DEFAULT_PHONE_COUNTRY;
                      setPhoneCountryCode(nextCountry.code);
                      setPhoneNumber((current) => nationalDigits(current, nextCountry.maxDigits));
                      setError("");
                    }}>
                      {PHONE_COUNTRIES.map((country) => <option key={country.code} value={country.code}>{country.dialCode}</option>)}
                    </select>
                  </label>
                  <input ref={currentField} id="provider-phone" aria-describedby={error ? errorID : undefined}
                    aria-invalid={!!error && phoneDigits.length < phoneCountry.minDigits || undefined}
                    className="workspace-input" type="tel" inputMode="numeric" autoComplete="tel-national" placeholder={phoneCountry.example} value={phoneDigits} onChange={(event) => { setPhoneNumber(nationalDigits(event.target.value, phoneCountry.maxDigits)); setError(""); }} maxLength={phoneCountry.maxDigits} required />
                </div>
                {error ? <p className="form-error" id={errorID} role="alert">{error}</p> : null}
                <button className="button button--primary workspace-auth__submit" type="submit" aria-disabled={busy || undefined}><span>{busy ? "Sending code…" : "Send verification code"}</span><svg aria-hidden="true" viewBox="0 0 20 20" focusable="false"><path d="M4 10h10M10 5l5 5-5 5" /></svg></button>
              </div>
            </form>
          ) : (
            <form onSubmit={(event) => {
              event.preventDefault();
              if (busy) return;
              if (codeDigits.length !== VERIFICATION_CODE_LENGTH) {
                setError("Enter the six-digit code.");
                return;
              }
              setError("");
              setBusy(true);
              void providerAuth.verify(challengeID, codeDigits)
                .then(props.onAuthenticated)
                .catch((reason: unknown) => setRequestError(reason, "Could not verify the code. Try again."))
                .finally(() => setBusy(false));
            }}>
              <div className="provider-login__controls provider-login__controls--code" style={{ "--national-length": VERIFICATION_CODE_LENGTH } as React.CSSProperties}>
                <label className="workspace-auth__field-label" htmlFor="provider-code">Six-digit code</label>
                <input ref={currentField} id="provider-code" aria-describedby={error ? errorID : undefined}
                  aria-invalid={!!error && codeDigits.length !== VERIFICATION_CODE_LENGTH || undefined}
                  className="workspace-input" type="text" inputMode="numeric" autoComplete="one-time-code" placeholder="123456" maxLength={VERIFICATION_CODE_LENGTH} value={codeDigits} onChange={(event) => { setCode(nationalDigits(event.target.value, VERIFICATION_CODE_LENGTH)); setError(""); }} required />
                {error ? <p className="form-error" id={errorID} role="alert">{error}</p> : null}
                <button className="button button--primary workspace-auth__submit" type="submit" aria-disabled={busy || undefined}><span>{busy ? "Verifying…" : "Continue to workspace"}</span><svg aria-hidden="true" viewBox="0 0 20 20" focusable="false"><path d="M4 10h10M10 5l5 5-5 5" /></svg></button>
                <button className="button button--secondary workspace-auth__secondary" type="button" onClick={() => { setChallengeID(""); setCode(""); setError(""); }}>Use a different number</button>
              </div>
            </form>
          )}
        </div>
        <footer className="provider-login__footer">
          <span>Zonited provider access</span>
          <span>© {new Date().getFullYear()} Zonited. All rights reserved.</span>
        </footer>
      </section>
    </main>
  );
}
