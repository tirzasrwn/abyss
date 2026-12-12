/* Minimal light/dark toggle: manual choice wins over the OS preference and is
   remembered per browser. */
(function () {
  "use strict";

  var button = document.getElementById("theme-toggle");
  if (!button) return;
  var media = window.matchMedia ? window.matchMedia("(prefers-color-scheme: dark)") : null;

  function isDark() {
    var explicit = document.documentElement.getAttribute("data-theme");
    if (explicit) return explicit === "macchiato";
    return !!(media && media.matches);
  }

  function paint() {
    var dark = isDark();
    button.textContent = dark ? "light" : "dark";
    button.title = dark ? "switch to light theme" : "switch to dark theme";
  }

  button.addEventListener("click", function () {
    var dark = !isDark();
    document.documentElement.setAttribute("data-theme", dark ? "macchiato" : "latte");
    try {
      localStorage.setItem("abyss-theme", dark ? "dark" : "light");
    } catch (err) {}
    paint();
    if (window.abyssViewer && window.abyssViewer.retheme) window.abyssViewer.retheme();
    document.dispatchEvent(new CustomEvent("abyss:theme"));
  });

  if (media) {
    media.addEventListener("change", function () {
      if (document.documentElement.getAttribute("data-theme")) return;
      paint();
      document.dispatchEvent(new CustomEvent("abyss:theme"));
    });
  }

  paint();
})();
