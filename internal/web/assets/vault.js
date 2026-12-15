/* Private vault: WebCrypto unlock plus list, note view and editor pages.
   Pages are routed client-side so the derived key stays in tab memory only. */
(function () {
  "use strict";

  var CHECK = "abyss-vault-check-v1";
  var AAD_PREFIX = "abyss-private-v1:";
  var enc = new TextEncoder();
  var dec = new TextDecoder();
  var state = {
    key: null, meta: null, list: [], cache: {}, filterTag: "",
    current: null, viewing: null, moveRel: "", routeSeq: 0
  };

  function $(id) { return document.getElementById(id); }

  function showError(message) {
    var authErr = $("vault-auth-error");
    var locked = $("vault-auth") && !$("vault-auth").hidden;
    if (authErr) {
      authErr.textContent = locked ? (message || "") : "";
      authErr.hidden = !(locked && message);
    }
    if (!locked && message) notice(message, null, 5000);
  }

  var noticeTimer = 0;

  function notice(text, links, duration) {
    var el = document.querySelector(".status-toast");
    if (!el) return;
    el.textContent = "";
    el.appendChild(document.createTextNode(text));
    (links || []).forEach(function (link) {
      var a = document.createElement("a");
      a.href = link.href;
      a.textContent = link.label;
      el.appendChild(document.createTextNode(" "));
      el.appendChild(a);
    });
    el.hidden = false;
    el.style.display = "";
    if (noticeTimer) clearTimeout(noticeTimer);
    var ms = duration || (links && links.length ? 6000 : 3000);
    noticeTimer = setTimeout(function () {
      noticeTimer = 0;
      el.hidden = true;
      el.style.display = "none";
    }, ms);
  }

  function clearNotice() {
    if (noticeTimer) { clearTimeout(noticeTimer); noticeTimer = 0; }
    var el = document.querySelector(".status-toast");
    if (el) { el.textContent = ""; el.hidden = true; el.style.display = "none"; }
  }

  function b64(buf) {
    var bytes = new Uint8Array(buf);
    var s = "";
    for (var i = 0; i < bytes.length; i++) s += String.fromCharCode(bytes[i]);
    return btoa(s);
  }

  function unb64(str) {
    var raw = atob(str);
    var out = new Uint8Array(raw.length);
    for (var i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
    return out;
  }

  function randomBytes(n) {
    var b = new Uint8Array(n);
    crypto.getRandomValues(b);
    return b;
  }

  function randomID() {
    var b = randomBytes(16);
    var hex = "";
    for (var i = 0; i < b.length; i++) hex += b[i].toString(16).padStart(2, "0");
    return hex;
  }

  function api(method, url, body) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    return fetch(url, opts).then(function (res) {
      return res.text().then(function (text) {
        var data = null;
        try { data = text ? JSON.parse(text) : null; } catch (e) {}
        if (!res.ok) {
          var msg = data && data.error ? data.error : ("request failed (" + res.status + ")");
          var err = new Error(msg);
          err.status = res.status;
          throw err;
        }
        return data;
      });
    });
  }

  function deriveKey(passphrase, meta) {
    return crypto.subtle.importKey("raw", enc.encode(passphrase), "PBKDF2", false, ["deriveKey"])
      .then(function (base) {
        return crypto.subtle.deriveKey(
          { name: "PBKDF2", salt: unb64(meta.salt), iterations: meta.iter, hash: "SHA-256" },
          base,
          { name: "AES-GCM", length: 256 },
          false,
          ["encrypt", "decrypt"]
        );
      });
  }

  function aad(id) { return enc.encode(AAD_PREFIX + id); }

  function encryptObject(key, obj, id) {
    var iv = randomBytes(12);
    return crypto.subtle.encrypt(
      { name: "AES-GCM", iv: iv, additionalData: aad(id) },
      key,
      enc.encode(JSON.stringify(obj))
    ).then(function (ct) {
      return { v: 1, nonce: b64(iv), ct: b64(ct) };
    });
  }

  function decryptEnvelope(key, envelope, id) {
    return crypto.subtle.decrypt(
      { name: "AES-GCM", iv: unb64(envelope.nonce), additionalData: aad(id) },
      key,
      unb64(envelope.ct)
    ).then(function (plain) {
      return JSON.parse(dec.decode(plain));
    });
  }

  function clearPasswords() {
    ["setup-pass", "setup-confirm", "unlock-pass", "change-old", "change-new", "change-confirm"].forEach(function (id) {
      var el = $(id);
      if (el) el.value = "";
    });
  }

  function parsePath() {
    var p = window.location.pathname.replace(/\/+$/, "");
    if (p === "/vault/new") return { view: "new" };
    var m = p.match(/^\/vault\/n\/([0-9a-f]{32})(\/edit)?$/);
    if (m) return { view: m[2] ? "edit" : "note", id: m[1] };
    return { view: "list" };
  }

  function go(path, replace) {
    if (replace && window.history.replaceState) window.history.replaceState(null, "", path);
    else if (window.history.pushState) window.history.pushState(null, "", path);
    else window.location.href = path;
    renderRoute();
  }

  function hideAllViews() {
    ["vault-list-view", "vault-note-view", "vault-edit-view"].forEach(function (id) {
      if ($(id)) $(id).hidden = true;
    });
  }

  function updateChrome(view) {
    var editing = view === "edit" || view === "new";
    var noteView = view === "note";
    document.body.classList.toggle("editor-page", editing);
    document.body.classList.toggle("note-page", noteView);
    document.body.classList.toggle("toc-closed", noteView);
    if (!noteView) {
      var main = document.querySelector("main");
      if (main) main.style.paddingTop = "";
    }
    if ($("vault-new")) $("vault-new").hidden = view !== "list";
    if ($("vault-change-pass")) {
      var changeOpen = $("vault-change") && !$("vault-change").hidden;
      $("vault-change-pass").hidden = view !== "list" || changeOpen;
    }
    if ($("vault-note-actions")) $("vault-note-actions").hidden = view !== "note";
    if ($("vault-edit-actions")) $("vault-edit-actions").hidden = !editing;
    if ($("vault-lock")) $("vault-lock").hidden = false;
  }

  function showAuth(mode) {
    hideAllViews();
    if ($("vault-main")) $("vault-main").hidden = true;
    if ($("vault-auth")) $("vault-auth").hidden = false;
    if ($("vault-setup")) $("vault-setup").hidden = mode !== "setup";
    if ($("vault-unlock")) $("vault-unlock").hidden = mode !== "unlock";
    document.body.classList.remove("editor-page", "note-page", "toc-closed");
    var mainEl = document.querySelector("main");
    if (mainEl) mainEl.style.paddingTop = "";
    ["vault-new", "vault-change-pass", "vault-note-actions", "vault-edit-actions", "vault-lock"].forEach(function (id) {
      if ($(id)) $(id).hidden = true;
    });
    var input = $(mode === "setup" ? "setup-pass" : "unlock-pass");
    if (input) window.requestAnimationFrame(function () { input.focus(); });
  }

  function showMain() {
    if ($("vault-auth")) $("vault-auth").hidden = true;
    if ($("vault-main")) $("vault-main").hidden = false;
  }

  function showView(name, chromeView) {
    hideAllViews();
    var el = $("vault-" + name + "-view");
    if (el) el.hidden = false;
    updateChrome(chromeView || name);
  }

  function clearPlaintext() {
    state.current = null;
    state.viewing = null;
    state.list = [];
    state.cache = {};
    if ($("vault-list")) $("vault-list").textContent = "";
    if ($("vault-tag-strip")) $("vault-tag-strip").textContent = "";
    if ($("vault-note-title")) $("vault-note-title").textContent = "";
    if ($("vault-note-meta")) $("vault-note-meta").textContent = "";
    if ($("vault-note-body")) $("vault-note-body").innerHTML = "";
    if ($("title")) $("title").value = "";
    if (window.abyssEditor && window.abyssEditor.set) window.abyssEditor.set("");
    if (window.abyssEditor && window.abyssEditor.markClean) window.abyssEditor.markClean();
    if (window.abyssTags && window.abyssTags.set) window.abyssTags.set([]);
    if ($("preview")) $("preview").innerHTML = "";
    clearNotice();
    showError("");
    clearPasswords();
  }

  function lock() {
    state.key = null;
    clearPlaintext();
    showAuth(state.meta ? "unlock" : "setup");
  }

  function loadMeta() {
    return api("GET", "/vault/meta").then(function (data) {
      if (!data.exists) {
        state.meta = null;
        showAuth("setup");
        return false;
      }
      state.meta = data.meta;
      showAuth("unlock");
      return true;
    });
  }

  function blobToNote(id, blob) {
    var size = blob ? blob.size : 0;
    return api("GET", "/vault/notes/" + id).then(function (data) {
      return decryptEnvelope(state.key, data.envelope, id).then(function (payload) {
        var note = {
          id: id, prev: data.prev, size: size,
          title: payload.title || "", tags: payload.tags || [],
          body: payload.body || "", created: payload.created || "",
          updated: payload.updated || "", broken: false
        };
        state.cache[id] = note;
        return note;
      }).catch(function () {
        return { id: id, prev: data.prev, size: size, broken: true, title: "(unreadable)", tags: [], body: "", created: "", updated: "" };
      });
    }).catch(function () {
      if (blob && blob.prev) {
        return { id: id, prev: blob.prev, size: size, broken: true, title: "(unreadable)", tags: [], body: "", created: "", updated: "" };
      }
      throw new Error("could not load private note");
    });
  }

  function loadList() {
    return api("GET", "/vault/notes").then(function (blobs) {
      return Promise.all((blobs || []).map(function (blob) {
        if (state.cache[blob.id]) return state.cache[blob.id];
        return blobToNote(blob.id, blob).catch(function () {
          return { id: blob.id, prev: blob.prev || "", size: blob.size || 0, broken: true, title: "(unreadable)", tags: [], body: "", created: "", updated: "" };
        });
      }));
    }).then(function (notes) {
      notes.sort(function (a, b) {
        return String(b.updated).localeCompare(String(a.updated));
      });
      state.list = notes;
      return notes;
    });
  }

  function loadNote(id) {
    if (state.cache[id]) return Promise.resolve(state.cache[id]);
    return api("GET", "/vault/notes/" + id).then(function (data) {
      return decryptEnvelope(state.key, data.envelope, id).then(function (payload) {
        var note = {
          id: id, prev: data.prev, title: payload.title || "",
          tags: payload.tags || [], body: payload.body || "",
          created: payload.created || "", updated: payload.updated || "",
          broken: false
        };
        state.cache[id] = note;
        return note;
      }).catch(function () {
        throw new Error("this note cannot be decrypted (corrupt or wrong key)");
      });
    }).catch(function (err) {
      if (err.status === 404) return null;
      throw err;
    });
  }

  function renderTagStrip() {
    var strip = $("vault-tag-strip");
    if (!strip) return;
    strip.textContent = "";
    var counts = {};
    state.list.forEach(function (note) {
      if (note.broken) return;
      note.tags.forEach(function (tag) {
        counts[tag] = (counts[tag] || 0) + 1;
      });
    });
    Object.keys(counts).sort(function (a, b) {
      return counts[b] - counts[a] || a.localeCompare(b);
    }).forEach(function (tag) {
      var a = document.createElement("a");
      a.className = "tag" + (state.filterTag === tag ? " pinned" : "");
      a.href = "#";
      a.textContent = tag + " ";
      var count = document.createElement("span");
      count.className = "count";
      count.textContent = counts[tag];
      a.appendChild(count);
      a.addEventListener("click", function (ev) {
        ev.preventDefault();
        state.filterTag = state.filterTag === tag ? "" : tag;
        renderTagStrip();
        renderList();
      });
      strip.appendChild(a);
    });
    var row = strip.parentElement;
    if (row) row.hidden = Object.keys(counts).length === 0;
  }

  function renderList() {
    var list = $("vault-list");
    if (!list) return;
    list.textContent = "";
    var shown = 0;
    state.list.forEach(function (note) {
      if (state.filterTag && (!note.tags || note.tags.indexOf(state.filterTag) === -1)) return;
      shown++;
      var li = document.createElement("li");
      var a = document.createElement("a");
      a.href = "/vault/n/" + note.id;
      a.textContent = note.title;
      a.addEventListener("click", function (ev) {
        ev.preventDefault();
        if (note.broken) {
          showError("This note cannot be decrypted (corrupt or wrong key).");
          return;
        }
        go("/vault/n/" + note.id);
      });
      li.appendChild(a);

      note.tags.forEach(function (tag) {
        var chip = document.createElement("span");
        chip.className = "tag";
        chip.textContent = tag;
        li.appendChild(chip);
      });

      var meta = document.createElement("span");
      meta.className = "meta";
      if (note.broken) {
        meta.textContent = note.id + " · " + (note.size || 0) + " bytes · unreadable";
        li.appendChild(meta);
        if (note.prev) {
          var del = document.createElement("button");
          del.type = "button";
          del.className = "tag";
          del.textContent = "delete";
          del.addEventListener("click", function (ev) {
            ev.preventDefault();
            if (!confirm("delete unreadable vault note " + note.id + "?")) return;
            api("POST", "/vault/notes/" + note.id + "/delete", { prev: note.prev }).then(function () {
              delete state.cache[note.id];
              return loadList().then(function () { renderTagStrip(); renderList(); });
            }).catch(function (err) {
              showError(err.message);
            });
          });
          li.appendChild(del);
        }
      } else {
        meta.textContent = "private · updated " + (note.updated || "").slice(0, 16).replace("T", " ");
        li.appendChild(meta);
      }
      list.appendChild(li);
    });
    if ($("vault-empty")) {
      $("vault-empty").hidden = shown !== 0;
      $("vault-empty").textContent = state.filterTag ? "No matching private notes." : "No private notes yet.";
    }
    if ($("vault-count")) {
      $("vault-count").textContent = shown
        ? (shown === state.list.length ? shown + " private notes" : shown + " of " + state.list.length + " private notes")
        : "";
    }
  }

  function snippetFor(line, tokens, limit) {
    var lower = line.toLowerCase();
    var pos = -1;
    tokens.forEach(function (tok) {
      var i = lower.indexOf(tok);
      if (i >= 0 && (pos < 0 || i < pos)) pos = i;
    });
    if (pos < 0) pos = 0;
    if (line.length <= limit) return line.trim();
    var start = Math.max(0, pos - Math.floor(limit / 2));
    if (start > line.length - limit) start = line.length - limit;
    return line.slice(start, start + limit).trim();
  }

  function vaultNoteMatches(note, q) {
    var tokens = q.toLowerCase().trim().split(/\s+/).filter(Boolean);
    if (!tokens.length) return [];
    var title = note.title || "";
    var body = note.body || "";
    var haystack = (title + " " + body).toLowerCase();
    if (!tokens.every(function (tok) { return haystack.indexOf(tok) >= 0; })) return [];
    var lines = body.split("\n");
    var matches = [];
    var totalHits = 0;
    var phrase = tokens.join(" ");
    var anyTitle = tokens.some(function (tok) { return title.toLowerCase().indexOf(tok) >= 0; });
    var score = (anyTitle ? 10 : 0) + (haystack.indexOf(phrase) >= 0 ? 5 : 0);
    lines.forEach(function (line) {
      var l = line.toLowerCase();
      var hit = tokens.some(function (tok) { return l.indexOf(tok) >= 0; });
      if (!hit) return;
      tokens.forEach(function (tok) {
        var idx = 0;
        while ((idx = l.indexOf(tok, idx)) >= 0) { totalHits++; idx += tok.length; }
      });
      if (matches.length < 10) {
        matches.push({ line: matches.length + 1, snippet: snippetFor(line, tokens, 200) });
      }
    });
    // recompute real line numbers
    matches = [];
    for (var i = 0; i < lines.length && matches.length < 10; i++) {
      var lineLower = lines[i].toLowerCase();
      if (tokens.some(function (tok) { return lineLower.indexOf(tok) >= 0; })) {
        matches.push({ line: i + 1, snippet: snippetFor(lines[i], tokens, 200) });
      }
    }
    score += Math.min(totalHits * 2, 20);
    return [{ note: note, score: score, matches: matches }];
  }

  function renderVaultSearch(q) {
    var home = $("page-search");
    var browse = $("page-browse");
    var results = $("page-search-results");
    var status = $("page-search-status");
    if (!home || !browse || !results || !status) return;
    if (!q.trim()) { restoreBrowse(); return; }
    home.hidden = false;
    browse.hidden = true;
    var notes = state.list.filter(function (n) { return !n.broken; });
    var hits = [];
    notes.forEach(function (n) { hits = hits.concat(vaultNoteMatches(n, q)); });
    hits.sort(function (a, b) {
      if (b.score !== a.score) return b.score - a.score;
      return String(b.note.updated).localeCompare(String(a.note.updated));
    });
    results.textContent = "";
    if (!hits.length) {
      status.textContent = "No matches.";
      return;
    }
    status.textContent = hits.length + ' note(s) for \u201c' + q + '\u201d';
    var tokens = abyssTokens ? abyssTokens(q) : q.split(/\s+/).filter(Boolean);
    var urlFor = function (id) { return "/vault/n/" + id; };
    hits.forEach(function (hit) {
      var vnote = {
        rel: hit.note.id, title: hit.note.title, tags: hit.note.tags,
        matches: hit.matches
      };
      results.appendChild(abyssSearchArticle(vnote, q, tokens, urlFor));
    });
  }

  function restoreBrowse() {
    var home = $("page-search");
    var browse = $("page-browse");
    var results = $("page-search-results");
    var status = $("page-search-status");
    if (home) home.hidden = true;
    if (browse) browse.hidden = false;
    if (results) results.textContent = "";
    if (status) status.textContent = "";
  }

  function vaultSearchDebounced() {
    if (!state.key) return;
    var input = document.querySelector("header.site form.search input[name='q']");
    var q = input ? input.value.trim() : "";
    if (!q) { restoreBrowse(); return; }
    loadList().then(function () {
      if (input.value.trim() !== q) return;
      renderVaultSearch(q);
    }).catch(function (err) { showError(err.message); });
  }

  function renderNote(note) {
    state.viewing = note;
    showView("note", "note");
    var titleEl = $("vault-note-title");
    var metaEl = $("vault-note-meta");
    titleEl.textContent = note.title;
    metaEl.textContent = "";
    note.tags.forEach(function (tag) {
      var chip = document.createElement("span");
      chip.className = "tag";
      chip.textContent = tag;
      metaEl.appendChild(chip);
      metaEl.appendChild(document.createTextNode(" "));
    });
    var stamp = document.createElement("span");
    stamp.textContent = "· updated " + (note.updated || "").slice(0, 16).replace("T", " ");
    metaEl.appendChild(stamp);

    return api("POST", "/vault/render", { body: note.body }).then(function (data) {
      var html = data.html || "";
      titleEl.hidden = /<h1[\s>]/i.test(html);
      var body = $("vault-note-body");
      body.innerHTML = html;
      if (window.abyssViewer && window.abyssViewer.enhance) window.abyssViewer.enhance(body);
      window.scrollTo(0, 0);
      if (window.abyssViewer && window.abyssViewer.refreshNotePage) window.abyssViewer.refreshNotePage();
    });
  }

  function openEditor(note) {
    state.current = {
      id: note.id, prev: note.prev || "", created: note.created || new Date().toISOString(),
      title: note.title || "", tags: (note.tags || []).slice(), body: note.body || ""
    };
    showView("edit", note.prev ? "edit" : "new");
    if ($("title")) $("title").value = state.current.title;
    if ($("preview")) $("preview").innerHTML = "";
    if (window.abyssTags && window.abyssTags.set) window.abyssTags.set(state.current.tags);
    if (window.abyssEditor && window.abyssEditor.set) window.abyssEditor.set(state.current.body);
    else if ($("body")) $("body").value = state.current.body;
    window.requestAnimationFrame(function () {
      if (window.abyssEditor && window.abyssEditor.refresh) window.abyssEditor.refresh();
      if ($("title")) $("title").focus();
    });
  }

  function renderRoute() {
    var seq = ++state.routeSeq;
    restoreBrowse();
    showError("");
    var route = parsePath();
    if (!state.key) {
      showAuth(state.meta ? "unlock" : "setup");
      return;
    }
    showMain();
    if (route.view === "list") {
      showView("list", "list");
      loadList().then(function () {
        if (seq !== state.routeSeq) return;
        renderTagStrip();
        renderList();
        return runPendingMove();
      }).catch(function (err) {
        if (seq === state.routeSeq) showError(err.message);
      });
      return;
    }
    if (route.view === "note") {
      showView("note", "note");
      loadNote(route.id).then(function (note) {
        if (seq !== state.routeSeq) return;
        if (!note) {
          showError("private note not found");
          go("/vault", true);
          return;
        }
        return renderNote(note);
      }).catch(function (err) {
        if (seq === state.routeSeq) {
          showError(err.message);
          go("/vault", true);
        }
      });
      return;
    }
    if (route.view === "new") {
      openEditor({ id: randomID(), prev: "", title: "", tags: [], body: "", created: new Date().toISOString() });
      return;
    }
    showView("edit", "edit");
    loadNote(route.id).then(function (note) {
      if (seq !== state.routeSeq) return;
      if (!note) {
        showError("private note not found");
        go("/vault", true);
        return;
      }
      openEditor(note);
    }).catch(function (err) {
      if (seq !== state.routeSeq) return;
      showError(err.message);
      go("/vault", true);
    });
  }

  function unlockWith(pass, meta) {
    return deriveKey(pass, meta).then(function (key) {
      return crypto.subtle.decrypt(
        { name: "AES-GCM", iv: unb64(meta.check.nonce) },
        key,
        unb64(meta.check.ct)
      ).then(function (plain) {
        if (dec.decode(plain) !== CHECK) throw new Error("wrong passphrase");
        clearPasswords();
        state.key = key;
        renderRoute();
      });
    });
  }

  function onSetup(ev) {
    ev.preventDefault();
    showError("");
    var pass = $("setup-pass").value;
    var confirmPass = $("setup-confirm").value;
    if (pass.length < 8) { showError("passphrase must be at least 8 characters"); return; }
    if (pass !== confirmPass) { showError("passphrases do not match"); return; }
    var salt = randomBytes(16);
    var meta = { version: 1, kdf: "pbkdf2-sha256", iter: 600000, salt: b64(salt) };
    deriveKey(pass, meta).then(function (key) {
      var nonce = randomBytes(12);
      return crypto.subtle.encrypt({ name: "AES-GCM", iv: nonce }, key, enc.encode(CHECK))
        .then(function (ct) {
          meta.check = { nonce: b64(nonce), ct: b64(ct) };
          return api("POST", "/vault/setup", meta);
        })
        .then(function () {
          clearPasswords();
          state.meta = meta;
          state.key = key;
          renderRoute();
        });
    }).catch(function (err) {
      showError(err.message);
    });
  }

  function onUnlock(ev) {
    ev.preventDefault();
    showError("");
    if (!state.meta) return;
    unlockWith($("unlock-pass").value, state.meta).catch(function (err) {
      showError(err && err.name === "OperationError" ? "wrong passphrase" : (err.message || "unlock failed"));
    });
  }

  function runPendingMove() {
    if (!state.moveRel) return Promise.resolve();
    var rel = state.moveRel;
    state.moveRel = "";
    if (window.history.replaceState) window.history.replaceState(null, "", "/vault");
    var warning = "Moving into the vault keeps old plaintext in git history and on the remote.";
    notice(warning, null, 8000);

    var id = randomID();
    var data;
    var vaultPrev = "";
    function moved() {
      return loadList().then(function () {
        go("/vault/n/" + id);
      });
    }
    function refreshList() {
      return loadList().then(function () { renderTagStrip(); renderList(); });
    }
    function rollbackVault(cause) {
      return api("POST", "/vault/notes/" + id + "/delete", { prev: vaultPrev }).then(function () {
        if (cause.status === 409) showError("source note changed; nothing was moved");
        else showError("source delete failed; vault copy rolled back: " + cause.message);
        return refreshList();
      }).catch(function (rollbackErr) {
        notice("move incomplete: source stays at " + rel + " and vault copy stays at private/" + id + ".note (rollback failed: " + rollbackErr.message + ")");
        return refreshList();
      });
    }
    function afterSourceDeleteFailure(err) {
      return api("GET", "/vault/source/" + rel).then(function () {
        return rollbackVault(err);
      }).catch(function (checkErr) {
        if (checkErr.status === 404) return moved();
        notice("move result unclear: source " + rel + " and vault copy private/" + id + ".note may both exist (" + checkErr.message + ")");
        return refreshList();
      });
    }

    return api("GET", "/vault/source/" + rel).then(function (src) {
      data = src;
      var payload = {
        title: src.title || "", tags: src.tags || [], body: src.body || "",
        created: src.created || "", updated: src.updated || ""
      };
      return encryptObject(state.key, payload, id).then(function (envelope) {
        return api("PUT", "/vault/notes/" + id, { prev: "", envelope: envelope });
      });
    }).then(function () {
      return api("GET", "/vault/notes/" + id).then(function (blob) {
        vaultPrev = blob.prev;
      }).catch(function (err) {
        notice("vault copy saved at private/" + id + ".note; source " + rel + " was not deleted (" + err.message + ")");
        return refreshList();
      });
    }).then(function (result) {
      if (!vaultPrev) return result;
      return api("POST", "/vault/source/delete", { rel: rel, updated: data.updated })
        .then(moved)
        .catch(afterSourceDeleteFailure);
    }).catch(function (err) {
      showError(err.message);
    });
  }

  function saveNote(ev) {
    if (ev) ev.preventDefault();
    showError("");
    if (!state.current) return;
    var title = ($("title") && $("title").value || "").trim();
    if (!title) { showError("a private note needs a title"); return; }
    var body = window.abyssEditor && window.abyssEditor.get ? window.abyssEditor.get() : ($("body") ? $("body").value : "");
    var tags = window.abyssTags && window.abyssTags.get ? window.abyssTags.get() : [];
    var payload = {
      title: title, tags: tags, body: body,
      created: state.current.created, updated: new Date().toISOString()
    };
    var id = state.current.id;
    var prev = state.current.prev || "";
    encryptObject(state.key, payload, id).then(function (envelope) {
      return api("PUT", "/vault/notes/" + id, { prev: prev, envelope: envelope });
    }).then(function () {
      if (window.abyssEditor && window.abyssEditor.markClean) window.abyssEditor.markClean();
      delete state.cache[id];
      go("/vault/n/" + id, true);
    }).catch(function (err) {
      if (err.status === 409 && state.current && !state.current.prev) {
        state.current.id = randomID();
        saveNote();
        return;
      }
      if (err.status === 409) showError("note changed in another tab; copy your text and reload");
      else showError(err.message);
    });
  }

  function deleteViewing() {
    var note = state.viewing;
    if (!note) return;
    if (!confirm("delete this private note?")) return;
    api("POST", "/vault/notes/" + note.id + "/delete", { prev: note.prev }).then(function () {
      delete state.cache[note.id];
      state.viewing = null;
      go("/vault", true);
    }).catch(function (err) {
      showError(err.message);
    });
  }

  function publishNote() {
    var note = state.viewing;
    if (!note) return;
    showError("");
    var author = $("vault-publish-author") ? $("vault-publish-author").value : "human";
    var payload = { author: author, title: note.title, tags: note.tags, body: note.body };
    api("POST", "/vault/publish", payload).then(function (data) {
      var publicLink = [{ href: "/n/" + data.rel, label: data.rel }];
      return api("POST", "/vault/notes/" + note.id + "/delete", { prev: note.prev }).then(function () {
        delete state.cache[note.id];
        window.location.href = "/n/" + data.rel;
      }).catch(function (err) {
        notice("published as public note, but private copy private/" + note.id + ".note is still here (" + err.message + "):", publicLink);
      });
    }).catch(function (err) {
      showError(err.message);
    });
  }

  function cancelEdit() {
    if (window.abyssEditor && window.abyssEditor.markClean) window.abyssEditor.markClean();
    if (state.current && state.current.prev) go("/vault/n/" + state.current.id, true);
    else go("/vault", true);
  }

  function setChangeForm(open) {
    if ($("vault-change")) $("vault-change").hidden = !open;
    if ($("vault-change-pass")) $("vault-change-pass").hidden = open;
    clearNotice();
    showError("");
    if (!open) clearPasswords();
  }

  function changePassphrase(ev) {
    ev.preventDefault();
    showError("");
    var oldPass = $("change-old").value;
    var newPass = $("change-new").value;
    var confirmPass = $("change-confirm").value;
    if (newPass.length < 8) { showError("new passphrase must be at least 8 characters"); return; }
    if (newPass !== confirmPass) { showError("new passphrases do not match"); return; }
    if (newPass === oldPass) { showError("new passphrase must differ from the current one"); return; }
    if (!state.meta) return;

    var newSalt = randomBytes(16);
    var newMeta = { version: 1, kdf: "pbkdf2-sha256", iter: state.meta.iter, salt: b64(newSalt) };
    var newKey;
    deriveKey(oldPass, state.meta).then(function (oldKey) {
      return crypto.subtle.decrypt(
        { name: "AES-GCM", iv: unb64(state.meta.check.nonce) },
        oldKey,
        unb64(state.meta.check.ct)
      ).then(function (plain) {
        if (dec.decode(plain) !== CHECK) throw new Error("wrong current passphrase");
        return loadList();
      }).then(function (notes) {
        if (notes.some(function (n) { return n.broken; })) {
          throw new Error("cannot change passphrase: one vault note is unreadable");
        }
        return deriveKey(newPass, newMeta).then(function (k) {
          newKey = k;
          return Promise.all(notes.map(function (n) {
            var payload = {
              title: n.title, tags: n.tags, body: n.body,
              created: n.created, updated: n.updated
            };
            return encryptObject(newKey, payload, n.id).then(function (envelope) {
              return { id: n.id, envelope: envelope };
            });
          }));
        });
      }).then(function (rekeyNotes) {
        var nonce = randomBytes(12);
        return crypto.subtle.encrypt({ name: "AES-GCM", iv: nonce }, newKey, enc.encode(CHECK))
          .then(function (ct) {
            newMeta.check = { nonce: b64(nonce), ct: b64(ct) };
            return api("POST", "/vault/rekey", { meta: newMeta, notes: rekeyNotes });
          });
      });
    }).then(function () {
      state.meta = newMeta;
      state.key = newKey;
      state.cache = {};
      clearPasswords();
      setChangeForm(false);
      notice("passphrase changed");
      return loadList().then(function () { renderTagStrip(); renderList(); });
    }).catch(function (err) {
      showError(err && err.name === "OperationError" ? "wrong current passphrase" : (err.message || "change failed"));
    });
  }

  function init() {
    if (!$("vault-app")) return;
    var params = new URLSearchParams(window.location.search);
    state.moveRel = params.get("move") || "";
    $("vault-setup").addEventListener("submit", onSetup);
    $("vault-unlock").addEventListener("submit", onUnlock);
    Array.prototype.forEach.call(document.querySelectorAll(".vault-eye"), function (btn) {
      btn.addEventListener("click", function () {
        var input = $(btn.getAttribute("data-target"));
        if (!input) return;
        var show = input.type === "password";
        input.type = show ? "text" : "password";
        btn.setAttribute("aria-label", show ? "hide passphrase" : "show passphrase");
        btn.classList.toggle("showing", show);
        input.focus();
      });
    });
    if ($("vault-lock")) $("vault-lock").addEventListener("click", lock);
    if ($("vault-new")) $("vault-new").addEventListener("click", function () { go("/vault/new"); });
    $("note-form").addEventListener("submit", saveNote);
    if ($("vault-note-edit")) $("vault-note-edit").addEventListener("click", function () {
      if (state.viewing) go("/vault/n/" + state.viewing.id + "/edit");
    });
    if ($("vault-note-delete")) $("vault-note-delete").addEventListener("click", deleteViewing);
    if ($("vault-save")) $("vault-save").addEventListener("click", function (ev) {
      ev.preventDefault();
      saveNote();
    });
    if ($("vault-cancel")) $("vault-cancel").addEventListener("click", cancelEdit);
    if ($("vault-publish")) $("vault-publish").addEventListener("click", publishNote);
    if ($("vault-change-pass")) $("vault-change-pass").addEventListener("click", function () { setChangeForm(true); });
    if ($("vault-change-cancel")) $("vault-change-cancel").addEventListener("click", function () { setChangeForm(false); });
    if ($("vault-change")) $("vault-change").addEventListener("submit", changePassphrase);
    var syncForm = document.querySelector('.side-actions form[action="/sync"]');
    if (syncForm) syncForm.addEventListener("submit", function (ev) {
      ev.preventDefault();
      fetch("/sync", { method: "POST" })
        .then(function (res) { if (!res.ok) throw new Error("sync failed (" + res.status + ")"); notice("synced"); })
        .catch(function (err) { notice(err.message); });
    });
    var vaultNav = document.querySelector('.side-nav a[href="/vault"]');
    if (vaultNav) vaultNav.addEventListener("click", function (ev) {
      if (!state.key) return;
      ev.preventDefault();
      go("/vault");
    });
    var headerForm = document.querySelector("header.site form.search");
    var headerInput = headerForm && headerForm.querySelector("input[name='q']");
    var searchTimer = 0;
    if (headerForm) {
      headerForm.setAttribute("action", "/vault");
      headerForm.addEventListener("submit", function (ev) {
        ev.preventDefault();
        if (searchTimer) clearTimeout(searchTimer);
        vaultSearchDebounced();
      }, true);
    }
    if (headerInput) {
      headerInput.addEventListener("input", function () {
        if (!state.key) return;
        if (searchTimer) clearTimeout(searchTimer);
        searchTimer = setTimeout(vaultSearchDebounced, 160);
      });
      headerInput.addEventListener("keydown", function (ev) {
        if (ev.key === "Escape") {
          ev.preventDefault();
          headerInput.value = "";
          restoreBrowse();
        }
      });
    }
    var searchResults = $("page-search-results");
    if (searchResults) searchResults.addEventListener("click", function (ev) {
      var link = ev.target.closest && ev.target.closest("a");
      if (!link) return;
      var href = link.getAttribute("href") || "";
      if (href.indexOf("/vault/n/") !== 0) return;
      ev.preventDefault();
      restoreBrowse();
      go(href);
    });
    window.addEventListener("popstate", renderRoute);
    window.addEventListener("pagehide", function () { state.key = null; });
    window.addEventListener("pageshow", function (ev) { if (ev.persisted) lock(); });
    loadMeta().then(function (exists) {
      if (exists && state.key === null) return;
      renderRoute();
    }).catch(function (err) { showError(err.message); });
  }

  if (document.readyState === "complete") init();
  else document.addEventListener("DOMContentLoaded", init);
})();
