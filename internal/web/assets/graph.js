/* Note–tag graph. Bipartite: notes and tags are nodes, membership is an edge.
   Plain canvas force simulation; no dependency, no document writes. */
(function () {
  "use strict";

  var canvas = document.getElementById("graph-canvas");
  if (!canvas) return;
  var isVault = !!document.getElementById("vault-app");
  var status = document.getElementById("graph-status");
  var ctx = canvas.getContext("2d");
  var nodes = [];
  var links = [];
  var byId = {};
  var scale = 1;
  var tx = 0;
  var ty = 0;
  var dragging = null;
  var panning = null;
  var downAt = null;
  var moved = false;
  var hovered = null;
  var focusTag = new URLSearchParams(location.search).get("tag") || "";

  function authorQS() {
    var a = document.body.getAttribute("data-author");
    return a ? "?author=" + encodeURIComponent(a) : "";
  }
  var selected = null;
  var alpha = 1;

  function cssVar(name, fallback) {
    var v = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
    return v || fallback;
  }
  var colors = {
    note: cssVar("--lavender", "#7287fd"),
    agent: cssVar("--blue", "#1e66f5"),
    tag: cssVar("--mauve", "#8839ef"),
    edge: cssVar("--overlay0", "#9ca0b0"),
    text: cssVar("--text", "#4c4f69"),
    dim: cssVar("--overlay0", "#9ca0b0")
  };

  function resize() {
    var dpr = window.devicePixelRatio || 1;
    canvas.width = Math.floor(canvas.clientWidth * dpr);
    canvas.height = Math.floor(canvas.clientHeight * dpr);
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  }
  window.addEventListener("resize", resize);
  resize();

  var frameStarted = false;
  function startFrame() {
    if (frameStarted) return;
    frameStarted = true;
    requestAnimationFrame(frame);
  }

  function setData(data) {
    byId = {};
    selected = null;
    focusTag = new URLSearchParams(location.search).get("tag") || "";
    resize();
    if (data && data.truncated) {
      nodes = [];
      links = [];
      status.textContent = "graph too large to render (more than 2000 nodes)";
      return;
    }
    nodes = (data && data.nodes) || [];
    links = (data && data.links) || [];
    var w = canvas.clientWidth || 900;
    var h = canvas.clientHeight || 600;
    nodes.forEach(function (n, i) {
      n.x = w / 2 + Math.cos(i) * Math.min(w, h) * 0.35;
      n.y = h / 2 + Math.sin(i) * Math.min(w, h) * 0.35;
      n.vx = 0;
      n.vy = 0;
      byId[n.id] = n;
    });
    scale = 1;
    tx = 0;
    ty = 0;
    alpha = 1;
    var noteCount = nodes.filter(function (n) { return n.kind === "note"; }).length;
    var tagCount = nodes.length - noteCount;
    status.textContent = noteCount + " notes · " + tagCount + " tags" +
      (focusTag ? " · focusing " + focusTag : "");
    if (focusTag && byId["tag:" + focusTag]) selected = byId["tag:" + focusTag];
    updatePanel();
    startFrame();
  }

  function load() {
    if (isVault) return;
    var author = document.body.getAttribute("data-author");
    fetch("/graph.json" + (author ? "?author=" + encodeURIComponent(author) : ""))
      .then(function (r) { return r.ok ? r.json() : Promise.reject(new Error("http " + r.status)); })
      .then(setData)
      .catch(function (err) {
        status.textContent = "could not load graph: " + err.message;
      });
  }

  window.abyssGraph = { setData: setData };

  function step() {
    var w = canvas.clientWidth || 900;
    var h = canvas.clientHeight || 600;
    var cx = w / 2;
    var cy = h / 2;
    for (var i = 0; i < nodes.length; i++) {
      var a = nodes[i];
      a.vx += (cx - a.x) * 0.0015;
      a.vy += (cy - a.y) * 0.0015;
      for (var j = i + 1; j < nodes.length; j++) {
        var b = nodes[j];
        var dx = a.x - b.x;
        var dy = a.y - b.y;
        var d2 = dx * dx + dy * dy;
        if (d2 < 1) { dx = Math.random() - 0.5; dy = Math.random() - 0.5; d2 = 1; }
        if (d2 > 40000) continue;
        var f = 900 / d2;
        var d = Math.sqrt(d2);
        a.vx += (dx / d) * f;
        a.vy += (dy / d) * f;
        b.vx -= (dx / d) * f;
        b.vy -= (dy / d) * f;
      }
    }
    for (var k = 0; k < links.length; k++) {
      var s = byId[links[k].source];
      var t = byId[links[k].target];
      if (!s || !t) continue;
      var dx2 = t.x - s.x;
      var dy2 = t.y - s.y;
      var dist = Math.sqrt(dx2 * dx2 + dy2 * dy2) || 1;
      var force = (dist - 70) * 0.012;
      s.vx += (dx2 / dist) * force;
      s.vy += (dy2 / dist) * force;
      t.vx -= (dx2 / dist) * force;
      t.vy -= (dy2 / dist) * force;
    }
    for (var m = 0; m < nodes.length; m++) {
      var n = nodes[m];
      if (n === dragging) continue;
      n.vx *= 0.85;
      n.vy *= 0.85;
      n.x += n.vx * alpha;
      n.y += n.vy * alpha;
    }
    if (alpha > 0.08) alpha *= 0.995;
  }

  function neighborhood(node) {
    if (!node) return null;
    var set = {};
    set[node.id] = true;
    links.forEach(function (l) {
      if (l.source === node.id) set[l.target] = true;
      if (l.target === node.id) set[l.source] = true;
    });
    return set;
  }

  function focusNode() {
    if (selected) return selected;
    if (!focusTag) return null;
    return byId["tag:" + focusTag] || null;
  }

  function focused() {
    var node = focusNode();
    if (!node) return null;
    var set = neighborhood(node);
    // A focused tag also lights the sibling tags of its notes.
    if (node.kind === "tag") {
      links.forEach(function (l) {
        if (l.target === node.id) {
          links.forEach(function (l2) {
            if (l2.source === l.source) set[l2.target] = true;
          });
        }
      });
    }
    return set;
  }

  function updatePanel() {
    var panel = document.getElementById("graph-panel");
    var label = document.getElementById("graph-panel-label");
    if (!panel || !label) return;
    var node = focusNode();
    if (!node) {
      panel.hidden = true;
      return;
    }
    if (node.kind === "tag") {
      label.textContent = "tag " + node.label + " · " + (node.count || 0) + ((node.count || 0) === 1 ? " note" : " notes");
      panel.href = isVault ? "/vault/tags/" + encodeURIComponent(node.label) : "/tags/" + encodeURIComponent(node.label);
    } else {
      label.textContent = node.label;
      panel.href = isVault ? "/vault/n/" + node.rel : "/n/" + node.rel + authorQS();
    }
    panel.hidden = false;
  }

  function radius(n) {
    if (n.kind === "tag") return 3 + Math.sqrt(n.count || 1) * 1.9;
    return 4;
  }

  function draw() {
    var w = canvas.clientWidth;
    var h = canvas.clientHeight;
    ctx.clearRect(0, 0, w, h);
    var focus = focused();
    var focusId = focusNode() ? focusNode().id : null;
    ctx.save();
    ctx.translate(tx, ty);
    ctx.scale(scale, scale);

    ctx.strokeStyle = colors.edge;
    ctx.globalAlpha = focus ? 0.1 : 0.35;
    ctx.lineWidth = 1 / scale;
    links.forEach(function (l) {
      var s = byId[l.source];
      var t = byId[l.target];
      if (!s || !t) return;
      var touchesFocus = focusId && (l.source === focusId || l.target === focusId);
      var inside = !focus || (focus[l.source] && focus[l.target]);
      if (!inside) return;
      ctx.globalAlpha = touchesFocus ? 0.8 : 0.3;
      ctx.beginPath();
      ctx.moveTo(s.x, s.y);
      ctx.lineTo(t.x, t.y);
      ctx.stroke();
    });
    ctx.globalAlpha = 1;

    nodes.forEach(function (n) {
      var dim = focus && !focus[n.id];
      var r = radius(n);
      ctx.beginPath();
      ctx.arc(n.x, n.y, r, 0, Math.PI * 2);
      ctx.fillStyle = n.kind === "tag" ? colors.tag : (n.author === "agent" ? colors.agent : colors.note);
      ctx.globalAlpha = dim ? 0.18 : 1;
      ctx.fill();
      if (n === hovered) {
        ctx.lineWidth = 2 / scale;
        ctx.strokeStyle = colors.text;
        ctx.stroke();
      }
      var showLabel = n.kind === "tag" && (
        focusTag === n.label || n === hovered || scale > 1.15 || (n.count || 0) >= 5 ||
        (focus && focus[n.id])
      );
      if (showLabel && (!dim || focusTag === n.label)) {
        ctx.globalAlpha = dim ? 0.35 : 0.9;
        ctx.fillStyle = colors.text;
        ctx.font = (10 / scale) + "px ui-monospace, monospace";
        ctx.fillText(n.label, n.x + r + 3, n.y + 3);
      }
    });
    ctx.restore();
  }

  function frame() {
    step();
    draw();
    requestAnimationFrame(frame);
  }

  function world(evt) {
    var rect = canvas.getBoundingClientRect();
    return {
      x: (evt.clientX - rect.left - tx) / scale,
      y: (evt.clientY - rect.top - ty) / scale
    };
  }

  function pick(p) {
    var best = null;
    var bestD = Infinity;
    nodes.forEach(function (n) {
      var dx = n.x - p.x;
      var dy = n.y - p.y;
      var d = Math.sqrt(dx * dx + dy * dy);
      if (d < radius(n) + 4 / scale && d < bestD) {
        best = n;
        bestD = d;
      }
    });
    return best;
  }

  canvas.addEventListener("mousedown", function (evt) {
    var p = world(evt);
    var n = pick(p);
    downAt = {x: evt.clientX, y: evt.clientY};
    moved = false;
    if (n) dragging = n;
    else panning = {x: evt.clientX - tx, y: evt.clientY - ty};
  });
  canvas.addEventListener("mousemove", function (evt) {
    if (downAt) {
      var mdx = evt.clientX - downAt.x;
      var mdy = evt.clientY - downAt.y;
      if (mdx * mdx + mdy * mdy > 16) moved = true;
    }
    var p = world(evt);
    hovered = dragging || pick(p);
    canvas.style.cursor = hovered ? "pointer" : "grab";
    if (dragging) {
      dragging.x = p.x;
      dragging.y = p.y;
      dragging.vx = dragging.vy = 0;
    } else if (panning) {
      tx = evt.clientX - panning.x;
      ty = evt.clientY - panning.y;
    }
  });
  window.addEventListener("mouseup", function () {
    dragging = null;
    panning = null;
  });
  canvas.addEventListener("wheel", function (evt) {
    evt.preventDefault();
    var rect = canvas.getBoundingClientRect();
    var px = evt.clientX - rect.left;
    var py = evt.clientY - rect.top;
    // Keep the point under the pointer fixed while zooming.
    var wx = (px - tx) / scale;
    var wy = (py - ty) / scale;
    var factor = evt.deltaY < 0 ? 1.1 : 0.9;
    var next = Math.min(4, Math.max(0.15, scale * factor));
    scale = next;
    tx = px - wx * scale;
    ty = py - wy * scale;
  }, {passive: false});
  canvas.addEventListener("click", function (evt) {
    if (moved) {
      moved = false;
      return;
    }
    var p = world(evt);
    var n = pick(p);
    selected = n || null;
    var base = isVault ? "/vault/graph" : "/graph";
    if (selected && selected.kind === "tag") {
      var q = new URLSearchParams(location.search);
      q.set("tag", selected.label);
      history.replaceState(null, "", base + "?" + q.toString());
    } else if (!selected) {
      history.replaceState(null, "", base);
    }
    updatePanel();
  });

  canvas.addEventListener("dblclick", function (evt) {
    var p = world(evt);
    var n = pick(p);
    if (!n) return;
    var target = n.kind === "tag"
      ? (isVault ? "/vault/tags/" : "/tags/") + encodeURIComponent(n.label) + (isVault ? "" : authorQS())
      : (isVault ? "/vault/n/" : "/n/") + n.rel + (isVault ? "" : authorQS());
    if (isVault && window.abyssVaultGo) window.abyssVaultGo(target);
    else location.href = target;
  });

  document.addEventListener("keydown", function (evt) {
    if (evt.key !== "Escape" || !selected) return;
    selected = null;
    history.replaceState(null, "", isVault ? "/vault/graph" : "/graph");
    updatePanel();
  });

  var save = document.getElementById("graph-save");
  if (save) {
    save.addEventListener("click", function () {
      var a = document.createElement("a");
      a.download = "abyss-graph.png";
      a.href = canvas.toDataURL("image/png");
      a.click();
    });
  }

  load();
})();
