import { useEffect, useId, useRef, useState, type FocusEvent, type KeyboardEvent } from "react";

export function useAccountMenu(pathname: string) {
  const [expanded, setExpanded] = useState(false);
  const wrapper = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const menuID = useId();

  useEffect(() => setExpanded(false), [pathname]);
  useEffect(() => {
    if (!expanded) return;
    function dismissOutside(event: Event) {
      if (event.target instanceof Node && !wrapper.current?.contains(event.target)) setExpanded(false);
    }
    document.addEventListener("pointerdown", dismissOutside, true);
    document.addEventListener("click", dismissOutside, true);
    return () => {
      document.removeEventListener("pointerdown", dismissOutside, true);
      document.removeEventListener("click", dismissOutside, true);
    };
  }, [expanded]);

  function close(restoreFocus = false) {
    setExpanded(false);
    if (restoreFocus) trigger.current?.focus();
  }

  return {
    expanded, menuID, trigger, close,
    toggle: () => setExpanded(open => !open),
    wrapperProps: {
      ref: wrapper,
      onBlur: (event: FocusEvent<HTMLDivElement>) => {
        if (!event.currentTarget.contains(event.relatedTarget)) close();
      },
      onKeyDown: (event: KeyboardEvent<HTMLDivElement>) => {
        if (expanded && event.key === "Escape") {
          event.preventDefault();
          close(true);
        }
      }
    }
  };
}
