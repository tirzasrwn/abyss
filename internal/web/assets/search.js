// Live search. Progressive enhancement: the server-rendered /search list stays
// in the page for no-JS use, and this script replaces it once it finds
// #search-live. Every note text node is built with textContent, never innerHTML.
function abyssAuthorQS() {
  var author = document.body.getAttribute('data-author');
  return author ? '&author=' + encodeURIComponent(author) : '';
}

// One result renderer for both /search and the home page: title link, tags,
// then every matching source line with the query marked.
function abyssTokens(q) {
  return q.split(/\s+/).filter(Boolean);
}

function abyssNoteURL(rel, q) {
  var path = rel.split('/').map(encodeURIComponent).join('/');
  return '/n/' + path + '?q=' + encodeURIComponent(q) + abyssAuthorQS();
}

function abyssAppendMarked(parent, text, tokens) {
  if (!tokens.length) {
    parent.textContent = text;
    return;
  }
  var re = new RegExp(
    tokens.slice().sort(function (a, b) { return b.length - a.length; })
      .map(function (s) { return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); }).join('|'),
    'gi'
  );
  var last = 0;
  var match;
  while ((match = re.exec(text)) !== null) {
    if (match[0] === '') {
      re.lastIndex++;
      continue;
    }
    if (match.index > last) {
      parent.appendChild(document.createTextNode(text.slice(last, match.index)));
    }
    var mark = document.createElement('mark');
    mark.textContent = match[0];
    parent.appendChild(mark);
    last = match.index + match[0].length;
  }
  if (last < text.length) {
    parent.appendChild(document.createTextNode(text.slice(last)));
  }
}

function abyssSearchArticle(note, q, tokens, urlFor) {
  var href = urlFor ? urlFor(note.rel, q) : abyssNoteURL(note.rel, q);
  var article = document.createElement('article');
  article.className = 'search-note';

  var head = document.createElement('h2');
  head.className = 'search-note-head';
  var titleLink = document.createElement('a');
  titleLink.className = 'search-note-title';
  titleLink.href = href;
  titleLink.textContent = note.title || note.rel;
  head.appendChild(titleLink);
  article.appendChild(head);

  if (note.tags && note.tags.length) {
    var tags = document.createElement('p');
    tags.className = 'search-tags meta';
    tags.textContent = note.tags.join(' ');
    article.appendChild(tags);
  }

  var list = document.createElement('div');
  list.className = 'search-matches';
  (note.matches || []).forEach(function (m) {
    var row = document.createElement('a');
    row.className = 'search-match';
    row.href = href;

    var line = document.createElement('span');
    line.className = 'search-line';
    line.textContent = 'line ' + m.line + ' — ';
    row.appendChild(line);

    var snippet = document.createElement('span');
    snippet.className = 'search-snippet';
    abyssAppendMarked(snippet, m.snippet || '', tokens);
    row.appendChild(snippet);

    list.appendChild(row);
  });
  article.appendChild(list);
  return article;
}
(function () {
  'use strict';

  var live = document.getElementById('search-live');
  if (!live) return;

  var staticList = document.getElementById('search-static');
  var results = live.querySelector('.search-results');
  var status = live.querySelector('.search-status');
  var form = document.querySelector('header.site form.search');
  var input = form && form.querySelector('input[name="q"]');
  if (!results || !status || !input) return;

  var DEBOUNCE_MS = 120;
  var timer = null;
  var controller = null;
  var links = [];
  var active = -1;

  function setStatus(text) {
    status.textContent = text;
  }

  function collectLinks() {
    links = Array.prototype.slice.call(live.querySelectorAll('a.search-note-title, a.search-match'));
    active = -1;
  }

  function focusLink(i) {
    if (!links.length) return;
    active = (i + links.length) % links.length;
    links[active].focus();
  }

  function clearResults() {
    results.replaceChildren();
    links = [];
    active = -1;
  }

  function renderNotes(data, q) {
    clearResults();
    var notes = (data && data.notes) || [];
    if (!q) {
      setStatus('Type a query above.');
      return;
    }
    if (!notes.length) {
      setStatus('No matches.');
      return;
    }
    setStatus(notes.length + ' note(s) for “' + q + '”');
    var tokens = abyssTokens(q);

    notes.forEach(function (note) {
      results.appendChild(abyssSearchArticle(note, q, tokens));
    });
    collectLinks();
  }

  function syncURL(q) {
    var url = new URL(window.location.href);
    if (q) {
      url.searchParams.set('q', q);
    } else {
      url.searchParams.delete('q');
    }
    window.history.replaceState(null, '', url);
  }

  function run(q) {
    if (controller) controller.abort();
    if (!q) {
      renderNotes(null, '');
      return;
    }
    var current = new AbortController();
    controller = current;
    setStatus('Searching…');
    fetch('/search.json?q=' + encodeURIComponent(q) + abyssAuthorQS(), {
      signal: current.signal,
      headers: { Accept: 'application/json' }
    })
      .then(function (res) {
        if (!res.ok) throw new Error('search failed: ' + res.status);
        return res.json();
      })
      .then(function (data) {
        if (current.signal.aborted) return;
        renderNotes(data, q);
      })
      .catch(function (err) {
        if (err && err.name === 'AbortError') return;
        clearResults();
        setStatus('Search failed.');
      });
  }

  function schedule(q) {
    if (timer) window.clearTimeout(timer);
    timer = window.setTimeout(function () {
      timer = null;
      run(q);
    }, DEBOUNCE_MS);
  }

  function currentQuery() {
    return input.value.trim();
  }

  input.addEventListener('input', function () {
    var q = currentQuery();
    syncURL(q);
    schedule(q);
  });

  if (form) {
    form.addEventListener('submit', function (event) {
      event.preventDefault();
      if (timer) window.clearTimeout(timer);
      timer = null;
      var q = currentQuery();
      syncURL(q);
      run(q);
    });
  }

  live.addEventListener('focusin', function (event) {
    var i = links.indexOf(event.target);
    if (i >= 0) active = i;
  });

  live.addEventListener('keydown', function (event) {
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      focusLink(active + 1);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      focusLink(active < 0 ? links.length - 1 : active - 1);
    } else if (event.key === 'Escape') {
      event.preventDefault();
      if (timer) window.clearTimeout(timer);
      timer = null;
      if (controller) controller.abort();
      input.value = '';
      syncURL('');
      renderNotes(null, '');
      input.focus();
    }
  });

  input.addEventListener('keydown', function (event) {
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      focusLink(active + 1);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      focusLink(active < 0 ? links.length - 1 : active - 1);
    } else if (event.key === 'Escape') {
      event.preventDefault();
      if (timer) window.clearTimeout(timer);
      timer = null;
      if (controller) controller.abort();
      input.value = '';
      syncURL('');
      renderNotes(null, '');
    } else if (event.key === 'Enter' && links.length) {
      event.preventDefault();
      if (active < 0) active = 0;
      links[active].click();
    }
  });

  if (staticList) staticList.hidden = true;
  live.hidden = false;

  var initial = currentQuery();
  if (initial) {
    run(initial);
  } else {
    renderNotes(null, '');
  }
})();

