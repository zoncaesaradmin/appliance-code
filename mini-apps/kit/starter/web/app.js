import { createWorkspaceTile, mountWorkspaceHeader } from "./workspace-header/header.js";

mountWorkspaceHeader(document.querySelector("#workspace-header"), {
  backHref: "/app",
  title: document.querySelector("h1")
});

const note = document.querySelector("#my-note");
note.replaceWith(createWorkspaceTile({
  href: note.getAttribute("href"),
  label: note.textContent,
  icon: note.querySelector("svg")
}));
