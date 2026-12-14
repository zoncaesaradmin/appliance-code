import { useLayoutEffect, useRef } from "react";

export function useVerificationFieldFocus(challengeID: string) {
  const input = useRef<HTMLInputElement>(null);
  const previous = useRef(challengeID);

  useLayoutEffect(() => {
    if (previous.current === challengeID) return;
    previous.current = challengeID;
    input.current?.focus();
  }, [challengeID]);

  return input;
}
