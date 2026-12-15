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
