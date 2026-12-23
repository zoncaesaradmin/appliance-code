import type React from "react";
import type { SVGProps } from "react";
import { cn } from "./cn";

export type IconName =
  | "admin"
  | "alerts"
  | "analyze"
  | "arrow-left"
  | "artifacts"
  | "cart"
  | "catalog"
  | "chevron-right"
  | "check-circle"
  | "clock"
  | "close"
  | "dns"
  | "files"
  | "help"
  | "home"
  | "key"
  | "license"
  | "manage"
  | "minus"
  | "more"
  | "pencil"
  | "pause"
  | "play"
  | "plus"
  | "profiles"
  | "search"
  | "session"
  | "service-grid"
  | "status"
  | "truck"
  | "connectivity"
  | "user"
  | "video";

export function Icon(props: { name: IconName; className?: string }): React.JSX.Element {
  const common: SVGProps<SVGSVGElement> = {
    className: cn(props.className ?? "h-5 w-5", "shrink-0"),
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    strokeLinecap: "round",
    strokeLinejoin: "round",
    strokeWidth: 1.9,
    "aria-hidden": true
  };

  switch (props.name) {
    case "arrow-left":
      return <svg {...common}><path d="m12 19-7-7 7-7M5 12h14" /></svg>;
    case "chevron-right":
      return <svg {...common}><path d="m9 6 6 6-6 6" /></svg>;
    case "pause":
      return <svg {...common}><path d="M9 6v12m6-12v12" /></svg>;
    case "play":
      return <svg {...common}><path d="m9 5 10 7-10 7z" /></svg>;
    case "service-grid":
      return <svg {...common}><rect x="3.5" y="3.5" width="6.5" height="6.5" rx="1.4" /><rect x="14" y="3.5" width="6.5" height="6.5" rx="1.4" /><rect x="3.5" y="14" width="6.5" height="6.5" rx="1.4" /><rect x="14" y="14" width="6.5" height="6.5" rx="1.4" /></svg>;
    case "home":
      return (
        <svg {...common}>
          <path d="m4 11 8-7 8 7" />
          <path d="M6 10.5V20h12v-9.5" />
          <path d="M10 20v-6h4v6" />
        </svg>
      );
    case "manage":
      return (
        <svg {...common}>
          <path d="M4 7h16" />
          <path d="M7 4v6" />
          <path d="M4 17h16" />
          <path d="M17 14v6" />
        </svg>
      );
    case "more":
      return (
        <svg {...common}>
          <circle cx="12" cy="5" r="1.6" fill="currentColor" stroke="none" />
          <circle cx="12" cy="12" r="1.6" fill="currentColor" stroke="none" />
          <circle cx="12" cy="19" r="1.6" fill="currentColor" stroke="none" />
        </svg>
      );
    case "close":
      return <svg {...common}><path d="m6 6 12 12M18 6 6 18" /></svg>;
    case "clock":
      return <svg {...common}><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></svg>;
    case "truck":
      return <svg {...common}><path d="M2 17V6h12v11M14 8h4l4 4v5h-2M2 17h3m4 0h7" /><circle cx="7" cy="17" r="2" /><circle cx="18" cy="17" r="2" /></svg>;
    case "minus":
      return <svg {...common}><path d="M5 12h14" /></svg>;
    case "plus":
      return <svg {...common}><path d="M5 12h14m-7-7v14" /></svg>;
    case "pencil":
      return (
        <svg {...common}>
          <path d="m15 5 4 4M4 20l4.5-1 11-11a2.8 2.8 0 0 0-4-4l-11 11L4 20Z" />
        </svg>
      );
    case "analyze":
      return (
        <svg {...common}>
          <path d="M4 19V5" />
          <path d="M4 19h16" />
          <path d="m7 15 4-4 3 3 5-7" />
        </svg>
      );
    case "admin":
      return (
        <svg {...common}>
          <path d="M12 3 5 6v5c0 4.2 2.8 7.7 7 9 4.2-1.3 7-4.8 7-9V6l-7-3Z" />
          <path d="m9.5 12 1.8 1.8 3.4-4.1" />
        </svg>
      );
    case "search":
      return (
        <svg {...common}>
          <circle cx="10.5" cy="10.5" r="5.5" />
          <path d="m15 15 5 5" />
        </svg>
      );
    case "cart":
      return (
        <svg {...common}>
          <path d="m2.5 3.5 2 .5 2.3 10a2 2 0 0 0 2 1.5h8.6a2 2 0 0 0 2-1.5l1.8-7.5H5.1" />
          <circle cx="9" cy="20" r="1" />
          <circle cx="18" cy="20" r="1" />
        </svg>
      );
    case "alerts":
      return (
        <svg {...common}>
          <path d="M18 9a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9" />
          <path d="M10 21h4" />
        </svg>
      );
    case "help":
      return (
        <svg {...common}>
          <circle cx="12" cy="12" r="9" />
          <path d="M9.8 9a2.4 2.4 0 1 1 4 1.8c-1.2.8-1.8 1.4-1.8 2.7" />
          <path d="M12 17h.01" />
        </svg>
      );
    case "dns":
      return (
        <svg {...common}>
          <circle cx="12" cy="12" r="8" />
          <path d="M4 12h16" />
          <path d="M12 4a12 12 0 0 1 0 16" />
          <path d="M12 4a12 12 0 0 0 0 16" />
        </svg>
      );
    case "files":
      return (
        <svg {...common}>
          <path d="M4 6.5A2.5 2.5 0 0 1 6.5 4H12l2 2h3.5A2.5 2.5 0 0 1 20 8.5v9A2.5 2.5 0 0 1 17.5 20h-11A2.5 2.5 0 0 1 4 17.5v-11Z" />
          <path d="M8 12h8" />
          <path d="M8 15h5" />
        </svg>
      );
    case "video":
      return (
        <svg {...common}>
          <rect x="3" y="6" width="14" height="12" rx="2" />
          <path d="m17 10 4-2v8l-4-2" />
        </svg>
      );
    case "artifacts":
      return (
        <svg {...common}>
          <path d="m12 3 8 4.5v9L12 21l-8-4.5v-9L12 3Z" />
          <path d="M4.5 8 12 12.2 19.5 8" />
          <path d="M12 21v-8.8" />
        </svg>
      );
    case "status":
      return (
        <svg {...common}>
          <path d="M4 13h4l2-6 4 10 2-4h4" />
        </svg>
      );
    case "check-circle":
      return (
        <svg {...common}>
          <circle cx="12" cy="12" r="9" />
          <path d="m8 12 2.5 2.5L16 9" />
        </svg>
      );
    case "connectivity":
      return (
        <svg {...common}>
          <circle cx="6" cy="6" r="2.5" />
          <circle cx="18" cy="6" r="2.5" />
          <circle cx="12" cy="18" r="2.5" />
          <path d="M8 7.5 10.5 15" />
          <path d="m16 7.5-2.5 7.5" />
          <path d="M8.5 6h7" />
        </svg>
      );
    case "profiles":
      return (
        <svg {...common}>
          <path d="M8 7a4 4 0 1 0 8 0 4 4 0 0 0-8 0Z" />
          <path d="M4 21a8 8 0 0 1 16 0" />
        </svg>
      );
    case "user":
      return (
        <svg {...common}>
          <circle cx="12" cy="8" r="4" />
          <path d="M5 21a7 7 0 0 1 14 0" />
        </svg>
      );
    case "license":
      return (
        <svg {...common}>
          <path d="M7 3h8l4 4v14H7z" />
          <path d="M15 3v5h5" />
          <path d="m9.5 15 1.8 1.8 3.7-4.3" />
        </svg>
      );
    case "key":
      return (
        <svg {...common}>
          <circle cx="8" cy="15" r="3" />
          <path d="m10.5 12.5 7-7" />
          <path d="m15 5 4 4" />
          <path d="m13 8 3 3" />
        </svg>
      );
    case "session":
      return (
        <svg {...common}>
          <path d="M4 5h16v14H4z" />
          <path d="M8 9h8" />
          <path d="M8 13h5" />
        </svg>
      );
    case "catalog":
      return (
        <svg {...common}>
          <path d="M5 5h14" />
          <path d="M5 12h14" />
          <path d="M5 19h14" />
          <path d="M8 5v14" />
        </svg>
      );
  }
}
