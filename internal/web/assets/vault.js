/* Private vault client: WebCrypto unlock, decrypt, list and reader.
   The passphrase and derived key stay in this page's memory only. */
(function () {
  "use strict";

  var CHECK = "abyss-vault-check-v1";
  var AAD_PREFIX = "abyss-private-v1:";
  var enc = new TextEncoder();
  var dec = new TextDecoder();
  var state = { key: null, meta: null, notes: [], current: null, previewTimer: 0 };

  function $(id) { return document.getElementById(id); }

  function showError(message) {
    var el = $("vault-error");
    if (!el) return;
    el.textContent = message || "";
    el.hidden = !message;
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

  function setView(view) {
    $("vault-setup").hidden = view !== "setup";
    $("vault-unlock").hidden = view !== "unlock";
    $("vault-main").hidden = view !== "main";
    if (view === "main" && $("vault-new")) $("vault-new").hidden = false;
  }

  function lock() {
    state.key = null;
    state.notes = [];
    state.current = null;
    if ($("vault-list")) $("vault-list").textContent = "";
    if ($("vault-reader")) $("vault-reader").hidden = true;
    if ($("vault-editor")) $("vault-editor").hidden = true;
    showError("");
    setView(state.meta ? "unlock" : "setup");
  }

  function loadMeta() {
    return api("GET", "/vault/meta").then(function (data) {
      if (!data.exists) {
        state.meta = null;
        setView("setup");
        return;
      }
      state.meta = data.meta;
      setView("unlock");
    });
  }

  function loadNotes() {
    return api("GET", "/vault/notes").then(function (blobs) {
      return Promise.all((blobs || []).map(function (blob) {
        return api("GET", "/vault/notes/" + blob.id).then(function (data) {
          return decryptEnvelope(state.key, data.envelope, blob.id).then(function (payload) {
            return {
              id: blob.id, prev: data.prev,
              title: payload.title || "", tags: payload.tags || [],
              body: payload.body || "", created: payload.created || "",
              updated: payload.updated || "", broken: false
            };
          }).catch(function () {
            return { id: blob.id, prev: data.prev, broken: true, title: "(unreadable)", tags: [], body: "", updated: "" };
          });
        }).catch(function () {
          return { id: blob.id, prev: "", broken: true, title: "(unreadable)", tags: [], body: "", updated: "" };
        });
      }));
    }).then(function (notes) {
      state.notes = notes;
      notes.sort(function (a, b) {
        return String(b.updated).localeCompare(String(a.updated));
      });
      renderList();
    });
  }

  function renderList() {
    var list = $("vault-list");
    if (!list) return;
    var q = (($("vault-search") && $("vault-search").value) || "").toLowerCase().trim();
    var tokens = q ? q.split(/\s+/) : [];
    list.textContent = "";
    state.notes.forEach(function (note) {
      if (!note.broken) {
        var hay = (note.title + " " + note.tags.join(" ") + " " + note.body).toLowerCase();
        for (var i = 0; i < tokens.length; i++) {
          if (hay.indexOf(tokens[i]) === -1) return;
        }
      }
      var li = document.createElement("li");
      var a = document.createElement("a");
      a.href = "#";
      a.textContent = note.title;
      a.addEventListener("click", function (ev) {
        ev.preventDefault();
        if (note.broken) {
          showError("This note cannot be decrypted (corrupt or wrong key).");
          return;
        }
        openNote(note);
      });
      li.appendChild(a);
      var meta = document.createElement("span");
      meta.className = "meta";
      meta.textContent = note.broken ? note.id : (note.updated || "").slice(0, 16).replace("T", " ");
      li.appendChild(meta);
      note.tags.forEach(function (tag) {
        var chip = document.createElement("span");
        chip.className = "tag";
        chip.textContent = tag;
        li.appendChild(chip);
      });
      list.appendChild(li);
    });
  }

  function openNote(note) {
    var reader = $("vault-reader");
    if (!reader) return;
    return api("POST", "/vault/render", { body: note.body }).then(function (data) {
      reader.innerHTML = data.html || "";
      reader.hidden = false;
      if (window.abyssViewer && window.abyssViewer.enhance) window.abyssViewer.enhance(reader);
    }).catch(function (err) {
      showError(err.message);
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
        state.key = key;
        setView("main");
        return loadNotes();
      });
    });
  }

  function onSetup(ev) {
    ev.preventDefault();
    showError("");
    var pass = $("setup-pass").value;
    var confirm = $("setup-confirm").value;
    if (pass.length < 12) { showError("passphrase must be at least 12 characters"); return; }
    if (pass !== confirm) { showError("passphrases do not match"); return; }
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
          state.meta = meta;
          state.key = key;
          setView("main");
          return loadNotes();
        });
    }).catch(function (err) {
      showError(err.message);
    });
  }

  function onUnlock(ev) {
    ev.preventDefault();
    showError("");
    var pass = $("unlock-pass").value;
    if (!state.meta) return;
    unlockWith(pass, state.meta).catch(function (err) {
      showError(err && err.name === "OperationError" ? "wrong passphrase" : (err.message || "unlock failed"));
    });
  }

  function canonicalTags(text) {
    var seen = {};
    var out = [];
    String(text || "").split(",").forEach(function (raw) {
      var t = raw.toLowerCase().replace(/[^a-z0-9._-]+/g, "-").replace(/-+/g, "-").replace(/^-+|-+$/g, "");
      if (t.length > 64) t = t.slice(0, 64).replace(/-+$/g, "");
      if (!t || seen[t]) return;
      seen[t] = true;
      out.push(t);
    });
    return out.sort();
  }

  function openEditor(note) {
    var isNew = !note;
    var now = new Date().toISOString();
    state.current = note ? {
      id: note.id, prev: note.prev, created: note.created || now,
      title: note.title || "", tags: (note.tags || []).slice(), body: note.body || ""
    } : {
      id: randomID(), prev: "", created: now, title: "", tags: [], body: ""
    };
    $("vault-title").value = state.current.title;
    $("vault-tags").value = state.current.tags.join(", ");
    $("vault-body").value = state.current.body;
    $("vault-preview").textContent = "";
    $("vault-reader").hidden = true;
    $("vault-editor").hidden = false;
    schedulePreview();
    if (isNew) $("vault-title").focus();
  }

  function closeEditor() {
    state.current = null;
    $("vault-editor").hidden = true;
  }

  function schedulePreview() {
    clearTimeout(state.previewTimer);
    state.previewTimer = setTimeout(function () {
      if (state.editorHidden) return;
      if (!state.key || !state.current || $("vault-editor").hidden) return;
      api("POST", "/vault/render", { body: $("vault-body").value }).then(function (data) {
        var preview = $("vault-preview");
        preview.innerHTML = data.html || "";
        if (window.abyssViewer && window.abyssViewer.enhance) window.abyssViewer.enhance(preview);
      }).catch(function () {});
    }, 250);
  }

  function saveNote(ev) {
    if (ev) ev.preventDefault();
    showError("");
    if (!state.current) return;
    var title = $("vault-title").value.trim();
    if (!title) { showError("a private note needs a title"); return; }
    var payload = {
      title: title,
      tags: canonicalTags($("vault-tags").value),
      body: $("vault-body").value,
      created: state.current.created,
      updated: new Date().toISOString()
    };
    var id = state.current.id;
    encryptObject(state.key, payload, id).then(function (envelope) {
      return api("PUT", "/vault/notes/" + id, { prev: state.current.prev, envelope: envelope });
    }).then(function () {
      var saved = state.current;
      closeEditor();
      return loadNotes().then(function () {
        var found = state.notes.filter(function (n) { return n.id === id; })[0];
        if (found) openNote(found);
        else if (saved) openNote(saved);
      });
    }).catch(function (err) {
      if (err.status === 409) showError("note changed in another tab; copy your text and reload");
      else showError(err.message);
    });
  }

  function deleteNote() {
    if (!state.current) return;
    var cur = state.current;
    if (!cur.prev) { closeEditor(); return; }
    if (!confirm("delete this private note?")) return;
    api("POST", "/vault/notes/" + cur.id + "/delete", { prev: cur.prev }).then(function () {
      closeEditor();
      $("vault-reader").hidden = true;
      return loadNotes();
    }).catch(function (err) {
      showError(err.message);
    });
  }

  function init() {
    if (!$("vault-app")) return;
    $("vault-setup").addEventListener("submit", onSetup);
    $("vault-unlock").addEventListener("submit", onUnlock);
    $("vault-lock").addEventListener("click", lock);
    $("vault-search").addEventListener("input", renderList);
    $("vault-new").addEventListener("click", function () { openEditor(null); });
    $("vault-editor").addEventListener("submit", saveNote);
    $("vault-delete").addEventListener("click", deleteNote);
    $("vault-cancel").addEventListener("click", function () {
      closeEditor();
      if ($("vault-reader") && $("vault-reader").innerHTML) $("vault-reader").hidden = false;
    });
    $("vault-body").addEventListener("input", schedulePreview);
    window.addEventListener("pagehide", function () { state.key = null; });
    window.addEventListener("pageshow", function (ev) { if (ev.persisted) lock(); });
    loadMeta().catch(function (err) { showError(err.message); });
  }

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init);
  else init();
})();
