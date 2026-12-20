import { mountWorkspaceHeader } from "./workspace-header/header.js";

mountWorkspaceHeader(document.querySelector("#workspace-header"), {
  backHref: "/app",
  title: document.querySelector("h1")
});
