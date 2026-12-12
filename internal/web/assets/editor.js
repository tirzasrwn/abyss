/* Editor glue: CodeMirror init, toolbar, Ctrl/Cmd-S, dirty guard, preview.
   Plain script, no build step; served from the embedded assets. */
(function () {
  "use strict";

  var textarea = document.getElementById("body");
  if (!textarea) return;

  var form = document.getElementById("note-form") || textarea.form;
  var cm = null;

  if (window.CodeMirror && textarea.tagName === "TEXTAREA") {
    cm = window.CodeMirror.fromTextArea(textarea, {
      mode: "markdown",
      theme: "catppuccin",
      lineNumbers: true,
      lineWrapping: true,
      viewportMargin: Infinity
    });
    cm.setSize(null, "60vh");
  }

  function value() {
    return cm ? cm.getValue() : textarea.value;
  }

  function selected() {
    if (cm) return cm.getSelection();
    var start = textarea.selectionStart || 0;
    var end = textarea.selectionEnd || 0;
    return textarea.value.slice(start, end);
  }

  function replaceSelection(text) {
    if (cm) {
      cm.replaceSelection(text);
      cm.focus();
      return;
    }
    var start = textarea.selectionStart || 0;
    var end = textarea.selectionEnd || 0;
    textarea.value = textarea.value.slice(0, start) + text + textarea.value.slice(end);
    textarea.selectionStart = textarea.selectionEnd = start + text.length;
    textarea.focus();
  }

  function wrap(kind) {
    var sel = selected() || "text";
    var out;
    switch (kind) {
      case "heading":
        out = "## " + sel;
        break;
      case "bold":
        out = "**" + sel + "**";
        break;
      case "code":
        out = sel.indexOf("\n") >= 0 ? "\n```\n" + sel + "\n```\n" : "`" + sel + "`";
        break;
      case "link":
        out = "[" + sel + "](url)";
        break;
      case "list":
        out = "- " + sel;
        break;
      default:
        return;
    }
    replaceSelection(out);
  }

  var toolbar = document.querySelector(".toolbar");
  if (toolbar) {
    toolbar.addEventListener("click", function (event) {
      var button = event.target.closest("button[data-wrap]");
      if (!button) return;
      event.preventDefault();
      wrap(button.getAttribute("data-wrap"));
    });
  }

  var dirty = false;
  function markDirty() { dirty = true; }
  if (cm) cm.on("change", markDirty);
  else textarea.addEventListener("input", markDirty);

  if (form) {
    form.addEventListener("submit", function () { dirty = false; });
  }

  window.addEventListener("beforeunload", function (event) {
    if (!dirty) return;
    event.preventDefault();
    event.returnValue = "";
  });

  document.addEventListener("keydown", function (event) {
    if (!(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== "s") return;
    event.preventDefault();
    if (!form) return;
    if (form.requestSubmit) form.requestSubmit();
    else form.submit();
  });

  var preview = document.getElementById("preview");
  if (!preview) return;

  var timer = null;
  function renderPreview() {
    fetch("/preview", {
      method: "POST",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body: new URLSearchParams({ body: value() }).toString()
    }).then(function (response) {
      return response.ok ? response.text() : "";
    }).then(function (html) {
      preview.innerHTML = html;
      if (window.abyssViewer && window.abyssViewer.enhance) {
        preview.removeAttribute("data-abyss-enhanced");
        window.abyssViewer.enhance(preview);
      }
    }).catch(function () {
      /* preview is best-effort; a failed round-trip keeps the last render */
    });
  }

  function schedulePreview() {
    clearTimeout(timer);
    timer = setTimeout(renderPreview, 350);
  }

  if (cm) cm.on("change", schedulePreview);
  else textarea.addEventListener("input", schedulePreview);

  schedulePreview();
})();
