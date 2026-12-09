import type React from "react";
import { BrandMark } from "../components";

type BootAudience = "app" | "console" | "geo" | "provider" | "operator";

export function BootScreen(props: { message: string; error?: boolean; audience?: BootAudience }): React.JSX.Element {
  if (props.audience && props.audience !== "console") {
    const identity = {
      app: { logo: "/logo-square.png", label: "Zonited" },
      geo: { logo: "/logo-square.png", label: "Geo-Zone" },
      provider: { logo: "/provider-logo-square.png", label: "Zonited Provider" },
      operator: { logo: "/logo-circle.png", label: "Zonited Operator" }
    }[props.audience];
    return (
      <main className={`workspace-boot-screen workspace-boot-screen--${props.audience}`} aria-busy="true" aria-live="polite">
        <img className="workspace-boot-screen__logo" src={identity.logo} alt="" />
        <p>{props.error ? `${identity.label} is unavailable` : `Loading ${identity.label}...`}</p>
      </main>
    );
  }

  return (
    <div className="boot-screen">
      <div className="boot-card">
        <BrandMark />
        <h1>{props.error ? "UI unavailable" : "Preparing appliance UI"}</h1>
        <p>{props.message}</p>
      </div>
    </div>
  );
}