// Header search takes over the page on every surface except /search, which
// already owns a full result list: typing hides the current view, Escape or an
// empty box restores it. Cards are the shared abyssSearchArticle.
(function () {
  'use strict';

  if (document.getElementById('search-live')) return;
  if (document.getElementById('vault-app')) return;

  var home = document.getElementById('page-search');
  var browse = document.getElementById('page-browse');
  var results = document.getElementById('page-search-results');
  var status = document.getElementById('page-search-status');
  var form = document.querySelector('header.site form.search');
  var input = form && form.querySelector('input[name="q"]');
  if (!home || !browse || !results || !status || !input) return;

  var timer = null;
  var controller = null;

  function render(notes, q) {
    results.textContent = '';
    if (!notes.length) {
      status.textContent = 'No matches.';
      return;
    }
    status.textContent = notes.length + ' note(s) for \u201c' + q + '\u201d';
    var tokens = abyssTokens(q);
    notes.forEach(function (note) {
      results.appendChild(abyssSearchArticle(note, q, tokens));
    });
  }

  function restore() {
    home.hidden = true;
    browse.hidden = false;
    results.textContent = '';
    if (window.abyssViewer && window.abyssViewer.unmark) window.abyssViewer.unmark();
    var url = new URL(window.location.href);
    if (url.searchParams.has('q')) {
      url.searchParams.delete('q');
      window.history.replaceState(null, '', url);
    }
  }

  function search(q) {
    if (controller) controller.abort();
    if (!q.trim()) {
      restore();
      return;
    }
    controller = new AbortController();
    status.textContent = 'Searching\u2026';
    home.hidden = false;
    browse.hidden = true;
    fetch('/search.json?q=' + encodeURIComponent(q) + abyssAuthorQS(), { signal: controller.signal })
      .then(function (r) { return r.ok ? r.json() : { notes: [] }; })
      .then(function (data) { render(data.notes || [], q); })
      .catch(function () {});
  }

  input.addEventListener('input', function () {
    if (timer) window.clearTimeout(timer);
    timer = window.setTimeout(function () { search(input.value); }, 160);
  });

  input.addEventListener('keydown', function (event) {
    if (event.key !== 'Escape') return;
    if (timer) window.clearTimeout(timer);
    if (controller) controller.abort();
    input.value = '';
    restore();
  });
})();

