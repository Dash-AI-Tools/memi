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
