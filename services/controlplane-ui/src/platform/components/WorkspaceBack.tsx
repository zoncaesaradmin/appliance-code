import type { MouseEvent } from "react";
import { Icon } from "../../components/Icon";

export function WorkspaceBack({ label, disabled, ...destination }: { label: string; disabled?: boolean } &
  ({ href: string; onBack?: never } | { href?: never; onBack: () => void })) {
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
    const navigation = (window as Window & { navigation?: {
      currentEntry?: { index: number }; entries: () => { url?: string }[];
    } }).navigation;
    const previous = navigation?.entries()[(navigation.currentEntry?.index ?? 0) - 1];
    if (previous?.url === new URL(href, window.location.href).href) {
      event.preventDefault();
      window.history.back();
    }
  }

  return <a {...props} href={href} aria-disabled={disabled || undefined} onClick={goBack}><Icon name="arrow-left" /></a>;
}
