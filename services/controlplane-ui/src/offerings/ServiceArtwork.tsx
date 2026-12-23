import { useId } from "react";
import { Icon } from "../components/Icon";

export function ServiceArtwork({ id }: { id: string }) {
  const plasticID = useId();
  if (id === "water-can" || id === "water") {
    return <span className="dashboard-service__art dashboard-service__art--water" aria-hidden="true">
      <svg viewBox="0 0 68 78">
        <defs>
          <linearGradient id={plasticID}>
            <stop stopColor="#639fba" />
            <stop offset=".38" stopColor="#c0e4ed" />
            <stop offset="1" stopColor="#5999b4" />
          </linearGradient>
        </defs>
        <ellipse cx="34" cy="72" rx="23" ry="3" fill="#315d74" opacity=".2" />
        <path d="M28 12h12v8c0 8 14 8 14 24v19c0 5-4 8-8 9a61 61 0 0 1-24 0c-4-1-8-4-8-9V44c0-16 14-16 14-24z"
          fill={`url(#${plasticID})`} stroke="#315d74" strokeWidth="2" />
        <path d="M18 39q16 4 32 0m-32 9q16 4 32 0m-32 9q16 4 32 0m-32 9q16 4 32 0"
          stroke="#477f9a" strokeWidth="2" fill="none" strokeLinecap="round" />
        <path d="M21 35c2-5 6-6 9-10m-9 18v15" stroke="#eefafb" strokeWidth="2.5" fill="none" strokeLinecap="round" />
        <rect x="26" y="5" width="16" height="11" rx="3" fill="#2d6483" stroke="#254c66" strokeWidth="1.5" />
        <path d="M30 8v5m4-5v5m4-5v5" stroke="#a2cee0" strokeLinecap="round" />
      </svg>
    </span>;
  }
  if (id === "bills") return <span className="dashboard-service__art dashboard-service__art--warm" aria-hidden="true">
    <svg viewBox="0 0 68 78" stroke="#71392e" strokeWidth="2" strokeLinejoin="round">
      <rect x="11" y="17" width="37" height="49" rx="4" fill="#d7a37b" transform="rotate(-10 29 41)" />
      <path d="M22 12h20l13 13v40a4 4 0 0 1-4 4H22a4 4 0 0 1-4-4V16a4 4 0 0 1 4-4z" fill="#fff6e6" />
      <path d="M42 12v13h13" fill="#eac19e" />
      <path d="M27 34h19m-19 7h13m-13 7h8" fill="none" strokeLinecap="round" />
      <circle cx="50" cy="59" r="12" fill="#e7bd67" />
      <path d="m45 59 3 3 6-7" fill="none" strokeLinecap="round" />
    </svg>
  </span>;
  if (id === "laundry" || id === "laundry-pickup") return <span className="dashboard-service__art dashboard-service__art--warm" aria-hidden="true">
    <svg viewBox="0 0 68 78" stroke="#71392e" strokeWidth="2" strokeLinejoin="round">
      <path d="M17 44V21a4 4 0 0 1 4-4h21l8 9v18z" fill="#fff6e6" />
      <path d="M42 17v10h8" fill="#eac19e" />
      <path d="M9 42h50l-6 21a6 6 0 0 1-6 5H21a6 6 0 0 1-6-5z" fill="#dcac76" />
      <rect x="7" y="40" width="54" height="7" rx="3" fill="#f1d0a1" />
      <path d="m24 51 2 11m8-11v11m10-11-2 11" fill="none" strokeLinecap="round" />
    </svg>
  </span>;
  return <span className="dashboard-service__art dashboard-service__art--water" aria-hidden="true"><Icon name="artifacts" /></span>;
}
