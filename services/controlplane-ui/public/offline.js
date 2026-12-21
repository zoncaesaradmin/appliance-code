const title = document.getElementById("connection-title");
const message = document.getElementById("connection-message");
const retry = document.getElementById("retry-link");
const unavailableMessage = message.textContent;

function renderConnectionState() {
  const offline = navigator.onLine === false;
  document.title = title.textContent = offline ? "No internet connection" : "Connection unavailable";
  message.textContent = offline
    ? "Your device is offline. Turn on Wi-Fi or mobile data, then try again. Sign-in and current information require a connection."
    : unavailableMessage;
  retry.textContent = offline ? "Try again" : "Retry";
}

renderConnectionState();
window.addEventListener("online", renderConnectionState);
window.addEventListener("offline", renderConnectionState);
