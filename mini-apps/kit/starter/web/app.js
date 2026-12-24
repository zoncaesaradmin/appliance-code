import { createWorkspaceTile, mountWorkspaceHeader } from "./workspace-header/header.js";

mountWorkspaceHeader(document.querySelector("#workspace-header"), {
  backHref: "/app",
  title: document.querySelector("h1")
});

const note = document.querySelector("#my-note");
const tile = createWorkspaceTile({
  href: note.getAttribute("href"),
  label: note.textContent,
  icon: note.querySelector("svg")
});
note.replaceWith(tile);

const result = document.querySelector("#result");
const signIn = document.querySelector("#sign-in");

tile.addEventListener("click", async event => {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  event.preventDefault();
  if (tile.getAttribute("aria-busy") === "true") return;
  tile.setAttribute("aria-busy", "true");
  signIn.hidden = true;
  result.textContent = "Opening your note…";
  try {
    const session = await fetch("/api/app/v1/auth/session", { credentials: "same-origin" });
    if (session.status === 401 || (session.ok && !(await session.json()).authenticated)) {
      result.textContent = "";
      signIn.hidden = false;
      signIn.focus();
      return;
    }
    if (!session.ok) throw new Error("Could not check the session");
    const response = await fetch(tile.href, { credentials: "same-origin" });
    if (!response.ok) throw new Error("Could not open the note");
    const { note } = await response.json();
    result.textContent = note;
  } catch {
    result.textContent = "Could not open your note. Try again.";
  } finally {
    tile.removeAttribute("aria-busy");
  }
});
