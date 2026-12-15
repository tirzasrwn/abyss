/* Tag field: selected tags become chips, the text input adds a new tag, and
   the known-tag list is one click away. Without JS the plain input still
   submits "a, b" and the server canonicalizes it. */
(function () {
  "use strict";

  var root = document.getElementById("tag-editor");
  if (!root) return;
  var input = document.getElementById("tag-input");
  var chipsEl = document.getElementById("tag-chips");
  var knownEl = document.getElementById("tag-known");
  var datalist = document.getElementById("known-tags");
  var form = root.closest("form");
  if (!input || !chipsEl || !knownEl) return;

  var known = datalist
    ? Array.prototype.map.call(datalist.options, function (o) { return o.value; }).filter(Boolean)
    : [];
  var chips = [];
  var MAX_SUGGESTIONS = 40;

  // The visible input only ever holds the tag being typed; a hidden field
  // carries the full list so the server contract stays `tags=a, b`.
  var hidden = document.createElement("input");
  hidden.type = "hidden";
  hidden.name = "tags";
  root.appendChild(hidden);
  input.removeAttribute("name");

  // The native datalist matches the whole field, which breaks on "a, b"; the
  // panel below handles suggestions, so drop the attribute once JS is running.
  input.removeAttribute("list");

  function canonical(tag) {
    return tag
      .toLowerCase()
      .replace(/[^a-z0-9._-]+/g, "-")
      .replace(/^-+|-+$/g, "")
      .slice(0, 64);
  }

  function parse(value) {
    return value.split(",").map(function (s) { return canonical(s.trim()); }).filter(Boolean);
  }

  function sync() {
    hidden.value = chips.join(", ");
  }

  function renderChips() {
    chipsEl.textContent = "";
    chips.forEach(function (tag) {
      var li = document.createElement("li");
      li.className = "tag";
      var label = document.createElement("span");
      label.textContent = tag;
      li.appendChild(label);
      var remove = document.createElement("button");
      remove.type = "button";
      remove.className = "tag-remove";
      remove.setAttribute("aria-label", "remove tag " + tag);
      remove.textContent = "×";
      remove.addEventListener("click", function () {
        chips = chips.filter(function (t) { return t !== tag; });
        render();
      });
      li.appendChild(remove);
      chipsEl.appendChild(li);
    });
    sync();
  }

  function renderKnown() {
    var q = input.value.trim().toLowerCase();
    var shown = known.filter(function (tag) {
      return chips.indexOf(tag) < 0 && (!q || tag.indexOf(q) >= 0);
    });
    knownEl.textContent = "";
    if (!shown.length) {
      knownEl.hidden = true;
      return;
    }
    knownEl.hidden = false;
    shown.slice(0, MAX_SUGGESTIONS).forEach(function (tag) {
      var button = document.createElement("button");
      button.type = "button";
      button.className = "tag tag-suggest";
      button.textContent = tag;
      button.addEventListener("mousedown", function (event) {
        event.preventDefault();
        add(tag);
        input.value = "";
        renderKnown();
        input.focus();
      });
      knownEl.appendChild(button);
    });
  }

  function add(tag) {
    tag = canonical(tag);
    if (!tag || chips.indexOf(tag) >= 0) return;
    chips.push(tag);
    render();
  }

  function commitTyped() {
    if (!input.value.trim()) return;
    parse(input.value).forEach(add);
    input.value = "";
    renderKnown();
  }

  function render() {
    renderChips();
    renderKnown();
  }

  input.addEventListener("keydown", function (event) {
    if (event.key === "Enter" || event.key === ",") {
      event.preventDefault();
      commitTyped();
    } else if (event.key === "Backspace" && input.value === "" && chips.length) {
      chips.pop();
      render();
    }
  });
  input.addEventListener("input", renderKnown);
  input.addEventListener("blur", commitTyped);
  input.addEventListener("change", commitTyped);
  if (form) form.addEventListener("submit", commitTyped);

  chips = parse(input.value);
  input.value = "";
  render();

  window.abyssTags = {
    get: function () {
      commitTyped();
      return chips.slice();
    },
    set: function (values) {
      var seen = {};
      chips = [];
      (values || []).forEach(function (raw) {
        var t = canonical(String(raw || "").trim());
        if (!t || seen[t]) return;
        seen[t] = true;
        chips.push(t);
      });
      render();
    }
  };
})();
