if (window.location.pathname === "/geo/login") {
  await import("./login.js");
} else if (window.location.pathname === "/geo/zones") {
  await import("./records.js");
} else if (window.location.pathname === "/geo/snapshots") {
  await import("./snapshots.js");
} else {
  await import("./main.js");
}
