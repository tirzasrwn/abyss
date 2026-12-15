/* Sidebar toggle: expanded (labels) or rail (icons only). The initial state is
   applied by the inline head script so the sidebar never flashes before paint. */
(function () {
  "use strict";

  var button = document.getElementById("sidebar-toggle");
  if (!button) return;
  var root = document.documentElement;

  function railed() {
    return root.getAttribute("data-sidebar") === "rail";
  }

  function setRail(on) {
    if (on) root.setAttribute("data-sidebar", "rail");
    else root.removeAttribute("data-sidebar");
    button.setAttribute("aria-expanded", String(!on));
    var label = on ? "expand sidebar" : "collapse sidebar";
    button.setAttribute("aria-label", label);
    button.title = label;
    try {
      localStorage.setItem("abyss-sidebar", on ? "rail" : "shown");
    } catch (e) {}
  }

  setRail(railed());
  button.addEventListener("click", function () {
    setRail(!railed());
  });
})();

/* Sidebar lock button switches between public notes and the private vault. */
(function () {
  "use strict";
  var button = document.getElementById("vault-lock");
  if (!button) return;
  button.addEventListener("click", function (ev) {
    ev.preventDefault();
    var target = button.getAttribute("href") || (document.getElementById("vault-app") ? "/" : "/vault");
    if (document.getElementById("vault-app") && window.abyssVaultLock) window.abyssVaultLock();
    window.location.href = target;
  });
})();

/* Text-only zoom: Ctrl/Cmd +/-/0 and Ctrl+wheel scale font sizes via
   --text-zoom while layout widths and spacing stay put. */
(function () {
  "use strict";
  var root = document.documentElement;
  var KEY = "abyss-text-zoom";
  var zoom = 1;
  try {
    var saved = parseFloat(localStorage.getItem(KEY));
    if (isFinite(saved)) zoom = Math.min(1.6, Math.max(0.8, saved));
  } catch (e) {}
  function apply(next) {
    zoom = Math.round(Math.min(1.6, Math.max(0.8, next)) * 100) / 100;
    root.style.setProperty("--text-zoom", String(zoom));
    try { localStorage.setItem(KEY, String(zoom)); } catch (e) {}
  }
  apply(zoom);
  document.addEventListener("keydown", function (ev) {
    if (!(ev.ctrlKey || ev.metaKey) || ev.altKey) return;
    var key = ev.key;
    if (key === "+" || key === "=" || ev.code === "Equal" || ev.code === "NumpadAdd") {
      ev.preventDefault();
      apply(zoom + 0.1);
    } else if (key === "-" || key === "_" || ev.code === "Minus" || ev.code === "NumpadSubtract") {
      ev.preventDefault();
      apply(zoom - 0.1);
    } else if (key === "0" || ev.code === "Digit0" || ev.code === "Numpad0") {
      ev.preventDefault();
      apply(1);
    }
  }, true);
  window.addEventListener("wheel", function (ev) {
    if (!(ev.ctrlKey || ev.metaKey)) return;
    ev.preventDefault();
    apply(zoom + (ev.deltaY < 0 ? 0.1 : -0.1));
  }, { passive: false });
})();
