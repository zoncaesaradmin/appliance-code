import type { MouseEvent } from "react";
import { Icon } from "../../components/Icon";
import { ResourceLink } from "../ResourceLink";

function previousURL(): URL | undefined {
  const navigation = (window as Window & { navigation?: {
    currentEntry?: { index: number }; entries: () => { url?: string }[];
  } }).navigation;
  const previous = navigation
    ? navigation.entries()[(navigation.currentEntry?.index ?? 0) - 1]?.url
    : window.history.state?.workspacePrevious;
  if (typeof previous !== "string") return;
  try {
    const url = new URL(previous, window.location.origin);
    if (url.origin === window.location.origin) return url;
  } catch { /* Use the explicit parent link when history is unavailable. */ }
}

export function workspaceBackDestination(
  sources: Record<string, string>,
  fallback: { href: string; label: string },
  matchesScope: (url: URL) => boolean = () => true
) {
  const previous = previousURL();
  if (!previous || !Object.hasOwn(sources, previous.pathname) || !matchesScope(previous)) return fallback;
  return { href: previous.pathname + previous.search + previous.hash, label: sources[previous.pathname] };
}

export function WorkspaceBack({ label, disabled, ...destination }: { label: string; disabled?: boolean } &
  ({ href: string; spa?: boolean; onBack?: never } | { href?: never; spa?: never; onBack: () => void })) {
  const props = { className: "button button--secondary workspace-icon-control", "aria-label": label, title: label };
  if (destination.href === undefined) return <button {...props} type="button" disabled={disabled} onClick={destination.onBack}>
    <Icon name="arrow-left" />
  </button>;

  const href = destination.href;
  function goBack(event: MouseEvent<HTMLAnchorElement>) {
    if (disabled) {
      event.preventDefault();
      return;
    }
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    if (previousURL()?.href === new URL(href, window.location.href).href) {
      event.preventDefault();
      window.history.back();
    }
  }

  const Link = destination.spa ? ResourceLink : "a";
  return <Link {...props} href={href} aria-disabled={disabled || undefined} onClick={goBack}><Icon name="arrow-left" /></Link>;
}
