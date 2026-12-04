import React, { useState } from "react";
import { navigate } from "../lib/navigate";
import { ProviderPage } from "../pages/ProviderPage";
import zonLogo from "../shell/zon-logo.png";

const providerPaths = [
  { label: "Providers", path: "/provider" },
  { label: "Users", path: "/provider/users" },
  { label: "Offerings", path: "/provider/offerings" },
  { label: "Tools", path: "/provider/tools" },
  { label: "Channels", path: "/provider/channels" }
];

export function ProviderShell(props: {
  pathname: string;
  onLogout: () => Promise<void>;
}): React.JSX.Element {
  const [signingOut, setSigningOut] = useState(false);

  async function signOut(): Promise<void> {
    setSigningOut(true);
    try {
      await props.onLogout();
    } finally {
      setSigningOut(false);
    }
  }

  return (
    <div className="min-h-screen bg-[#fffaf5] text-slate-950">
      <header className="border-b border-[#eaded6] bg-[#fffaf5] px-4 py-4 sm:px-7">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-4">
          <button
            type="button"
            className="flex items-center gap-3 rounded-2xl text-left"
            onClick={() => navigate("/provider")}
            aria-label="Provider workspace home"
          >
            <img src={zonLogo} alt="Zonited" width={44} height={44} className="h-11 w-11 object-contain" />
            <span>
              <strong className="block text-sm font-bold tracking-tight text-[#102838]">Zonited Provider</strong>
              <span className="block text-xs font-semibold uppercase tracking-[0.14em] text-[#9b2f4b]">Provider network</span>
            </span>
          </button>
          <button
            type="button"
            className="rounded-xl border border-[#d9c9c0] bg-white px-4 py-2 text-sm font-bold text-[#722139] transition hover:border-[#9b2f4b] hover:bg-[#fff3f4] disabled:cursor-wait disabled:opacity-60"
            onClick={() => void signOut()}
            disabled={signingOut}
          >
            {signingOut ? "Signing out…" : "Sign out"}
          </button>
        </div>
      </header>

      <nav className="border-b border-[#eaded6] bg-white/70 px-4 py-2 sm:px-7" aria-label="Provider workspace">
        <div className="mx-auto flex max-w-7xl gap-2 overflow-x-auto">
          {providerPaths.map((entry) => {
            const active = props.pathname === entry.path || (entry.path !== "/provider" && props.pathname.startsWith(`${entry.path}/`));
            return (
              <button
                key={entry.path}
                type="button"
                className={`whitespace-nowrap rounded-xl px-3 py-2 text-sm font-semibold transition ${active ? "bg-[#7f1d3d] text-white" : "text-slate-600 hover:bg-[#fff3f4] hover:text-[#722139]"}`}
                onClick={() => navigate(entry.path)}
                aria-current={active ? "page" : undefined}
              >
                {entry.label}
              </button>
            );
          })}
        </div>
      </nav>

      <main className="mx-auto w-full max-w-7xl px-4 py-5 sm:px-7 sm:py-7">
        <ProviderPage pathname={props.pathname} />
      </main>

      <footer className="mx-auto flex max-w-7xl flex-wrap justify-between gap-2 px-4 pb-7 text-xs font-semibold text-slate-500 sm:px-7">
        <span>Zonited provider access</span>
        <span>Provider workspace · secure session</span>
      </footer>
    </div>
  );
}
