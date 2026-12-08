// Memi progressive enhancement. Everything here is optional: pages work
// without JavaScript.
(function () {
  "use strict";

  // Lets CSS reveal controls that only make sense with JavaScript.
  document.documentElement.classList.add("js");

  // Copy buttons: <button type="button" data-copy="#element-id"> copies the
  // element's text; data-copy-text="literal" copies a literal string.
  document.addEventListener("click", function (e) {
    var btn = e.target.closest("[data-copy],[data-copy-text]");
    if (!btn) return;
    var text = btn.getAttribute("data-copy-text");
    if (text === null) {
      var el = document.querySelector(btn.getAttribute("data-copy"));
      if (!el) return;
      text = el.value !== undefined && el.tagName !== "PRE" && el.tagName !== "CODE" ? el.value : el.textContent;
    }
    var done = function () {
      var label = btn.getAttribute("data-label") || btn.textContent;
      btn.setAttribute("data-label", label);
      btn.textContent = "Copied";
      clearTimeout(btn._t);
      btn._t = setTimeout(function () { btn.textContent = label; }, 1800);
    };
    var fallback = function () {
      var ta = document.createElement("textarea");
      ta.value = text; ta.setAttribute("readonly", "");
      ta.style.position = "fixed"; ta.style.opacity = "0";
      document.body.appendChild(ta); ta.select();
      try { document.execCommand("copy"); done(); } catch (err) { /* ignore */ }
      document.body.removeChild(ta);
    };
    if (navigator.clipboard && window.isSecureContext) {
      navigator.clipboard.writeText(text).then(done, fallback);
    } else { fallback(); }
  });

  // Confirm before submitting: <form data-confirm="Delete this?">.
  document.addEventListener("submit", function (e) {
    var msg = e.target.getAttribute && e.target.getAttribute("data-confirm");
    if (msg && !window.confirm(msg)) e.preventDefault();
  });

  // Repeated rows. Markup:
  //   <div data-rows> <div data-rows-list> ...rows... </div>
  //     <template data-rows-template> row html; "__i__" is replaced by an index </template>
  //     <button type="button" data-rows-add>Add row</button> </div>
  // and inside a row: <button type="button" data-rows-remove>Remove</button>.
  // A template may name another placeholder with data-rows-token (nested lists).
  // Put the <template> before the list so nested boxes find their own.
  document.addEventListener("click", function (e) {
    var add = e.target.closest("[data-rows-add]");
    if (add) {
      var box = add.closest("[data-rows]");
      var tpl = box.querySelector("template[data-rows-template]");
      var list = box.querySelector("[data-rows-list]");
      var n = parseInt(box.getAttribute("data-rows-next") || String(list.children.length), 10);
      var token = tpl.getAttribute("data-rows-token") || "__i__";
      box.setAttribute("data-rows-next", String(n + 1));
      var holder = document.createElement("div");
      holder.innerHTML = tpl.innerHTML.split(token).join(String(n));
      var first = null;
      while (holder.firstElementChild) {
        if (!first) first = holder.firstElementChild;
        list.appendChild(holder.firstElementChild);
      }
      var focusable = first && first.querySelector("input,select,textarea");
      if (focusable) focusable.focus();
      return;
    }
    var rm = e.target.closest("[data-rows-remove]");
    if (rm) {
      var row = rm.closest("[data-row]") || rm.parentElement;
      row.parentElement.removeChild(row);
    }
  });

  // Close open <details> menus on outside click or Escape.
  function closeMenus(except) {
    document.querySelectorAll("details.menu[open]").forEach(function (d) { if (d !== except) d.removeAttribute("open"); });
  }
  document.addEventListener("click", function (e) { closeMenus(e.target.closest("details.menu")); });
  document.addEventListener("keydown", function (e) { if (e.key === "Escape") closeMenus(null); });

  // Focus the form-level error message so screen readers announce it.
  var err = document.getElementById("form-error");
  if (err) err.focus();
})();

