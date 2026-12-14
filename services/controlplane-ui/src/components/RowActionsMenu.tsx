import React, { useEffect, useId, useRef, useState } from "react";
import { Icon } from "./Icon";

export type RowAction = {
  id: string;
  label: string;
  onSelect: (trigger: HTMLButtonElement | null) => void;
  disabled?: boolean;
  danger?: boolean;
};

export function RowActionsMenu(props: {
  label: string;
  actions: RowAction[];
  workspace?: boolean;
}): React.JSX.Element {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const focusLast = useRef(false);
  const menuId = useId();

  useEffect(() => {
    if (!open) {
      return;
    }
    const items = menuRef.current?.querySelectorAll<HTMLButtonElement>("button:not(:disabled)");
    items?.[focusLast.current ? items.length - 1 : 0]?.focus();
    focusLast.current = false;
    function onPointerDown(event: PointerEvent) {
      if (!rootRef.current?.contains(event.target as Node)) {
        setOpen(false);
      }
    }
    document.addEventListener("pointerdown", onPointerDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
    };
  }, [open]);

  return (
    <div className="row-actions" ref={rootRef} onBlur={event => {
      if (event.relatedTarget === triggerRef.current || !event.currentTarget.contains(event.relatedTarget)) setOpen(false);
    }} onKeyDown={(event) => {
      if (!open) return;
      if (event.key === "Escape") {
        event.preventDefault();
        setOpen(false);
        triggerRef.current?.focus();
        return;
      }
      if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(event.key)) return;
      event.preventDefault();
      const items = Array.from(menuRef.current?.querySelectorAll<HTMLButtonElement>("button:not(:disabled)") || []);
      const current = items.indexOf(document.activeElement as HTMLButtonElement);
      const next = event.key === "Home" ? 0 : event.key === "End" ? items.length - 1 : (current + (event.key === "ArrowDown" ? 1 : -1) + items.length) % items.length;
      items[next]?.focus();
    }}>
      <button
        type="button"
        ref={triggerRef}
        className={props.workspace ? "row-actions__trigger button button--secondary workspace-icon-control" : "row-actions__trigger"}
        aria-label={props.label}
        title={props.workspace ? props.label : undefined}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((current) => !current)}
        onKeyDown={(event) => {
          if (!open && ["ArrowDown", "ArrowUp"].includes(event.key)) { event.preventDefault(); focusLast.current = event.key === "ArrowUp"; setOpen(true); }
        }}
      >
        <Icon name="more" />
      </button>
      {open ? (
        <div className="row-actions__menu menu" id={menuId} role="menu" aria-label={props.label} ref={menuRef}>
          {props.actions.map((action) => (
            <button
              key={action.id}
              type="button"
              role="menuitem"
              tabIndex={-1}
              disabled={action.disabled}
              className={action.danger ? "row-actions__item row-actions__item--danger" : "row-actions__item"}
              onClick={() => {
                setOpen(false);
                triggerRef.current?.focus();
                action.onSelect(triggerRef.current);
              }}
            >
              {action.label}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}
