import { useId, useLayoutEffect, useRef, type ReactNode, type RefObject } from "react";
import { Icon } from "../../components/Icon";
import "./workspace-dialog.css";

export function WorkspaceDialog({ title, subtitle, description, children, actions, opener, fallbackFocus, initialFocus,
  onDismiss, busy = false, size = "standard", mobileFullScreen = false, id }: {
  title: string;
  subtitle?: string;
  description?: ReactNode;
  children?: ReactNode;
  actions?: ReactNode;
  opener: HTMLElement | null;
  fallbackFocus?: RefObject<HTMLElement>;
  initialFocus?: RefObject<HTMLElement>;
  onDismiss: () => void;
  busy?: boolean;
  size?: "compact" | "standard" | "wide";
  mobileFullScreen?: boolean;
  id?: string;
}) {
  const labelID = useId();
  const descriptionID = useId();
  const subtitleID = `${labelID}-subtitle`;
  const describedBy = [subtitle && subtitleID, description && descriptionID].filter(Boolean).join(" ");
  const dialog = useRef<HTMLDialogElement>(null);
  const close = useRef<HTMLButtonElement>(null);
  const backdropPress = useRef(false);

  useLayoutEffect(() => {
    const node = dialog.current!;
    node.showModal();
    (initialFocus?.current ?? close.current)?.focus({ preventScroll: true });
    return () => {
      if (node.open) node.close();
      // Wait for the commit so a deleted row cannot receive focus.
      queueMicrotask(() => {
        if (node.open) return;
        const target = opener?.isConnected && !opener.matches(":disabled") ? opener : fallbackFocus?.current;
        if (target?.isConnected) target.focus({ preventScroll: true });
      });
    };
  }, [opener, fallbackFocus, initialFocus]);

  function dismiss() {
    if (!busy) onDismiss();
  }

  return <dialog ref={dialog} id={id}
    className={`workspace-dialog workspace-dialog--${size}${mobileFullScreen ? " workspace-dialog--mobile-full" : ""}`}
    aria-labelledby={labelID} aria-describedby={describedBy || undefined}
    onCancel={event => { event.preventDefault(); dismiss(); }}
    onPointerDown={event => { backdropPress.current = event.target === event.currentTarget; }}
    onClick={event => { if (backdropPress.current && event.target === event.currentTarget) dismiss(); }}>
    <div className="workspace-dialog__panel">
      <header className="workspace-dialog__header">
        <div className="workspace-dialog__heading">
          <h2 className="workspace-dialog__title" id={labelID}>{title}</h2>
          {subtitle && <p className="workspace-dialog__subtitle" id={subtitleID}>{subtitle}</p>}
        </div>
        <button ref={close} className="workspace-icon-control workspace-dialog__close" type="button"
          disabled={busy} onClick={dismiss} aria-label="Close" title="Close">
          <Icon name="close" />
        </button>
      </header>
      {(description || children) && <div className="workspace-dialog__body">
        {description && <p id={descriptionID} className="workspace-dialog__description">{description}</p>}
        {children}
      </div>}
      {actions && <footer className="workspace-dialog__actions">{actions}</footer>}
    </div>
  </dialog>;
}
