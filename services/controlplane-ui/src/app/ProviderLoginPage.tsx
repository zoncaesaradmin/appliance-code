import React, { useState } from "react";
import { providerAuth, presentedProviderAuthError } from "../lib/providerAuth";
import {
  DEFAULT_PHONE_COUNTRY,
  PHONE_COUNTRIES,
  VERIFICATION_CODE_LENGTH,
  nationalDigits,
  type PhoneCountry
} from "../lib/phoneNumber";

export function ProviderLoginPage(props: { onAuthenticated: () => void }): React.JSX.Element {
  const [phoneCountryCode, setPhoneCountryCode] = useState<string>(DEFAULT_PHONE_COUNTRY.code);
  const [phoneNumber, setPhoneNumber] = useState("");
  const [challengeID, setChallengeID] = useState("");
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
    <main className="application-login">
      <div className="application-login__canvas" aria-hidden="true">
        <img src="/zonited-login-neighborhood.jpg" alt="" />
      </div>
      <section className="application-login__panel" aria-label="Provider sign in">
        <div className="application-login__form-wrap">
          <header className="application-login__brand" aria-label="Zonited provider access">
            <span className="application-login__brand-logo">
              <img src="/zonited-logo-square.png" alt="Zonited" />
            </span>
          </header>
          <p className="mb-2 text-xs font-bold uppercase tracking-[0.16em] text-slate-500">Provider workspace</p>
          <h2>{challengeID ? "Enter your verification code." : "Sign in with your provider phone."}</h2>
          {!challengeID ? (
            <form onSubmit={(event) => {
              event.preventDefault();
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
              <div className="application-login__controls application-login__controls--phone" style={{ "--national-length": phoneCountry.maxDigits, "--dial-length": phoneCountry.dialCode.length } as React.CSSProperties}>
                <div className="application-login__phone-input">
                  <label className="application-login__country" htmlFor="provider-country">
                    <span className="application-login__country-flag" aria-hidden="true">{phoneCountry.flag}</span>
                    <select id="provider-country" aria-label={`Country code (${phoneCountry.name})`} title={phoneCountry.name} value={phoneCountry.code} onChange={(event) => {
                      const nextCountry = PHONE_COUNTRIES.find(({ code: countryCode }) => countryCode === event.target.value) ?? DEFAULT_PHONE_COUNTRY;
                      setPhoneCountryCode(nextCountry.code);
                      setPhoneNumber((current) => nationalDigits(current, nextCountry.maxDigits));
                      setError("");
                    }}>
                      {PHONE_COUNTRIES.map((country) => <option key={country.code} value={country.code}>{country.dialCode}</option>)}
                    </select>
                  </label>
                  <input id="provider-phone" className="text-input" type="tel" inputMode="numeric" autoComplete="tel-national" placeholder={phoneCountry.example} value={phoneDigits} onChange={(event) => { setPhoneNumber(nationalDigits(event.target.value, phoneCountry.maxDigits)); setError(""); }} maxLength={phoneCountry.maxDigits} aria-label="Provider mobile number" required />
                </div>
                {error ? <p className="form-error" role="alert">{error}</p> : null}
                <button className="application-login__submit" type="submit" disabled={busy}><span>{busy ? "Sending code…" : "Send verification code"}</span><svg aria-hidden="true" viewBox="0 0 20 20" focusable="false"><path d="M4 10h10M10 5l5 5-5 5" /></svg></button>
              </div>
            </form>
          ) : (
            <form onSubmit={(event) => {
              event.preventDefault();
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
              <div className="application-login__controls application-login__controls--code" style={{ "--national-length": VERIFICATION_CODE_LENGTH } as React.CSSProperties}>
                <input id="provider-code" className="text-input" type="text" inputMode="numeric" autoComplete="one-time-code" placeholder="123456" maxLength={VERIFICATION_CODE_LENGTH} value={codeDigits} aria-label="Six-digit code" onChange={(event) => { setCode(nationalDigits(event.target.value, VERIFICATION_CODE_LENGTH)); setError(""); }} required />
                {error ? <p className="form-error" role="alert">{error}</p> : null}
                <button className="application-login__submit" type="submit" disabled={busy}><span>{busy ? "Verifying…" : "Continue to provider workspace"}</span><svg aria-hidden="true" viewBox="0 0 20 20" focusable="false"><path d="M4 10h10M10 5l5 5-5 5" /></svg></button>
                <button className="application-login__secondary" type="button" onClick={() => { setChallengeID(""); setCode(""); setError(""); }}>Use a different number</button>
              </div>
            </form>
          )}
          <p className="mt-5 text-sm leading-6 text-slate-500">Provider access is separate from appliance admin and operator accounts. Your phone number must already be granted access to a provider.</p>
        </div>
        <footer className="application-login__footer">
          <span>Zonited provider access</span>
          <span>© {new Date().getFullYear()} Zonited. All rights reserved.</span>
        </footer>
      </section>
    </main>
  );
}