// Filter the tags page locally; one row per tag, like the home list.
(function () {
  'use strict';

  var input = document.getElementById('tag-filter');
  var list = document.querySelector('.tag-list');
  if (!input || !list) return;
  var empty = document.getElementById('tag-empty');

  function apply() {
    var q = input.value.trim().toLowerCase();
    var shown = 0;
    Array.prototype.forEach.call(list.children, function (row) {
      var tag = (row.getAttribute('data-tag') || '').toLowerCase();
      var match = !q || tag.indexOf(q) >= 0;
      row.hidden = !match;
      if (match) shown++;
    });
    if (empty) empty.hidden = shown !== 0;
  }

  input.addEventListener('input', apply);
})();

// Find bar for the note viewer: `/` or Ctrl+F opens it, Enter / Shift+Enter
// step through the matches, Esc closes and clears the marks. "all notes"
// hands the same query to the global header search.
(function () {
  'use strict';

  var bar = document.getElementById('find-bar');
  if (!bar) return;
  function active() {
    if (document.body.classList.contains('editor-page')) return false;
    var parent = bar.parentElement;
    return !(parent && parent.closest('[hidden]'));
  }
  var input = document.getElementById('find-input');
  var count = document.getElementById('find-count');
  var prev = document.getElementById('find-prev');
  var next = document.getElementById('find-next');
  var all = document.getElementById('find-all');
  var close = document.getElementById('find-close');
  var headerInput = document.querySelector('header.site form.search input[name="q"]');
  var timer = null;

  // The counter is read straight from the DOM, so it stays right even if the
  // viewer's event is missed (for example after an in-place cache restore).
  function refreshCount() {
    var all = document.querySelectorAll('.note-body mark');
    var current = document.querySelectorAll('.note-body mark.current');
    var index = current.length ? Array.prototype.indexOf.call(all, current[0]) + 1 : 0;
    count.textContent = all.length ? index + '/' + all.length : '0/0';
  }

  document.addEventListener('abyss:find', refreshCount);

  function run() {
    if (!window.abyssViewer || !window.abyssViewer.find) {
      count.textContent = 'reload';
      return;
    }
    window.abyssViewer.find(input.value.trim());
    refreshCount();
  }

  function open() {
    bar.hidden = false;
    if (!input.value && document.body.dataset.q) input.value = document.body.dataset.q;
    if (input.value) run();
    input.focus();
    input.select();
  }

  function shut() {
    bar.hidden = true;
    if (window.abyssViewer && window.abyssViewer.find) window.abyssViewer.find('');
  }

  input.addEventListener('input', function () {
    if (timer) window.clearTimeout(timer);
    timer = window.setTimeout(run, 120);
  });

  function step(delta) {
    if (window.abyssViewer && window.abyssViewer.findStep) window.abyssViewer.findStep(delta);
    refreshCount();
  }

  // Enter confirms the query like vim: highlights and the counter stay, the
  // input gives up focus so n / N move between matches.
  function commit() {
    if (timer) window.clearTimeout(timer);
    timer = null;
    run();
    input.blur();
  }

  input.addEventListener('keydown', function (event) {
    if (event.key === 'Enter') {
      event.preventDefault();
      commit();
      if (event.shiftKey) step(-1);
    } else if (event.key === 'Escape') {
      event.preventDefault();
      shut();
    }
  });

  document.addEventListener('keydown', function (event) {
    if (event.key === 'Escape' && !bar.hidden && event.target !== input) shut();
  });

  prev.addEventListener('click', function () { step(-1); });
  next.addEventListener('click', function () { step(1); });
  close.addEventListener('click', shut);
  all.addEventListener('click', function () {
    var q = input.value.trim();
    shut();
    if (headerInput && q) {
      headerInput.value = q;
      headerInput.dispatchEvent(new Event('input', { bubbles: true }));
    }
  });

  document.addEventListener('keydown', function (event) {
    if (!active()) return;
    if (event.ctrlKey || event.metaKey) {
      if (event.key === 'f' || event.key === 'F') {
        event.preventDefault();
        open();
      }
      return;
    }
    if (event.key !== '/' || event.altKey) return;
    var target = event.target;
    if (target && target.closest && target.closest('input, textarea, select, [contenteditable], .CodeMirror, .cm-editor')) return;
    event.preventDefault();
    open();
  });
})();
