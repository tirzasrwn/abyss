/* Editor glue: CodeMirror init, split preview, toolbar, Ctrl/Cmd-S and the
   dirty guard. Plain script, no build step; served from the embedded assets. */
(function () {
  "use strict";

  var textarea = document.getElementById("body");
  if (!textarea) return;

  var form = document.getElementById("note-form") || textarea.form;
  var sourcePane = document.getElementById("source-pane");
  var rel = document.body.getAttribute("data-rel") || "";
  var cm = null;

  if (window.CodeMirror && textarea.tagName === "TEXTAREA") {
    cm = window.CodeMirror.fromTextArea(textarea, {
      mode: "markdown",
      theme: "catppuccin",
      lineNumbers: false,
      lineWrapping: true,
      viewportMargin: Infinity
    });
  }

  // CodeMirror owns its own scroller, so it needs a pixel height matching the
  // source pane; recompute whenever the window (and therefore the pane) moves.
  function sourceHeight() {
    if (!sourcePane) return 0;
    var used = 0;
    var toolbar = sourcePane.querySelector(".toolbar");
    if (toolbar) {
      used = toolbar.offsetHeight + (parseFloat(getComputedStyle(toolbar).marginBottom) || 0);
    }
    return Math.max(sourcePane.clientHeight - used, 0);
  }

  function sizeEditor() {
    if (!cm) return;
    var height = sourceHeight();
    if (height <= 0) return;
    cm.setSize("100%", height + "px");
    cm.refresh();
  }

  var resizeFrame = 0;
  window.addEventListener("resize", function () {
    if (resizeFrame) return;
    resizeFrame = window.requestAnimationFrame(function () {
      resizeFrame = 0;
      sizeEditor();
    });
  });
  window.addEventListener("load", sizeEditor);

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
  if (!preview) {
    sizeEditor();
    return;
  }

  // Split-view scroll sync: the preview follows the source so the rendered
  // result never needs a second scroll. A cursor move maps by line number and
  // a scroll maps by the source pane's own ratio, because the two panes wrap
  // at different widths and their heights do not correspond one to one.
  var previewPane = document.getElementById("preview-pane");
  var previewRatio = 0;

  function applyPreviewRatio() {
    if (!previewPane) return;
    var max = previewPane.scrollHeight - previewPane.clientHeight;
    previewPane.scrollTop = max > 0 ? Math.round(previewRatio * max) : 0;
  }

  function setPreviewRatio(ratio) {
    if (!isFinite(ratio)) return;
    previewRatio = Math.min(1, Math.max(0, ratio));
    applyPreviewRatio();
  }

  function bindScrollSync() {
    if (!previewPane) return;
    var scroller = cm ? cm.getScrollerElement() : textarea;
    scroller.addEventListener("scroll", function () {
      var max = scroller.scrollHeight - scroller.clientHeight;
      setPreviewRatio(max > 0 ? scroller.scrollTop / max : 0);
    }, { passive: true });
    if (cm) {
      cm.on("cursorActivity", function () {
        setPreviewRatio(cm.getCursor().line / Math.max(1, cm.lineCount() - 1));
      });
    }
  }

  var timer = null;
  var inflight = null;

  function renderPreview() {
    timer = null;
    if (inflight) inflight.abort();
    var controller = new AbortController();
    inflight = controller;

    var params = new URLSearchParams();
    params.set("body", value());
    if (rel) params.set("rel", rel);

    fetch("/preview", {
      method: "POST",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body: params.toString(),
      signal: controller.signal
    }).then(function (response) {
      if (inflight !== controller) return "";
      return response.ok ? response.text() : "";
    }).then(function (html) {
      if (!html || inflight !== controller) return;
      preview.innerHTML = html;
      // enhance() is idempotent per root; drop the marker so a swapped tree
      // gets mermaid, highlighting and marks again.
      preview.removeAttribute("data-abyss-enhanced");
      if (window.abyssViewer && window.abyssViewer.enhance) {
        window.abyssViewer.enhance(preview);
      }
      // Diagrams and images settle after enhance, so re-anchor the preview
      // once their heights are known.
      applyPreviewRatio();
      setTimeout(applyPreviewRatio, 400);
    }).catch(function (error) {
      if (error && error.name === "AbortError") return;
      /* preview is best-effort; a failed round-trip keeps the last render */
    });
  }

  function schedulePreview() {
    if (timer) clearTimeout(timer);
    timer = setTimeout(renderPreview, 150);
  }

  if (cm) cm.on("change", schedulePreview);
  else textarea.addEventListener("input", schedulePreview);

  bindScrollSync();
  sizeEditor();
  schedulePreview();

  window.abyssEditor = {
    get: value,
    set: function (text) {
      if (cm) {
        cm.setValue(text || "");
        cm.clearHistory();
      } else {
        textarea.value = text || "";
      }
      dirty = false;
      schedulePreview();
    },
    refresh: sizeEditor,
    markClean: function () { dirty = false; }
  };
})();
