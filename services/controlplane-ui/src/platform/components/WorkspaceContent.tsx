import { useLayoutEffect, useRef, type ReactNode } from "react";

const mainID = "workspace-main";

export function WorkspaceSkipLink() {
  return <a className="workspace-skip-link" href={`#${mainID}`} onClick={event => {
    const main = document.getElementById(mainID);
    if (!main) return;
    event.preventDefault();
    main.focus();
  }}>Skip to main content</a>;
}

export function WorkspaceMain({ pathname, children }: { pathname: string; children: ReactNode }) {
  const main = useRef<HTMLElement>(null);
  const previous = useRef(pathname);

  useLayoutEffect(() => {
    if (previous.current === pathname) return;
    previous.current = pathname;
    // Keep the browser's scroll restoration on Back and Forward.
    main.current?.focus({ preventScroll: true });
  }, [pathname]);

  return <main className="workspace-main" id={mainID} tabIndex={-1} ref={main}>{children}</main>;
}
