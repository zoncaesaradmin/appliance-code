import React from "react";
import { navigate } from "../lib/navigate";

/** A real link with SPA navigation only for an unmodified same-origin click. */
export function ResourceLink({ onClick, onNavigate, ...props }: React.AnchorHTMLAttributes<HTMLAnchorElement> & { onNavigate?: () => void }) {
  return <a {...props} onClick={(event) => {
    onClick?.(event);
    if (event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey || (props.download != null && props.download !== false) || (props.target && props.target !== "_self") || !props.href || props.href.startsWith("#")) return;
    const url = new URL(props.href, window.location.href);
    if (url.origin !== window.location.origin) return;
    if (url.hash && url.pathname === window.location.pathname && url.search === window.location.search) return;
    event.preventDefault();
    navigate(url.pathname + url.search + url.hash);
    onNavigate?.();
  }} />;
}