// Widget refresh: landing tiles marked data-count count up once to the value
// already in the page. The final number is in the HTML, so nothing is hidden
// without JavaScript or with reduced motion.
(function () {
  "use strict";
  if (navigator.webdriver || !window.matchMedia || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  var els = document.querySelectorAll("[data-count]");
  if (!els.length) return;
  var start = null, dur = 1100;
  var items = [];
  els.forEach(function (el) {
    var node = el.firstChild;
    if (!node || node.nodeType !== 3) return;
    var text = node.nodeValue.trim();
    var target = parseFloat(text);
    if (!isFinite(target)) return;
    var dec = (text.split(".")[1] || "").length;
    items.push({ node: node, target: target, dec: dec, text: text });
    node.nodeValue = (0).toFixed(dec);
  });
  var ease = function (t) { return t === 1 ? 1 : 1 - Math.pow(2, -10 * t); };
  var step = function (ts) {
    if (start === null) start = ts;
    var t = Math.min(1, (ts - start) / dur);
    items.forEach(function (it) {
      it.node.nodeValue = t === 1 ? it.text : (it.target * ease(t)).toFixed(it.dec);
    });
    if (t < 1) requestAnimationFrame(step);
  };
  requestAnimationFrame(step);
})();

// Get started: while the guide waits for the agent, check progress every few
// seconds and move on when it changes. Without JavaScript the page offers a
// "Check again" link instead.
(function () {
  "use strict";
  var el = document.querySelector("[data-poll]");
  if (!el || !window.fetch) return;
  var url = el.getAttribute("data-poll"), stage = el.getAttribute("data-stage"), left = 225; // about 15 minutes
  function next() { if (--left > 0) setTimeout(tick, 4000); }
  function tick() {
    if (document.hidden) return next();
    fetch(url, { credentials: "same-origin", headers: { Accept: "application/json" } })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (d) {
        if (d && d.stage && d.stage !== stage) { window.location.assign("/app/start?at=" + encodeURIComponent(d.stage) + "#progress"); return; }
        next();
      }, next);
  }
  next();
})();


(function () {
  "use strict";
  // Keyboard shortcuts: "n" starts a new entry, "/" opens search and focuses it.
  document.addEventListener("keydown", function (e) {
    if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return;
    var t = e.target;
    if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName))) return;
    if (e.key === "n") {
      var nav = document.querySelector("[data-new]");
      if (nav) { e.preventDefault(); window.location.assign(nav.getAttribute("data-new")); }
    } else if (e.key === "/") {
      var q = document.getElementById("f-q");
      if (!q) return;
      e.preventDefault();
      var fold = q.closest("details");
      if (fold) fold.open = true;
      q.focus();
    }
  });

  // Dashboard editor: a folded view's summary follows its title as you type.
  document.addEventListener("input", function (e) {
    var t = e.target;
    if (!t.hasAttribute || !t.hasAttribute("data-vs-title")) return;
    var out = t.closest("details.view-set");
    out = out && out.querySelector(".vs-title");
    if (out) out.textContent = t.value.trim() || "New view";
  });

  // A link to a folded section (such as an error summary) opens it.
  function openTarget() {
    var id = window.location.hash.slice(1);
    var el = id && document.getElementById(id);
    if (el && el.tagName === "DETAILS") el.open = true;
  }
  window.addEventListener("hashchange", openTarget);
  openTarget();

  // Feed filters: an open side column on wide screens, a folded pill on narrow ones.
  var side = document.querySelector("[data-side-open]");
  if (side && window.matchMedia) {
    var wide = window.matchMedia("(min-width: 961px)");
    if (!wide.matches && !side.hasAttribute("data-keep-open")) side.open = false;
    side.querySelector("summary").addEventListener("click", function (e) { if (wide.matches) e.preventDefault(); });
    wide.addEventListener("change", function () { if (wide.matches) side.open = true; });
  }
})();
