/* Private vault client: WebCrypto unlock, decrypt, list and reader.
   The passphrase and derived key stay in this page's memory only. */
(function () {
  "use strict";

  var CHECK = "abyss-vault-check-v1";
  var AAD_PREFIX = "abyss-private-v1:";
  var enc = new TextEncoder();
  var dec = new TextDecoder();
  var state = { key: null, meta: null, notes: [], current: null, viewing: null, previewTimer: 0, moveRel: "" };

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

  function clearPasswords() {
    ["setup-pass", "setup-confirm", "unlock-pass"].forEach(function (id) {
      var el = $(id);
      if (el) el.value = "";
    });
  }

  function lock() {
    state.key = null;
    state.notes = [];
    state.current = null;
    state.viewing = null;
    if ($("vault-list")) $("vault-list").textContent = "";
    if ($("vault-reader")) $("vault-reader").innerHTML = "";
    if ($("vault-reader-wrap")) $("vault-reader-wrap").hidden = true;
    if ($("vault-editor")) $("vault-editor").hidden = true;
    ["vault-title", "vault-tags", "vault-body"].forEach(function (id) {
      var el = $(id);
      if (el) el.value = "";
    });
    if ($("vault-preview")) $("vault-preview").innerHTML = "";
    if ($("vault-notice")) { $("vault-notice").textContent = ""; $("vault-notice").hidden = true; }
    clearPasswords();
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
              id: blob.id, prev: data.prev, size: blob.size,
              title: payload.title || "", tags: payload.tags || [],
              body: payload.body || "", created: payload.created || "",
              updated: payload.updated || "", broken: false
            };
          }).catch(function () {
            return { id: blob.id, prev: data.prev, size: blob.size, broken: true, title: "(unreadable)", tags: [], body: "", updated: "" };
          });
        }).catch(function () {
          return { id: blob.id, prev: blob.prev || "", size: blob.size, broken: true, title: "(unreadable)", tags: [], body: "", updated: "" };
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
      li.className = "vault-row";
      var a = document.createElement("a");
      a.href = "#";
      a.className = "vault-row-title";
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

      var metaWrap = document.createElement("span");
      metaWrap.className = "vault-row-meta";
      var meta = document.createElement("span");
      meta.className = "meta";
      meta.textContent = note.broken
        ? note.id + " · " + (note.size || 0) + " bytes · unreadable"
        : (note.updated || "").slice(0, 16).replace("T", " ");
      metaWrap.appendChild(meta);
      note.tags.forEach(function (tag) {
        var chip = document.createElement("span");
        chip.className = "tag";
        chip.textContent = tag;
        metaWrap.appendChild(chip);
      });
      li.appendChild(metaWrap);

      var actions = document.createElement("span");
      actions.className = "vault-row-actions";
      if (!note.broken) {
        var edit = document.createElement("button");
        edit.type = "button";
        edit.className = "vault-btn";
        edit.textContent = "edit";
        edit.addEventListener("click", function (ev) {
          ev.preventDefault();
          openEditor(note);
        });
        actions.appendChild(edit);
      } else if (note.prev) {
        var del = document.createElement("button");
        del.type = "button";
        del.className = "vault-btn danger";
        del.textContent = "delete";
        del.addEventListener("click", function () {
          if (!confirm("delete unreadable vault note " + note.id + "?")) return;
          api("POST", "/vault/notes/" + note.id + "/delete", { prev: note.prev }).then(loadNotes).catch(function (err) {
            showError(err.message);
          });
        });
        actions.appendChild(del);
      }
      li.appendChild(actions);
      list.appendChild(li);
    });
  }

  function openNote(note) {
    var reader = $("vault-reader");
    var wrap = $("vault-reader-wrap");
    if (!reader) return;
    return api("POST", "/vault/render", { body: note.body }).then(function (data) {
      state.viewing = note;
      reader.innerHTML = data.html || "";
      if (wrap) wrap.hidden = false;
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
        clearPasswords();
        state.key = key;
        setView("main");
        return loadNotes().then(runPendingMove);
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
          clearPasswords();
          state.meta = meta;
          state.key = key;
          setView("main");
          return loadNotes().then(runPendingMove);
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

  function notice(text, links) {
    var el = $("vault-notice");
    if (!el) return;
    el.textContent = "";
    el.hidden = false;
    el.appendChild(document.createTextNode(text + " "));
    (links || []).forEach(function (link) {
      var a = document.createElement("a");
      a.href = link.href;
      a.textContent = link.label;
      el.appendChild(a);
      el.appendChild(document.createTextNode(" "));
    });
  }

  function runPendingMove() {
    if (!state.moveRel) return Promise.resolve();
    var rel = state.moveRel;
    state.moveRel = "";
    if (history.replaceState) history.replaceState(null, "", "/vault");
    var warning = "Moving a public note into the vault does not erase plaintext already in git history or on the remote. The old versions stay agent-readable. Continue?";
    if (!confirm(warning)) return Promise.resolve();

    var id = randomID();
    var data;
    function moved() {
      notice("moved " + rel + " into the vault");
      return loadNotes().then(function () {
        var found = state.notes.filter(function (n) { return n.id === id; })[0];
        if (found) openNote(found);
      });
    }
    function rollbackVault(cause) {
      return api("POST", "/vault/notes/" + id + "/delete", { prev: vaultPrev }).then(function () {
        if (cause.status === 409) showError("source note changed; nothing was moved");
        else showError("source delete failed; vault copy rolled back: " + cause.message);
      }).catch(function (rollbackErr) {
        notice("move incomplete: source stays at " + rel + " and vault copy stays at private/" + id + ".note (rollback failed: " + rollbackErr.message + ")");
        return loadNotes();
      });
    }
    function afterSourceDeleteFailure(err) {
      // The delete response may be lost after the server committed it: check the
      // source before deciding to roll the vault copy back.
      return api("GET", "/vault/source/" + rel).then(function () {
        return rollbackVault(err);
      }).catch(function (checkErr) {
        if (checkErr.status === 404) return moved();
        notice("move result unclear: source " + rel + " and vault copy private/" + id + ".note may both exist (" + checkErr.message + ")");
        return loadNotes();
      });
    }

    var vaultPrev = "";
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
        return loadNotes();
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

  function publishNote() {
    if (!state.current) return;
    showError("");
    var payload = {
      author: $("vault-author").value,
      title: $("vault-title").value.trim(),
      tags: canonicalTags($("vault-tags").value),
      body: $("vault-body").value
    };
    if (!payload.title) { showError("a note needs a title to publish"); return; }
    var cur = state.current;
    api("POST", "/vault/publish", payload).then(function (data) {
      var publicLink = [{ href: "/n/" + data.rel, label: data.rel }];
      return api("POST", "/vault/notes/" + cur.id + "/delete", { prev: cur.prev }).then(function () {
        closeEditor();
        notice("published as", publicLink);
        return loadNotes();
      }).catch(function (err) {
        notice("published as public note, but private copy private/" + cur.id + ".note is still here (" + err.message + "):", publicLink);
        return loadNotes();
      });
    }).catch(function (err) {
      showError(err.message);
    });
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
    $("vault-preview").innerHTML = "";
    if ($("vault-reader-wrap")) $("vault-reader-wrap").hidden = true;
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
      if (err.status === 409 && state.current && !state.current.prev) {
        state.current.id = randomID();
        saveNote();
        return;
      }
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
      if ($("vault-reader-wrap")) $("vault-reader-wrap").hidden = true;
      state.viewing = null;
      return loadNotes();
    }).catch(function (err) {
      showError(err.message);
    });
  }

  function init() {
    if (!$("vault-app")) return;
    var params = new URLSearchParams(window.location.search);
    state.moveRel = params.get("move") || "";
    $("vault-setup").addEventListener("submit", onSetup);
    $("vault-unlock").addEventListener("submit", onUnlock);
    $("vault-lock").addEventListener("click", lock);
    $("vault-search").addEventListener("input", renderList);
    $("vault-new").addEventListener("click", function () { openEditor(null); });
    $("vault-editor").addEventListener("submit", saveNote);
    $("vault-delete").addEventListener("click", deleteNote);
    $("vault-cancel").addEventListener("click", function () {
      closeEditor();
      if ($("vault-reader") && $("vault-reader").innerHTML && $("vault-reader-wrap")) $("vault-reader-wrap").hidden = false;
    });
    $("vault-edit-reader").addEventListener("click", function () {
      if (state.viewing) openEditor(state.viewing);
    });
    $("vault-publish").addEventListener("click", publishNote);
    $("vault-body").addEventListener("input", schedulePreview);
    window.addEventListener("pagehide", function () { state.key = null; });
    window.addEventListener("pageshow", function (ev) { if (ev.persisted) lock(); });
    loadMeta().catch(function (err) { showError(err.message); });
  }

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init);
  else init();
})();
