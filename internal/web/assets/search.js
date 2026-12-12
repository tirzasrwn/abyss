// Live search. Progressive enhancement: the server-rendered /search list stays
// in the page for no-JS use, and this script replaces it once it finds
// #search-live. Every note text node is built with textContent, never innerHTML.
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
    fetch('/search.json?q=' + encodeURIComponent(q), {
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
