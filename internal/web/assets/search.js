// Live search. Progressive enhancement: the server-rendered /search list stays
// in the page for no-JS use, and this script replaces it once it finds
// #search-live. Every note text node is built with textContent, never innerHTML.
function abyssAuthorQS() {
  var author = document.body.getAttribute('data-author');
  return author ? '&author=' + encodeURIComponent(author) : '';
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

  function escapeRegExp(s) {
    return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  }

  function tokenList(q) {
    return q.split(/\s+/).filter(Boolean);
  }

  function noteURL(rel, q) {
    var path = rel.split('/').map(encodeURIComponent).join('/');
    return '/n/' + path + '?q=' + encodeURIComponent(q);
  }

  // Append text with every query token wrapped in <mark>. The text arrives as
  // a DOM string; marks are created as elements, so note content can never
  // become markup.
  function appendMarked(parent, text, tokens) {
    if (!tokens.length) {
      parent.textContent = text;
      return;
    }
    var re = new RegExp(
      tokens.slice().sort(function (a, b) { return b.length - a.length; }).map(escapeRegExp).join('|'),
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
    var tokens = tokenList(q);

    notes.forEach(function (note) {
      var article = document.createElement('article');
      article.className = 'search-note';

      var head = document.createElement('h2');
      head.className = 'search-note-head';
      var titleLink = document.createElement('a');
      titleLink.className = 'search-note-title';
      titleLink.href = noteURL(note.rel, q);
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
        row.href = noteURL(note.rel, q);

        var line = document.createElement('span');
        line.className = 'search-line';
        line.textContent = 'line ' + m.line + ' — ';
        row.appendChild(line);

        var snippet = document.createElement('span');
        snippet.className = 'search-snippet';
        appendMarked(snippet, m.snippet || '', tokens);
        row.appendChild(snippet);

        list.appendChild(row);
      });
      article.appendChild(list);
      results.appendChild(article);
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

// Minimal quick results under the header box on every page except /search,
// where the full result list already lives.
(function () {
  'use strict';

  var form = document.querySelector('header.site form.search');
  var input = form && form.querySelector('input[name="q"]');
  var box = document.getElementById('quick-results');
  if (!form || !input || !box || document.getElementById('search-live')) return;
  // The home page has its own full-width live results; no dropdown there.
  if (document.getElementById('home-search')) return;

  var timer = null;
  var controller = null;

  function hide() {
    box.hidden = true;
    box.textContent = '';
  }

  function show(notes, q) {
    box.textContent = "";
    if (!notes.length) {
      hide();
      return;
    }
    notes.slice(0, 8).forEach(function (note) {
      var hit = document.createElement("article");
      hit.className = "hit quick-row";

      var heading = document.createElement("h2");
      var link = document.createElement("a");
      link.className = "quick-link";
      link.href = "/n/" + note.rel + "?q=" + encodeURIComponent(q);
      link.textContent = note.title || note.rel;
      heading.appendChild(link);
      hit.appendChild(heading);

      var meta = document.createElement("p");
      meta.className = "meta";
      var parts = [];
      if (note.tags && note.tags.length) parts.push(note.tags.join(" · "));
      if (note.matches && note.matches.length) {
        parts.push(note.matches.length + " match");
      }
      meta.textContent = parts.join(" — ");
      hit.appendChild(meta);

      if (note.matches && note.matches.length) {
        var snippet = document.createElement("p");
        snippet.className = "snippet";
        snippet.textContent = note.matches[0].snippet;
        hit.appendChild(snippet);
      }
      box.appendChild(hit);
    });
    box.hidden = false;
  }

  function run(q) {
    if (controller) controller.abort();
    if (!q.trim()) {
      hide();
      return;
    }
    controller = new AbortController();
    fetch('/search.json?q=' + encodeURIComponent(q) + abyssAuthorQS(), { signal: controller.signal })
      .then(function (response) { return response.ok ? response.json() : { notes: [] }; })
      .then(function (data) { show(data.notes || [], q); })
      .catch(function () {});
  }

  input.addEventListener('input', function () {
    if (timer) window.clearTimeout(timer);
    timer = window.setTimeout(function () { run(input.value); }, 140);
  });

  input.addEventListener('keydown', function (event) {
    var rows = box.querySelectorAll("a.quick-link");
    if (event.key === 'Escape') {
      hide();
      return;
    }
    if (!rows.length) return;
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      rows[0].focus();
    }
  });

  box.addEventListener('keydown', function (event) {
    var rows = Array.prototype.slice.call(box.querySelectorAll("a.quick-link"));
    var i = rows.indexOf(document.activeElement);
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      rows[(i + 1) % rows.length].focus();
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      if (i <= 0) input.focus();
      else rows[i - 1].focus();
    } else if (event.key === 'Escape') {
      hide();
      input.focus();
    }
  });

  document.addEventListener('click', function (event) {
    if (!form.contains(event.target)) hide();
  });
})();

// Home: typing in the header replaces the note list with search results, laid
// out exactly like the /search page.
(function () {
  'use strict';

  var home = document.getElementById('home-search');
  var browse = document.getElementById('home-browse');
  var results = document.getElementById('home-search-results');
  var status = document.getElementById('home-search-status');
  var form = document.querySelector('header.site form.search');
  var input = form && form.querySelector('input[name="q"]');
  if (!home || !browse || !results || !status || !input) return;
  if (document.getElementById('search-live')) return;

  var timer = null;
  var controller = null;

  function hit(note, q) {
    var article = document.createElement('article');
    article.className = 'hit';
    var h2 = document.createElement('h2');
    var link = document.createElement('a');
    link.href = '/n/' + note.rel + '?q=' + encodeURIComponent(q);
    link.textContent = note.title || note.rel;
    h2.appendChild(link);
    article.appendChild(h2);

    var meta = document.createElement('p');
    meta.className = 'meta';
    var parts = [];
    if (note.tags && note.tags.length) parts.push(note.tags.join(' · '));
    if (note.matches && note.matches.length) parts.push(note.matches.length + ' match');
    meta.textContent = parts.join(' — ');
    article.appendChild(meta);

    if (note.matches && note.matches.length) {
      var snippet = document.createElement('p');
      snippet.className = 'snippet';
      snippet.textContent = note.matches[0].snippet;
      article.appendChild(snippet);
    }
    return article;
  }

  function render(notes, q) {
    results.textContent = '';
    if (!notes.length) {
      status.textContent = 'no matches for “' + q + '”';
      return;
    }
    status.textContent = notes.length + ' result(s) for “' + q + '”';
    notes.forEach(function (note) { results.appendChild(hit(note, q)); });
  }

  function search(q) {
    if (controller) controller.abort();
    if (!q.trim()) {
      home.hidden = true;
      browse.hidden = false;
      return;
    }
    controller = new AbortController();
    fetch('/search.json?q=' + encodeURIComponent(q) + abyssAuthorQS(), { signal: controller.signal })
      .then(function (r) { return r.ok ? r.json() : { notes: [] }; })
      .then(function (data) {
        home.hidden = false;
        browse.hidden = true;
        render(data.notes || [], q);
      })
      .catch(function () {});
  }

  input.addEventListener('input', function () {
    if (timer) window.clearTimeout(timer);
    timer = window.setTimeout(function () { search(input.value); }, 160);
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
