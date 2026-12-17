"use strict";
const status = document.getElementById("release-status");
const assets = document.getElementById("release-assets");
(async () => {
  try {
    const response = await fetch("https://api.github.com/repos/cron613/agor/releases/latest", {headers: {Accept: "application/vnd.github+json"}});
    if (response.status === 404) { status.textContent = "No stable binary release is currently published. Source downloads are available above."; return; }
    if (!response.ok) throw new Error("Release lookup failed");
    const release = await response.json();
    status.textContent = "Latest stable release: " + release.tag_name;
    const available = Array.isArray(release.assets) ? release.assets : [];
    if (!available.length) status.textContent += " · no uploaded binary assets";
    for (const asset of available) {
      const url = new URL(asset.browser_download_url);
      if (url.protocol !== "https:" || url.hostname !== "github.com" || !url.pathname.startsWith("/cron613/agor/releases/download/")) continue;
      const link = document.createElement("a");
      link.href = url.href; link.textContent = asset.name + " ↓"; assets.append(link);
    }
  } catch (_) { status.textContent = "Live release lookup unavailable. Use the release archive link."; }
})();
const commands = {
  windows: "go build -o agor.exe ./cmd/agor\n.\\agor.exe run examples/fib.agor",
  unix: "go build -o agor ./cmd/agor\n./agor run examples/fib.agor"
};
document.querySelectorAll("[data-copy]").forEach(button => {
  button.addEventListener("click", async () => {
    const message = document.getElementById("copy-status");
    try { await navigator.clipboard.writeText(commands[button.dataset.copy]); message.textContent = "Commands copied."; }
    catch (_) { message.textContent = "Clipboard unavailable. Select and copy the commands manually."; }
  });
});