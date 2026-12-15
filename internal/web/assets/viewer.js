/* Abyss reader: table of contents, reading progress, keyboard navigation,
   in-note search marks, lazy mermaid rendering, syntax highlighting, diagram
   zoom and a help overlay. Plain ES2020, no imports, no build step.
   window.abyssViewer.enhance(root) is idempotent per root so the editor can
   call it again after each preview swap. */
(function () {
  "use strict";

  var mermaidReady = false;
  var mermaidSeq = 0;
  var mermaidSources = new WeakMap();
  var queryHits = [];
  var queryIndex = -1;
  var globalsReady = false;

  function css(name) {
    return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  }

  function themeColor(name, fallback) {
    return css(name) || fallback;
  }

  function mermaidConfig() {
    return {
      startOnLoad: false,
      securityLevel: "strict",
      suppressErrorRendering: true,
      theme: "base",
      fontFamily: '"Fira Code", monospace',
      themeVariables: {
        fontFamily: '"Fira Code", monospace',
        fontSize: "14px",
        background: themeColor("--base", "#eff1f5"),
        mainBkg: themeColor("--surface0", "#ccd0da"),
        primaryColor: themeColor("--surface0", "#ccd0da"),
        primaryTextColor: themeColor("--text", "#4c4f69"),
        primaryBorderColor: themeColor("--lavender", "#7287fd"),
        secondaryColor: themeColor("--mantle", "#e6e9ef"),
        tertiaryColor: themeColor("--surface1", "#bcc0cc"),
        lineColor: themeColor("--overlay1", "#8c8fa1"),
        textColor: themeColor("--text", "#4c4f69"),
        nodeBorder: themeColor("--lavender", "#7287fd"),
        clusterBkg: themeColor("--mantle", "#e6e9ef"),
        clusterBorder: themeColor("--surface2", "#acb0be"),
        edgeLabelBackground: themeColor("--base", "#eff1f5"),
        noteBkgColor: themeColor("--yellow", "#df8e1d"),
        noteTextColor: themeColor("--text", "#4c4f69"),
        actorBkg: themeColor("--surface0", "#ccd0da"),
        actorBorder: themeColor("--lavender", "#7287fd"),
        signalColor: themeColor("--text", "#4c4f69"),
        labelBoxBkgColor: themeColor("--surface0", "#ccd0da"),
        labelTextColor: themeColor("--text", "#4c4f69")
      }
    };
  }

  function initMermaid(force) {
    if (!window.mermaid) return;
    if (mermaidReady && !force) return;
    window.mermaid.initialize(mermaidConfig());
    mermaidReady = true;
  }

  function bodyRoots(scope) {
    if (scope === document) {
      return Array.prototype.slice.call(document.querySelectorAll(".note-body"));
    }
    if (!scope || scope.nodeType !== 1) return [];
    if (scope.classList && scope.classList.contains("note-body")) return [scope];
    return Array.prototype.slice.call(scope.querySelectorAll(".note-body"));
  }

  function markerFor(scope) {
    return scope === document ? document.documentElement : scope;
  }

  function trackObserver(scope, observer) {
    var marker = markerFor(scope);
    if (!marker.__abyssObservers) marker.__abyssObservers = [];
    marker.__abyssObservers.push(observer);
  }

  function cleanupObservers(scope) {
    var marker = markerFor(scope);
    var observers = marker.__abyssObservers;
    if (!observers) return;
    observers.forEach(function (observer) { observer.disconnect(); });
    marker.__abyssObservers = [];
  }

  function show(el) {
    if (!el) return;
    el.hidden = false;
    el.style.display = "";
  }

  function hide(el) {
    if (!el) return;
    el.hidden = true;
    el.style.display = "none";
  }

  function overlay(el, visible) {
    if (!el) return;
    el.hidden = !visible;
    el.style.display = visible ? "flex" : "none";
    el.classList.toggle("open", visible);
  }

  function slug(text) {
    return text.toLowerCase().trim()
      .replace(/[^\p{L}\p{N}\s_-]/gu, "")
      .replace(/\s+/g, "-")
      .replace(/-+/g, "-")
      .replace(/^-|-$/g, "");
  }

  function assignHeadingIds(bodies) {
    // Reserve every id already on the page: a heading like "Diagram zoom"
    // would otherwise collide with the viewer's own diagram overlay and
    // the popup would open inside the note body.
    var used = {};
    Array.prototype.forEach.call(document.querySelectorAll("[id]"), function (el) {
      used[el.id] = true;
    });
    bodies.forEach(function (body) {
      Array.prototype.forEach.call(body.querySelectorAll("h1, h2, h3, h4, h5, h6"), function (heading) {
        var id = heading.getAttribute("id");
        if (!id) {
          id = slug(heading.textContent) || "section";
          var base = id;
          var n = 2;
          while (used[id]) id = base + "-" + n++;
          heading.id = id;
        }
        used[id] = true;
      });
    });
  }

  function buildToc(scope) {
    if (scope !== document) return; // the preview pane suppresses its own TOC
    var toc = document.querySelector("nav.toc");
    if (!toc) return;

    var headings = [];
    bodyRoots(document).forEach(function (body) {
      Array.prototype.forEach.call(body.querySelectorAll("h2, h3"), function (heading) {
        if (heading.closest(".mermaid")) return;
        headings.push(heading);
      });
    });
    if (headings.length < 2) {
      hide(toc);
      return;
    }

    show(toc);
    toc.textContent = "";
    var title = document.createElement("p");
    title.className = "toc-title";
    title.textContent = "contents";
    var list = document.createElement("ol");
    list.className = "toc-list";

    var links = headings.map(function (heading) {
      var item = document.createElement("li");
      if (heading.tagName === "H3") item.className = "toc-h3";
      var link = document.createElement("a");
      link.href = "#" + heading.id;
      link.textContent = heading.textContent.trim();
      link.addEventListener("click", function (event) {
        // Centre the heading instead of letting the browser pin it to the top:
        // the last sections then land in the middle of the window too, not
        // against the bottom edge.
        event.preventDefault();
        document.body.classList.remove("toc-open");
        heading.scrollIntoView({ block: "center", behavior: "smooth" });
        updateActiveToc();
        if (window.history && window.history.replaceState) {
          window.history.replaceState(null, "", "#" + heading.id);
        } else {
          location.hash = heading.id;
        }
      });
      item.appendChild(link);
      list.appendChild(item);
      return link;
    });

    toc.appendChild(title);
    toc.appendChild(list);
    links[0].classList.add("active");

    tocHeadings = headings;
    tocLinks = links;
    updateActiveToc();
  }

  var tocHeadings = [];
  var tocLinks = [];

  // The active entry is the last heading at or above the middle of the window,
  // which is where a TOC jump parks its target: an IntersectionObserver band
  // near the top would keep the previous section lit after such a jump.
  function updateActiveToc() {
    if (!tocLinks.length) return;
    var mid = window.innerHeight / 2;
    var index = 0;
    for (var i = 0; i < tocHeadings.length; i++) {
      if (!tocHeadings[i].isConnected) continue;
      if (tocHeadings[i].getBoundingClientRect().top > mid) break;
      index = i;
    }
    tocLinks.forEach(function (link, i) {
      link.classList.toggle("active", i === index);
    });
  }

  function highlightCode(scope) {
    if (!window.hljs) return;
    bodyRoots(scope).forEach(function (body) {
      Array.prototype.forEach.call(body.querySelectorAll('pre code[class*="language-"]'), function (block) {
        if (block.closest(".mermaid")) return;
        if (block.getAttribute("data-highlighted") === "yes") return;
        try {
          window.hljs.highlightElement(block);
        } catch (err) {
          /* one odd fence must not stop the rest */
        }
      });
    });
  }

  // mermaid v10 appends its own big "Syntax error" diagram to the body; the
  // inline line below is the only error the reader should see.
  function dropMermaidArtifacts(id) {
    ["d" + id, id].forEach(function (nodeId) {
      var node = document.getElementById(nodeId);
      if (node && !node.closest(".note-body pre.mermaid")) node.remove();
    });
  }

  function mermaidFailed(block, err, id) {
    block.setAttribute("data-mermaid-state", "error");
    dropMermaidArtifacts(id);
    var line = document.createElement("span");
    line.className = "mermaid-error";
    line.textContent = "diagram error: " + ((err && err.message) || String(err));
    block.appendChild(line);
  }

  // Mermaid v10 sizes a pie's viewBox from the chart plus legend but centres
  // the title on the chart alone, so a long title runs off the left edge and
  // is clipped. Grow the viewBox to the real content box instead of clipping.
  function widenMermaidViewBox(svg) {
    if (!svg || !svg.viewBox || !svg.viewBox.baseVal) return;
    var box;
    try {
      box = svg.getBBox();
    } catch (err) {
      return;
    }
    if (!box || !(box.width > 0) || !(box.height > 0)) return;
    var vb = svg.viewBox.baseVal;
    var x = Math.min(vb.x, box.x);
    var y = Math.min(vb.y, box.y);
    var right = Math.max(vb.x + vb.width, box.x + box.width);
    var bottom = Math.max(vb.y + vb.height, box.y + box.height);
    if (x === vb.x && y === vb.y && right === vb.x + vb.width && bottom === vb.y + vb.height) return;
    svg.setAttribute("viewBox", x + " " + y + " " + (right - x) + " " + (bottom - y));
  }

  function renderMermaid(block) {
    if (block.getAttribute("data-mermaid-state")) return;
    if (!window.mermaid) return;
    block.setAttribute("data-mermaid-state", "pending");
    var source = block.textContent;
    mermaidSources.set(block, source);
    var id = "abyss-mermaid-" + (++mermaidSeq);
    var result;
    try {
      result = window.mermaid.render(id, source);
    } catch (err) {
      mermaidFailed(block, err, id);
      return;
    }
    Promise.resolve(result).then(function (out) {
      var svg = out && out.svg ? out.svg : String(out || "");
      if (!svg) throw new Error("empty diagram");
      block.innerHTML = svg;
      widenMermaidViewBox(block.querySelector("svg"));
      block.setAttribute("data-mermaid-state", "done");
      block.classList.add("mermaid-rendered");
      block.setAttribute("aria-label", "diagram");
      // Bind the popup on the block itself: a delegated document listener can
      // miss clicks whose target renders inside the SVG (foreignObject labels,
      // tspans), and every rendered block gets exactly one binding here.
      if (!block.getAttribute("data-zoom-bound")) {
        block.setAttribute("data-zoom-bound", "1");
        block.addEventListener("click", function (event) {
          var inner = block.querySelector("svg");
          if (!inner) return;
          event.preventDefault();
          openZoom(inner);
        });
      }
    }).catch(function (err) {
      mermaidFailed(block, err, id);
    });
  }

  // A color-scheme flip must recolor diagrams already on the page. Restore
  // each block's saved source, drop the done markers and render again; the
  // existing lazy observers stay attached (one per block, never re-created).
  function rerenderMermaid() {
    initMermaid(true);
    var blocks = document.querySelectorAll(".note-body pre.mermaid");
    Array.prototype.forEach.call(blocks, function (block) {
      if (block.getAttribute("data-mermaid-state") !== "done") return;
      var source = mermaidSources.get(block);
      if (source == null) return;
      block.removeAttribute("data-mermaid-state");
      block.classList.remove("mermaid-rendered");
      block.removeAttribute("aria-label");
      block.textContent = source;
      renderMermaid(block);
    });
  }

  function setupMermaid(scope) {
    var blocks = [];
    bodyRoots(scope).forEach(function (body) {
      Array.prototype.forEach.call(body.querySelectorAll("pre.mermaid"), function (block) {
        blocks.push(block);
      });
    });
    if (!blocks.length) return;
    initMermaid(false);

    if (!("IntersectionObserver" in window)) {
      blocks.forEach(renderMermaid);
      return;
    }
    var observer = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        if (!entry.isIntersecting) return;
        observer.unobserve(entry.target);
        renderMermaid(entry.target);
      });
    }, { rootMargin: "200px 0px" });
    blocks.forEach(function (block) { observer.observe(block); });
    trackObserver(scope, observer);
  }

  function zoomEl() {
    return document.querySelector(".overlay.diagram");
  }

  // The diagram popup zooms like jiaoren's: 1x fits the whole diagram in the
  // window, the wheel/+/− step 25% up to 3x, 0 drops the scale, a fits it back,
  // h/l/j/k and a drag pan. Zoom is a CSS transform, so the layout does not
  // move and panning never adds scrollbars.
  var ZOOM_MIN = 1;
  var ZOOM_MAX = 3;
  var ZOOM_STEP = 0.25;
  var zoomState = { zoom: 1, x: 0, y: 0, drag: null };

  function paintZoom(el) {
    var svg = el.firstElementChild;
    if (!svg) return;
    svg.style.transform = "translate(" + zoomState.x + "px, " + zoomState.y + "px) scale(" + zoomState.zoom + ")";
    el.setAttribute("data-zoom", Math.round(zoomState.zoom * 100) + "%");
  }

  function setZoom(el, zoom, keepPan) {
    zoomState.zoom = Math.min(ZOOM_MAX, Math.max(ZOOM_MIN, zoom));
    if (!keepPan) {
      zoomState.x = 0;
      zoomState.y = 0;
    }
    paintZoom(el);
  }

  // The untransformed centre of the diagram: the transform scales about it,
  // so the rendered centre is this point plus the current pan.
  function zoomCenter(el) {
    var svg = el.firstElementChild;
    if (!svg) return null;
    var rect = svg.getBoundingClientRect();
    return {
      x: rect.left + rect.width / 2 - zoomState.x,
      y: rect.top + rect.height / 2 - zoomState.y
    };
  }

  // Zoom with the point under (px, py) fixed, like the graph canvas: a wheel
  // notch or a key step must not slide the diagram out from under the cursor.
  function setZoomAt(el, zoom, px, py) {
    var next = Math.min(ZOOM_MAX, Math.max(ZOOM_MIN, zoom));
    if (next === zoomState.zoom) return;
    var centre = zoomCenter(el);
    if (centre) {
      var k = next / zoomState.zoom;
      zoomState.x = px - centre.x - k * (px - centre.x - zoomState.x);
      zoomState.y = py - centre.y - k * (py - centre.y - zoomState.y);
    }
    zoomState.zoom = next;
    paintZoom(el);
  }

  function stepZoom(el, steps, px, py) {
    var x = px == null ? window.innerWidth / 2 : px;
    var y = py == null ? window.innerHeight / 2 : py;
    setZoomAt(el, zoomState.zoom + steps * ZOOM_STEP, x, y);
  }

  function panZoom(el, dx, dy) {
    zoomState.x += dx;
    zoomState.y += dy;
    paintZoom(el);
  }

  function zoomOpen() {
    var el = zoomEl();
    return !!(el && el.classList.contains("open"));
  }

  // Returns true when the key belonged to the open popup, so the reader keys
  // (j/k/g/G/t, find) do not fire behind the overlay.
  function zoomKey(el, event) {
    var panStep = 40;
    switch (event.key) {
      case "+":
      case "=":
        stepZoom(el, 1);
        return true;
      case "-":
      case "_":
        stepZoom(el, -1);
        return true;
      case "0":
        setZoom(el, 1, true);
        return true;
      case "a":
        setZoom(el, 1, false);
        return true;
      case "h":
        panZoom(el, -panStep, 0);
        return true;
      case "l":
        panZoom(el, panStep, 0);
        return true;
      case "k":
        panZoom(el, 0, -panStep);
        return true;
      case "j":
        panZoom(el, 0, panStep);
        return true;
      default:
        return false;
    }
  }

  function bindZoomPan(el) {
    el.addEventListener("wheel", function (event) {
      event.preventDefault();
      stepZoom(el, event.deltaY < 0 ? 1 : -1, event.clientX, event.clientY);
    }, { passive: false });

    // Drag pans; the listeners live on the window so the pointer can leave the
    // overlay mid-drag. No pointer capture: it would retarget the click to the
    // overlay and a plain click on the diagram would close the popup.
    el.addEventListener("pointerdown", function (event) {
      if (event.target === el || event.button !== 0) return;
      zoomState.drag = { x: event.clientX, y: event.clientY, left: zoomState.x, top: zoomState.y };
      el.classList.add("dragging");
      event.preventDefault();
    });

    window.addEventListener("pointermove", function (event) {
      var drag = zoomState.drag;
      if (!drag) return;
      zoomState.x = drag.left + event.clientX - drag.x;
      zoomState.y = drag.top + event.clientY - drag.y;
      paintZoom(el);
    });

    function endDrag() {
      zoomState.drag = null;
      el.classList.remove("dragging");
    }

    window.addEventListener("pointerup", endDrag);
    window.addEventListener("pointercancel", endDrag);
  }

  function openZoom(svg) {
    var el = zoomEl();
    if (!el || !svg) return;
    el.textContent = "";
    var clone = svg.cloneNode(true);
    clone.removeAttribute("width");
    clone.removeAttribute("height");
    el.appendChild(clone);
    setZoom(el, 1, false);
    overlay(el, true);
  }

  function toggleToc() {
    if (window.matchMedia && window.matchMedia("(min-width: 1200px)").matches) {
      document.body.classList.toggle("toc-closed");
      return;
    }
    document.body.classList.toggle("toc-open");
  }

  function closeAll() {
    overlay(document.querySelector(".overlay.help"), false);
    overlay(zoomEl(), false);
    document.body.classList.remove("toc-open");
  }

  function bindTocToggle() {
    var button = document.getElementById("toc-toggle");
    if (!button) return;
    button.addEventListener("click", function () {
      toggleToc();
    });
  }

  function bindZoom() {
    var el = zoomEl();
    if (el) {
      el.addEventListener("click", function (event) {
        if (event.target === el) overlay(el, false);
      });
      bindZoomPan(el);
    }
  }

  function toggleHelp() {
    var el = document.querySelector(".overlay.help");
    if (!el) return;
    overlay(el, !el.classList.contains("open"));
  }

  // The note pages pad half a viewport above and below the text so its first
  // and last lines can sit in the middle; progress measures the text, not the
  // padding.
  // Distance from the content box's top to the first heading, set when the
  // note opens; progress counts text, not the gap above it.
  var contentStart = 0;

  function contentPadding() {
    var main = document.querySelector("main");
    if (!main) return { top: 0, bottom: 0 };
    var style = getComputedStyle(main);
    return {
      top: parseFloat(style.paddingTop) || 0,
      bottom: parseFloat(style.paddingBottom) || 0
    };
  }

  function updateProgress() {
    var bar = document.querySelector(".progress-bar");
    if (!bar) return;
    show(bar);
    var pad = contentPadding();
    var start = pad.top + contentStart;
    var max = document.documentElement.scrollHeight - window.innerHeight - start - pad.bottom;
    var pos = window.scrollY - start;
    var ratio = max > 0 ? pos / max : 0;
    ratio = Math.min(1, Math.max(0, ratio));
    bar.style.width = (ratio * 100).toFixed(2) + "%";
  }

  // A note page opens past the top gap, so the title starts at the top edge as
  // before; scrolling up from there reveals the gap and centres the title.
  // The gap is measured from the first heading: a fixed half viewport would
  // leave a note with a tag row and a long title off centre.
  function startPastTopGap() {
    if (location.hash) return;
    var main = document.querySelector("main");
    if (!main) return;
    var pad = contentPadding().top;
    if (pad <= 0 || window.scrollY > 1) return;
    var first = null;
    var headings = main.querySelectorAll(".note-body h1, .note-body h2, article header h1");
    for (var i = 0; i < headings.length; i++) {
      if (headings[i].getClientRects().length) { first = headings[i]; break; }
    }
    if (!first) {
      setScrollTop(Math.max(0, pad - 24));
      return;
    }
    var rect = first.getBoundingClientRect();
    var offset = rect.top + window.scrollY - pad;
    var wanted = Math.max(0, Math.round(window.innerHeight / 2 - rect.height / 2 - offset));
    if (wanted !== pad) {
      main.style.paddingTop = wanted + "px";
      pad = wanted;
    }
    contentStart = offset;
    var header = document.querySelector("header.site");
    var headerH = header ? header.offsetHeight : 0;
    var anchor = main.querySelector("article.note") || first;
    var target = anchor.getBoundingClientRect().top + window.scrollY - headerH - 24;
    setScrollTop(Math.max(0, Math.round(target)));
  }

  function scrollStep() {
    return Math.max(120, Math.round(window.innerHeight * 0.2));
  }

  // d/u and j/k scroll per press and keep scrolling while the key is held. A
  // plain smooth scrollBy restarts its animation on every key repeat, so a
  // held key crawls; gliding toward an accumulated target and switching to a
  // fixed-speed hold on the first repeat keeps both presses and holds smooth.
  var GLIDE_EASE = 0.25;
  var HOLD_SPEED = 1.6; // px per millisecond for d/u
  var LINE_HOLD_SPEED = 0.7; // px per millisecond for j/k
  var glideTarget = null;
  var glideFrame = 0;
  var holdDir = 0;
  var holdSpeed = HOLD_SPEED;
  var holdFrame = 0;
  var holdLast = 0;

  function maxScroll() {
    return Math.max(0, document.documentElement.scrollHeight - window.innerHeight);
  }

  // html{scroll-behavior:smooth} would animate every programmatic scroll, so a
  // per-frame glide call would restart that animation each frame and crawl.
  // "instant" keeps the rAF loop in charge of the motion.
  function setScrollTop(y) {
    window.scrollTo({ top: y, left: 0, behavior: "instant" });
  }

  function glideStep() {
    if (glideTarget == null) {
      glideFrame = 0;
      return;
    }
    var diff = glideTarget - window.scrollY;
    if (Math.abs(diff) <= 1) {
      glideTarget = null;
      glideFrame = 0;
      return;
    }
    setScrollTop(window.scrollY + diff * GLIDE_EASE);
    glideFrame = window.requestAnimationFrame(glideStep);
  }

  function glideBy(delta) {
    var base = glideTarget == null ? window.scrollY : glideTarget;
    glideTarget = Math.min(maxScroll(), Math.max(0, base + delta));
    if (!glideFrame) glideFrame = window.requestAnimationFrame(glideStep);
  }

  function holdStep(now) {
    if (!holdDir) {
      holdFrame = 0;
      return;
    }
    if (!holdLast) holdLast = now;
    var dt = Math.min(now - holdLast, 64);
    holdLast = now;
    setScrollTop(window.scrollY + holdDir * holdSpeed * dt);
    holdFrame = window.requestAnimationFrame(holdStep);
  }

  function startHold(dir, speed) {
    if (holdDir) return;
    holdDir = dir;
    holdSpeed = speed || HOLD_SPEED;
    glideTarget = null;
    holdLast = 0;
    holdFrame = window.requestAnimationFrame(holdStep);
  }

  function stopHold() {
    holdDir = 0;
  }

  function halfPage(down) {
    glideBy((down ? 1 : -1) * Math.round(window.innerHeight / 2));
  }

  function lineScroll(down) {
    glideBy((down ? 1 : -1) * scrollStep());
  }

  // yy: the note's absolute path on disk, shown and copied, like jr's ctrl+g.
  var yArmed = false;
  var yTimer = null;
  var statusTimer = null;

  function notePath() {
    if (!document.body) return "";
    var root = document.body.getAttribute("data-root") || "";
    var rel = document.body.getAttribute("data-rel") || "";
    if (!root || !rel) return "";
    return root.replace(/\/+$/, "") + "/" + rel.replace(/^\/+/, "");
  }

  function toast(text) {
    var el = document.querySelector(".status-toast");
    if (!el) return;
    el.textContent = text;
    show(el);
    if (statusTimer) clearTimeout(statusTimer);
    statusTimer = setTimeout(function () {
      statusTimer = null;
      hide(el);
    }, 3000);
  }

  function legacyCopy(text) {
    var area = document.createElement("textarea");
    area.value = text;
    area.setAttribute("readonly", "");
    area.style.position = "fixed";
    area.style.top = "-1000px";
    document.body.appendChild(area);
    area.select();
    var ok = false;
    try {
      ok = document.execCommand("copy");
    } catch (err) {
      ok = false;
    }
    area.remove();
    if (!ok) throw new Error("copy failed");
  }

  function copyText(text) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      return navigator.clipboard.writeText(text).catch(function () { legacyCopy(text); });
    }
    return new Promise(function (resolve) { legacyCopy(text); resolve(); });
  }

  function copyPath() {
    var full = notePath();
    if (!full) return;
    copyText(full).then(function () {
      toast(full + "  — copied");
    }).catch(function () {
      toast(full + "  — copy failed");
    });
  }

  function yankKey() {
    if (yArmed) {
      yArmed = false;
      if (yTimer) clearTimeout(yTimer);
      yTimer = null;
      copyPath();
      return;
    }
    yArmed = true;
    yTimer = setTimeout(function () {
      yArmed = false;
      yTimer = null;
    }, 700);
  }

  function ignoredTarget(target) {
    if (!target || target.nodeType !== 1) return false;
    if (target.isContentEditable) return true;
    return !!target.closest("input, textarea, select, [contenteditable=''], [contenteditable='true'], .CodeMirror, .cm-editor");
  }

  function paintCurrentHit() {
    for (var i = 0; i < queryHits.length; i++) {
      if (queryHits[i].classList) queryHits[i].classList.toggle("current", i === queryIndex);
    }
    document.dispatchEvent(new CustomEvent("abyss:find", {
      detail: { index: queryIndex, total: queryHits.length }
    }));
  }

  // find replaces the in-note query (the find bar); findStep moves the active
  // hit and keeps the counter event in sync.
  function find(q) {
    unmark();
    if (q) {
      if (document.body) document.body.setAttribute("data-q", q);
      highlightQuery(document);
    }
    paintCurrentHit();
  }

  function findStep(delta) {
    cycleHit(delta);
  }

  function cycleHit(delta) {
    var live = queryHits.filter(function (mark) { return mark.isConnected; });
    queryHits = live;
    if (!live.length) {
      paintCurrentHit();
      return;
    }
    if (queryIndex < 0 || queryIndex >= live.length) queryIndex = 0;
    else queryIndex = (queryIndex + delta + live.length) % live.length;
    paintCurrentHit();
    live[queryIndex].scrollIntoView({ block: "center", behavior: "smooth" });
  }

  function onKey(event) {
    if (event.ctrlKey || event.metaKey || event.altKey) {
      // vim's half-page scroll: ctrl+d down, ctrl+u up.
      if (event.ctrlKey && !event.metaKey && !event.altKey && !zoomOpen() &&
          (event.key === "d" || event.key === "u")) {
        if (event.repeat) startHold(event.key === "d" ? 1 : -1);
        else halfPage(event.key === "d");
        event.preventDefault();
      }
      return;
    }
    if (ignoredTarget(event.target)) return;
    if (zoomOpen() && zoomKey(zoomEl(), event)) {
      event.preventDefault();
      return;
    }
    if (event.key === "y") {
      yankKey();
      event.preventDefault();
      return;
    }

    switch (event.key) {
      case "j":
        if (event.repeat) startHold(1, LINE_HOLD_SPEED);
        else lineScroll(true);
        event.preventDefault();
        break;
      case "k":
        if (event.repeat) startHold(-1, LINE_HOLD_SPEED);
        else lineScroll(false);
        event.preventDefault();
        break;
      case "d":
        if (event.repeat) startHold(1);
        else halfPage(true);
        event.preventDefault();
        break;
      case "u":
        if (event.repeat) startHold(-1);
        else halfPage(false);
        event.preventDefault();
        break;
      case "g":
        window.scrollTo({ top: 0, behavior: "smooth" });
        event.preventDefault();
        break;
      case "G":
        window.scrollTo({ top: document.documentElement.scrollHeight, behavior: "smooth" });
        event.preventDefault();
        break;
      case "t": {
        var toc = document.querySelector("nav.toc");
        if (toc && !toc.hidden) {
          toggleToc();
          event.preventDefault();
        }
        break;
      }
      case "?":
        toggleHelp();
        event.preventDefault();
        break;
      case "Escape":
        closeAll();
        break;
      case "n":
        cycleHit(1);
        event.preventDefault();
        break;
      case "N":
        cycleHit(-1);
        event.preventDefault();
        break;
      case "/": {
        var input = document.querySelector("header .search input[type='search']") ||
          document.querySelector("input[type='search']");
        if (input) {
          event.preventDefault();
          input.focus();
          if (input.select) input.select();
        }
        break;
      }
      default:
        break;
    }
  }

  function queryTokens() {
    var raw = document.body ? (document.body.getAttribute("data-q") || "") : "";
    var seen = Object.create(null);
    return raw.trim().split(/\s+/).filter(function (token) {
      var key = token.toLowerCase();
      if (!token || seen[key]) return false;
      seen[key] = true;
      return true;
    });
  }

  function escapeRegExp(text) {
    return text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  }

  function highlightQuery(scope) {
    queryHits = [];
    queryIndex = -1;
    var tokens = queryTokens();
    var bodies = bodyRoots(scope);
    bodies.forEach(function (body) {
      var old = body.querySelector(".viewer-status");
      if (old) old.remove();
    });
    if (!tokens.length || !bodies.length) return;

    var lower = tokens.map(function (token) { return token.toLowerCase(); });
    // Longest token first so "catalog" wins over "cat" inside the same text.
    var alternation = tokens.slice().sort(function (a, b) { return b.length - a.length; });
    var pattern = new RegExp("(" + alternation.map(escapeRegExp).join("|") + ")", "gi");

    function accepts(node) {
      var parent = node.parentNode;
      if (!parent || !parent.closest) return false;
      if (parent.closest("pre, code, script, style, mark, .mermaid-error")) return false;
      var value = node.nodeValue;
      if (!value || !value.trim()) return false;
      var lowered = value.toLowerCase();
      return lower.some(function (token) { return lowered.indexOf(token) >= 0; });
    }

    var found = 0;
    bodies.forEach(function (body) {
      var walker = document.createTreeWalker(body, NodeFilter.SHOW_TEXT, {
        acceptNode: function (node) {
          return accepts(node) ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_REJECT;
        }
      });
      var nodes = [];
      var node;
      while ((node = walker.nextNode())) nodes.push(node);

      nodes.forEach(function (text) {
        var value = text.nodeValue;
        var fragment = document.createDocumentFragment();
        var last = 0;
        var match;
        pattern.lastIndex = 0;
        while ((match = pattern.exec(value))) {
          if (!match[0].length) {
            pattern.lastIndex++;
            continue;
          }
          if (match.index > last) {
            fragment.appendChild(document.createTextNode(value.slice(last, match.index)));
          }
          var mark = document.createElement("mark");
          mark.textContent = match[0];
          fragment.appendChild(mark);
          last = match.index + match[0].length;
          found++;
        }
        if (last < value.length) {
          fragment.appendChild(document.createTextNode(value.slice(last)));
        }
        text.parentNode.replaceChild(fragment, text);
      });
    });

    if (!found) {
      var status = document.createElement("p");
      status.className = "viewer-status";
      status.setAttribute("role", "status");
      status.textContent = "no match for \u201c" + tokens.join(" ") + "\u201d";
      bodies[0].appendChild(status);
      return;
    }

    queryHits = Array.prototype.slice.call(document.querySelectorAll(".note-body mark"));
    queryIndex = 0;
    paintCurrentHit();
    queryHits[0].scrollIntoView({ block: "center" });
  }

  // Clearing the search box removes the in-note marks again, so a deleted
  // query does not leave the note looking selected.
  function unmark() {
    var marks = document.querySelectorAll(".note-body mark");
    var parents = [];
    Array.prototype.forEach.call(marks, function (mark) {
      var parent = mark.parentNode;
      if (!parent) return;
      parent.replaceChild(document.createTextNode(mark.textContent), mark);
      if (parents.indexOf(parent) < 0) parents.push(parent);
    });
    // Replacing a mark leaves the surrounding text in separate nodes; without
    // this merge a later, longer query ("n" then "nvim") cannot match across
    // the seam and reports zero hits.
    parents.forEach(function (parent) { parent.normalize(); });
    Array.prototype.forEach.call(document.querySelectorAll(".note-body .viewer-status"), function (status) {
      status.remove();
    });
    queryHits = [];
    queryIndex = -1;
    if (document.body) document.body.setAttribute("data-q", "");
  }

  function initGlobals() {
    if (globalsReady) return;
    globalsReady = true;

    var ticking = false;
    function onScroll() {
      if (ticking) return;
      ticking = true;
      window.requestAnimationFrame(function () {
        ticking = false;
        updateProgress();
        updateActiveToc();
      });
    }

    window.addEventListener("scroll", onScroll, { passive: true });
    window.addEventListener("resize", function () {
      updateProgress();
      updateActiveToc();
    });
    document.addEventListener("keydown", onKey);
    document.addEventListener("keyup", function (event) {
      if (event.key === "d" || event.key === "u" || event.key === "j" || event.key === "k") stopHold();
    });
    window.addEventListener("blur", stopHold);
    bindZoom();
    bindTocToggle();
    var help = document.querySelector(".overlay.help");
    overlay(help, false);
    if (help) {
      help.addEventListener("click", function (event) {
        if (event.target === help) overlay(help, false);
      });
    }
    overlay(zoomEl(), false);
    updateProgress();

    if (window.matchMedia) {
      var media = window.matchMedia("(prefers-color-scheme: dark)");
      var onChange = function () { rerenderMermaid(); };
      if (media.addEventListener) media.addEventListener("change", onChange);
      else if (media.addListener) media.addListener(onChange);
      document.addEventListener("abyss:theme", onChange);
    }
  }

  function syncToast() {
    var body = document.body;
    if (!body) return;
    var at = body.getAttribute("data-sync-at") || "";
    var state = body.getAttribute("data-sync-state") || "";
    var err = body.getAttribute("data-sync-err") || "";
    if (err) toast("sync failed: " + err);
    else if (at) toast("synced " + at);
    else if (state && state !== "idle") toast("syncing…");
  }

  function enhance(root) {
    if (root !== document && (!root || root.nodeType !== 1)) root = document;
    initGlobals();

    var marker = markerFor(root);
    if (marker.getAttribute("data-abyss-enhanced") === "1") return;
    marker.setAttribute("data-abyss-enhanced", "1");

    cleanupObservers(root);
    var bodies = bodyRoots(root);
    assignHeadingIds(bodies);
    buildToc(root);
    highlightCode(root);
    setupMermaid(root);
    highlightQuery(root);
    if (root === document) {
      if (document.body && document.body.classList.contains("note-page")) {
        startPastTopGap();
        updateProgress();
      }
      syncToast();
    }
  }

  function refreshNotePage() {
    if (!document.body || !document.body.classList.contains("note-page")) return;
    buildToc(document);
    startPastTopGap();
    updateProgress();
  }

  window.abyssViewer = { enhance: enhance, retheme: rerenderMermaid, unmark: unmark, find: find, findStep: findStep, refreshNotePage: refreshNotePage };

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", function () { enhance(document); });
  } else {
    enhance(document);
  }
})();
