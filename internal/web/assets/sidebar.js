/* Sidebar toggle: one attribute on <html> controls the layout, and the choice
   survives reloads. The initial state is applied by the inline head script so
   the sidebar never flashes before paint. */
(function () {
  "use strict";

  var button = document.getElementById("sidebar-toggle");
  if (!button) return;
  var root = document.documentElement;

  function shown() {
    return root.getAttribute("data-sidebar") !== "hidden";
  }

  function set(on) {
    if (on) root.removeAttribute("data-sidebar");
    else root.setAttribute("data-sidebar", "hidden");
    button.setAttribute("aria-expanded", String(on));
    try {
      localStorage.setItem("abyss-sidebar", on ? "shown" : "hidden");
    } catch (e) {}
  }

  button.setAttribute("aria-expanded", String(shown()));
  button.addEventListener("click", function () {
    set(!shown());
  });
})();
