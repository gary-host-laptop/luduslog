/* LudusLog progressive enhancement. The site works fully without this file. */
(function () {
  "use strict";

  function cookie(name) {
    var parts = document.cookie ? document.cookie.split("; ") : [];
    for (var i = 0; i < parts.length; i++) {
      var kv = parts[i].split("=");
      if (kv[0] === name) return decodeURIComponent(kv.slice(1).join("="));
    }
    return "";
  }

  // htmx sends its own requests; attach the CSRF token and ask for fragments.
  document.body.addEventListener("htmx:configRequest", function (evt) {
    var token = cookie("luduslog_csrf");
    if (token) evt.detail.headers["X-CSRF-Token"] = token;
  });

  // Keep htmx history entries from breaking scroll restoration.
  document.body.addEventListener("htmx:afterSwap", function () {
    document.querySelectorAll("[data-autofocus]").forEach(function (el) { el.focus(); });
  });

  // Quick rating: choosing a half star saves through the existing form. The
  // noscript Save button remains the fallback, and the guard stops a second
  // change from submitting while the first navigation is underway.
  var quickRateForm = document.querySelector(".quick-rate-form");
  if (quickRateForm) {
    var quickRateBusy = false;
    var quickRateInputs = Array.prototype.slice.call(quickRateForm.querySelectorAll('input[name="rating"]'));
    var quickRateLabels = Array.prototype.slice.call(quickRateForm.querySelectorAll(".quick-half"));
    var quickRateReadout = quickRateForm.querySelector("[data-quick-rate-value]");
    var quickRateScale = quickRateReadout ? (Number(quickRateReadout.getAttribute("data-scale")) || 5) : 5;
    function quickRateValue(el) {
      return Number(el.htmlFor.slice(3));
    }
    function checkedRating() {
      for (var i = 0; i < quickRateInputs.length; i++) {
        if (quickRateInputs[i].checked) return Number(quickRateInputs[i].value);
      }
      return 0;
    }
    function quickRateDisplay(value) {
      if (!value) return "\u2014";
      var shown = quickRateScale === 10 ? value : value / 2;
      var max = quickRateScale === 10 ? 10 : 5;
      shown = Math.round(shown * 10) / 10;
      return shown + " / " + max;
    }
    function showQuickRate(value) {
      if (quickRateReadout) quickRateReadout.textContent = quickRateDisplay(value);
    }
    function clearDropping() {
      quickRateLabels.forEach(function (label) { label.classList.remove("dropping"); });
      showQuickRate(checkedRating());
    }
    function previewDropped(hovered) {
      var current = checkedRating();
      quickRateLabels.forEach(function (label) {
        var value = quickRateValue(label);
        label.classList.toggle("dropping", current > 0 && hovered < current && value > hovered && value <= current);
      });
      showQuickRate(hovered);
    }
    var quickRateClearSlot = quickRateForm.querySelector(".rating-clear-slot");
    if (quickRateClearSlot) {
      quickRateClearSlot.addEventListener("mouseenter", function () { previewDropped(0); });
    }
    quickRateLabels.forEach(function (label) {
      label.addEventListener("mouseenter", function () { previewDropped(quickRateValue(label)); });
    });
    // Keep the preview alive across the gaps between stars and the clear button;
    // only leaving the whole control restores the saved rating.
    quickRateForm.addEventListener("mouseleave", clearDropping);
    quickRateForm.addEventListener("submit", function (evt) {
      if (quickRateBusy) {
        evt.preventDefault();
        return;
      }
      quickRateBusy = true;
    });
    quickRateInputs.forEach(function (input) {
      input.addEventListener("change", function () {
        showQuickRate(Number(input.value));
        if (quickRateBusy) return;
        if (quickRateForm.requestSubmit) quickRateForm.requestSubmit();
        else quickRateForm.submit();
      });
    });
    showQuickRate(checkedRating());
    window.addEventListener("pageshow", function () { quickRateBusy = false; });
  }

  // Shelf menus submit the chosen option directly. Keep one menu open at a
  // time, close on an outside click or Escape, and guard against double saves.
  document.querySelectorAll("[data-shelf-menu]").forEach(function (menu) {
    var form = menu.closest("form");
    if (!form) return;
    var summary = menu.querySelector("summary");
    var options = Array.prototype.slice.call(menu.querySelectorAll(".shelf-option"));
    var busy = false;
    function focusOption(index) {
      if (!options.length) return;
      if (index < 0) index = options.length - 1;
      if (index >= options.length) index = 0;
      options[index].focus();
    }
    function selectedIndex() {
      for (var i = 0; i < options.length; i++) {
        if (options[i].classList.contains("on")) return i;
      }
      return 0;
    }
    form.addEventListener("submit", function (evt) {
      if (busy) {
        evt.preventDefault();
        return;
      }
      busy = true;
    });
    menu.addEventListener("toggle", function () {
      if (!menu.open) return;
      document.querySelectorAll("[data-shelf-menu][open]").forEach(function (other) {
        if (other !== menu) other.open = false;
      });
    });
    summary.addEventListener("keydown", function (evt) {
      if (evt.key !== "ArrowDown" && evt.key !== "ArrowUp") return;
      evt.preventDefault();
      menu.open = true;
      focusOption(selectedIndex());
    });
    menu.addEventListener("keydown", function (evt) {
      if (evt.key !== "ArrowDown" && evt.key !== "ArrowUp" && evt.key !== "Home" && evt.key !== "End") return;
      var current = options.indexOf(document.activeElement);
      if (current < 0) return;
      evt.preventDefault();
      if (evt.key === "Home") focusOption(0);
      else if (evt.key === "End") focusOption(options.length - 1);
      else focusOption(current + (evt.key === "ArrowDown" ? 1 : -1));
    });
    menu.addEventListener("focusout", function () {
      window.setTimeout(function () {
        if (!menu.contains(document.activeElement)) menu.open = false;
      }, 0);
    });
    window.addEventListener("pageshow", function () { busy = false; });
  });
  document.addEventListener("click", function (evt) {
    document.querySelectorAll("[data-shelf-menu][open]").forEach(function (menu) {
      if (!menu.contains(evt.target)) menu.open = false;
    });
  });
  document.addEventListener("keydown", function (evt) {
    if (evt.key !== "Escape") return;
    var open = document.querySelector("[data-shelf-menu][open]");
    if (!open) return;
    open.open = false;
    var summary = open.querySelector("summary");
    if (summary) summary.focus();
  });

  // Theme toggle: dark ↔ light. "Match system" stays in Settings.
  var key = "luduslog-theme";
  function storedTheme() {
    try {
      var value = localStorage.getItem(key);
      return value === "light" || value === "dark" ? value : "";
    } catch (e) { return ""; }
  }
  function serverTheme() {
    var value = document.documentElement.getAttribute("data-theme");
    return value === "light" || value === "dark" || value === "contrast" ? value : "";
  }
  function currentTheme() {
    return storedTheme() || serverTheme() || "dark";
  }
  function labelTheme(mode) {
    var btn = document.getElementById("theme-toggle");
    if (!btn) return;
    btn.setAttribute("aria-label", "Theme: " + mode + ". Switch to " + (mode === "light" ? "dark" : "light") + " theme");
    btn.title = mode === "light" ? "Switch to dark theme" : "Switch to light theme";
  }
  function applyTheme(mode) {
    document.documentElement.setAttribute("data-theme", mode);
    labelTheme(mode);
  }
  var saved = storedTheme();
  if (saved) applyTheme(saved);

  var actions = document.querySelector(".header-actions");
  if (actions && !document.getElementById("theme-toggle")) {
    var btn = document.createElement("button");
    btn.id = "theme-toggle";
    btn.type = "button";
    btn.className = "icon-btn";
    btn.textContent = "◐";
    btn.addEventListener("click", function () {
      var next = currentTheme() === "light" ? "dark" : "light";
      try { localStorage.setItem(key, next); } catch (e) {}
      applyTheme(next);
    });
    actions.insertBefore(btn, actions.firstChild);
    labelTheme(currentTheme());
  }

  // Copy buttons: elements with data-copy copy their value and confirm briefly.
  document.addEventListener("click", function (evt) {
    var el = evt.target.closest("[data-copy]");
    if (!el) return;
    var text = el.getAttribute("data-copy");
    if (!navigator.clipboard) return;
    navigator.clipboard.writeText(text).then(function () {
      var old = el.textContent;
      el.textContent = "Copied!";
      setTimeout(function () { el.textContent = old; }, 1500);
    });
  });

  // Favourite games: native drag-and-drop writes the new order into a hidden
  // field and submits the reorder form. Arrow buttons still work without JS.
  var favList = document.querySelector("[data-favorite-list]");
  if (favList) {
    var orderForm = document.querySelector("[data-favorite-order]");
    var orderInput = document.querySelector("[data-favorite-order-input]");
    var dragged = null;
    var favItem = function (el) { return el && el.closest ? el.closest("[data-game-id]") : null; };
    favList.addEventListener("dragstart", function (evt) {
      dragged = favItem(evt.target);
      if (!dragged || !favList.contains(dragged)) return;
      dragged.classList.add("dragging");
      if (evt.dataTransfer) evt.dataTransfer.effectAllowed = "move";
    });
    favList.addEventListener("dragend", function () {
      if (dragged) dragged.classList.remove("dragging");
      dragged = null;
    });
    favList.addEventListener("dragover", function (evt) {
      evt.preventDefault();
      var over = favItem(evt.target);
      if (!dragged || !over || over === dragged || !favList.contains(over)) return;
      var rect = over.getBoundingClientRect();
      var horizontal = rect.width > rect.height;
      var after = horizontal ? ((evt.clientX - rect.left) > rect.width / 2) : ((evt.clientY - rect.top) > rect.height / 2);
      favList.insertBefore(dragged, after ? over.nextSibling : over);
    });
    favList.addEventListener("drop", function (evt) {
      evt.preventDefault();
      if (!orderForm || !orderInput) return;
      var ids = Array.prototype.map.call(favList.querySelectorAll("[data-game-id]"), function (el) {
        return el.getAttribute("data-game-id");
      }).filter(Boolean);
      orderInput.value = ids.join(",");
      orderForm.submit();
    });
  }

  // Favourite search: dropdown with covers, click adds immediately.
  document.querySelectorAll("[data-favorite-search]").forEach(function (wrap) {
    var input = wrap.querySelector("[data-favorite-search-input]");
    var results = wrap.querySelector("[data-favorite-search-results]");
    var addForm = wrap.querySelector("[data-favorite-add-form]");
    var addID = wrap.querySelector("[data-favorite-add-id]");
    var fallback = wrap.querySelector("[data-favorite-search-fallback]");
    if (!input || !results || !addForm || !addID) return;
    if (fallback) fallback.hidden = true;
    var timer = null;
    var controller = null;

    var clear = function () { results.innerHTML = ""; };
    var render = function (items) {
      clear();
      if (!items || items.length === 0) {
        if (input.value.trim().length < 2) return;
        var empty = document.createElement("div");
        empty.className = "muted";
        empty.textContent = "No games found.";
        results.appendChild(empty);
        return;
      }
      items.forEach(function (g) {
        var btn = document.createElement("button");
        btn.type = "button";
        btn.className = "game-pick-result";
        var img = document.createElement("img");
        img.className = "game-pick-cover";
        img.src = g.Cover || "";
        img.alt = "";
        var meta = document.createElement("span");
        meta.className = "game-pick-meta";
        var title = document.createElement("strong");
        title.textContent = g.Title || "";
        meta.appendChild(title);
        if (g.ReleaseYear) {
          var year = document.createElement("span");
          year.className = "muted";
          year.textContent = String(g.ReleaseYear);
          meta.appendChild(year);
        }
        btn.appendChild(img);
        btn.appendChild(meta);
        btn.addEventListener("click", function () {
          addID.value = String(g.ID || "");
          if (addID.value) addForm.submit();
        });
        results.appendChild(btn);
      });
    };

    input.addEventListener("input", function () {
      var q = input.value.trim();
      if (timer) clearTimeout(timer);
      if (controller) { controller.abort(); controller = null; }
      if (q.length < 2) { clear(); return; }
      timer = setTimeout(function () {
        controller = new AbortController();
        fetch("/lists/game-search?q=" + encodeURIComponent(q), {
          headers: { "Accept": "application/json" },
          signal: controller.signal
        }).then(function (res) { return res.ok ? res.json() : []; })
          .then(render)
          .catch(function (err) { if (err && err.name !== "AbortError") clear(); });
      }, 220);
    });
    input.addEventListener("keydown", function (evt) {
      if (evt.key === "Escape") { clear(); input.blur(); }
    });
    document.addEventListener("click", function (evt) {
      if (!wrap.contains(evt.target)) clear();
    });
  });

  // Related-games tabs: without JS the section lists every group under its
  // heading; with it only the selected tab's group is visible.
  document.querySelectorAll("[data-related-tabs]").forEach(function (section) {
    var tabs = Array.prototype.slice.call(section.querySelectorAll('[role="tab"]'));
    var panels = Array.prototype.slice.call(section.querySelectorAll('[role="tabpanel"]'));
    if (!tabs.length) return;
    section.setAttribute("data-enhanced", "");
    var seeAll = section.querySelector("[data-related-see-all]");
    function select(index, focus) {
      tabs.forEach(function (tab, i) {
        var on = i === index;
        tab.setAttribute("aria-selected", on ? "true" : "false");
        tab.tabIndex = on ? 0 : -1;
        if (on && focus) tab.focus();
      });
      panels.forEach(function (panel, i) { panel.hidden = i !== index; });
      if (seeAll) {
        var href = tabs[index].getAttribute("data-see-all");
        seeAll.hidden = !href;
        if (href) seeAll.setAttribute("href", href);
      }
    }
    tabs.forEach(function (tab, i) {
      tab.addEventListener("click", function () { select(i, false); });
      tab.addEventListener("keydown", function (evt) {
        var next = -1;
        if (evt.key === "ArrowRight") next = (i + 1) % tabs.length;
        else if (evt.key === "ArrowLeft") next = (i - 1 + tabs.length) % tabs.length;
        else if (evt.key === "Home") next = 0;
        else if (evt.key === "End") next = tabs.length - 1;
        if (next >= 0) { evt.preventDefault(); select(next, true); }
      });
    });
    select(0, false);
  });

  // Spoiler toggles.
  document.addEventListener("click", function (evt) {
    var btn = evt.target.closest("[data-spoiler-toggle]");
    if (!btn) return;
    var target = document.getElementById(btn.getAttribute("data-spoiler-toggle"));
    if (target) target.hidden = !target.hidden;
  });

  // Account menu: native details handles opening and keyboard use. Close it
  // when clicking elsewhere or pressing Escape.
  function closeUserMenus(except) {
    document.querySelectorAll(".user-menu[open]").forEach(function (menu) {
      if (menu !== except) menu.removeAttribute("open");
    });
  }
  document.addEventListener("click", function (evt) {
    var menu = evt.target.closest(".user-menu");
    closeUserMenus(menu);
  });
  document.addEventListener("keydown", function (evt) {
    if (evt.key !== "Escape") return;
    var open = document.querySelector(".user-menu[open]");
    if (!open) return;
    open.removeAttribute("open");
    var summary = open.querySelector("summary");
    if (summary) summary.focus();
  });

  // Screenshot lightbox. Without dialog support the thumbnail links open the
  // full image in a new tab exactly as they do without JavaScript.
  var lightbox = document.getElementById("screenshot-lightbox");
  var shots = Array.prototype.slice.call(document.querySelectorAll("[data-lightbox]"));
  if (lightbox && lightbox.showModal && shots.length) {
    var lightboxImg = lightbox.querySelector("[data-lightbox-image]");
    var lightboxCount = lightbox.querySelector("[data-lightbox-count]");
    var shotIndex = 0;
    function showShot(index) {
      shotIndex = (index + shots.length) % shots.length;
      var link = shots[shotIndex];
      lightboxImg.src = link.getAttribute("data-full") || link.href;
      lightboxImg.alt = link.getAttribute("data-alt") || "Screenshot";
      lightboxCount.textContent = (shotIndex + 1) + " / " + shots.length;
    }
    shots.forEach(function (link, index) {
      link.addEventListener("click", function (evt) {
        evt.preventDefault();
        showShot(index);
        lightbox.showModal();
      });
    });
    lightbox.querySelector("[data-lightbox-prev]").addEventListener("click", function () { showShot(shotIndex - 1); });
    lightbox.querySelector("[data-lightbox-next]").addEventListener("click", function () { showShot(shotIndex + 1); });
    lightbox.addEventListener("click", function (evt) {
      if (evt.target === lightbox) lightbox.close();
    });
    lightbox.addEventListener("keydown", function (evt) {
      if (evt.key === "ArrowLeft") { evt.preventDefault(); showShot(shotIndex - 1); }
      if (evt.key === "ArrowRight") { evt.preventDefault(); showShot(shotIndex + 1); }
    });
    lightbox.addEventListener("close", function () {
      lightboxImg.removeAttribute("src");
      lightboxImg.alt = "";
    });
  }

  // Game-page quick actions. Native dialogs keep the hero card height stable;
  // the buttons stay hidden without JavaScript and the noscript forms are used.
  var actionDialogs = document.querySelectorAll("dialog.game-action-dialog");
  document.querySelectorAll("[data-dialog-open]").forEach(function (trigger) {
    trigger.addEventListener("click", function () {
      var dialog = document.getElementById(trigger.getAttribute("data-dialog-open"));
      if (!dialog || !dialog.showModal) return;
      dialog.showModal();
    });
  });
  actionDialogs.forEach(function (dialog) {
    dialog.addEventListener("click", function (evt) {
      if (evt.target !== dialog) return;
      // Clicks on the dialog's own padding target the dialog too, so only
      // close when the pointer landed outside the dialog box (the backdrop).
      var box = dialog.getBoundingClientRect();
      if (evt.clientX < box.left || evt.clientX > box.right || evt.clientY < box.top || evt.clientY > box.bottom) {
        dialog.close();
      }
    });
  });

  // No-cookie video player: the iframe is created only after a click, and
  // removed on close so playback stops and no further requests are made.
  var videoDialog = document.getElementById("video-player");
  var videoLinks = document.querySelectorAll("[data-video-id]");
  if (videoDialog && videoDialog.showModal && videoLinks.length) {
    var videoFrame = videoDialog.querySelector("[data-video-frame]");
    videoLinks.forEach(function (link) {
      link.addEventListener("click", function (evt) {
        evt.preventDefault();
        var frame = document.createElement("iframe");
        frame.src = "https://www.youtube-nocookie.com/embed/" + encodeURIComponent(link.getAttribute("data-video-id")) + "?autoplay=1&rel=0";
        frame.title = link.textContent.trim();
        frame.allow = "autoplay; encrypted-media; picture-in-picture";
        frame.setAttribute("allowfullscreen", "");
        frame.setAttribute("referrerpolicy", "strict-origin-when-cross-origin");
        videoFrame.replaceChildren(frame);
        videoDialog.showModal();
      });
    });
    videoDialog.addEventListener("click", function (evt) {
      if (evt.target === videoDialog) videoDialog.close();
    });
    videoDialog.addEventListener("close", function () {
      videoFrame.replaceChildren();
    });
  }

  // Log editor tabs. Each panel owns its own form, so switching tabs switches
  // which form the sticky header save button submits. Without JavaScript all
  // panels and their save buttons remain visible.
  document.querySelectorAll("[data-log-tabs]").forEach(function (root) {
    var tabs = Array.prototype.slice.call(root.querySelectorAll("[data-log-tab]"));
    var panels = Array.prototype.slice.call(root.querySelectorAll("[data-log-panel]"));
    if (!tabs.length || !panels.length) return;
    root.setAttribute("data-enhanced", "");
    function select(key, focus) {
      tabs.forEach(function (tab) {
        var on = tab.getAttribute("data-log-tab") === key;
        tab.setAttribute("aria-selected", on ? "true" : "false");
        tab.tabIndex = on ? 0 : -1;
        if (on && focus) tab.focus();
      });
      panels.forEach(function (panel) {
        panel.hidden = panel.getAttribute("data-log-panel") !== key;
      });
      root.querySelectorAll("[data-log-save]").forEach(function (btn) {
        btn.hidden = btn.getAttribute("data-log-save") !== key;
      });
      if (history.replaceState) {
        var url = new URL(window.location.href);
        url.searchParams.set("tab", key);
        history.replaceState(null, "", url.toString().replace(/[?&]tab=logs$/, ""));
      }
    }
    var initial = "logs";
    tabs.forEach(function (tab) {
      if (tab.getAttribute("aria-selected") === "true") initial = tab.getAttribute("data-log-tab");
    });
    var hash = (window.location.hash || "").replace("#", "");
    if (hash && tabs.some(function (tab) { return tab.getAttribute("data-log-tab") === hash; })) initial = hash;
    tabs.forEach(function (tab, i) {
      tab.addEventListener("click", function () { select(tab.getAttribute("data-log-tab"), false); });
      tab.addEventListener("keydown", function (evt) {
        var next = -1;
        if (evt.key === "ArrowRight") next = (i + 1) % tabs.length;
        else if (evt.key === "ArrowLeft") next = (i - 1 + tabs.length) % tabs.length;
        else if (evt.key === "Home") next = 0;
        else if (evt.key === "End") next = tabs.length - 1;
        if (next < 0) return;
        evt.preventDefault();
        select(tabs[next].getAttribute("data-log-tab"), true);
      });
    });
    select(initial, false);
  });

  // Journal day chips: fill any empty date inputs in the nearest form with
  // today's date, leaving dates the user already typed alone.
  document.querySelectorAll("[data-today]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var form = btn.closest("form");
      if (!form) return;
      var today = new Date().toISOString().slice(0, 10);
      form.querySelectorAll('input[type="date"]').forEach(function (input) {
        if (!input.value) input.value = today;
      });
    });
  });

  // Games page filters. Each control only mirrors what the plain form would
  // submit, so the page keeps working when this file is unavailable.
  var gamesForm = document.querySelector("[data-games-filters]");
  if (gamesForm) {
    // Rating slider: keep the thumbs from crossing, paint the selected span
    // and mirror the star values into the hidden min/max fields.
    var range = gamesForm.querySelector("[data-range-slider]");
    if (range) {
      var rangeMin = range.querySelector("[data-range-min]");
      var rangeMax = range.querySelector("[data-range-max]");
      var rangeFill = range.querySelector("[data-range-fill]");
      var hiddenMin = range.querySelector("[data-rating-min]");
      var hiddenMax = range.querySelector("[data-rating-max]");
      var ratingLabel = gamesForm.querySelector("[data-rating-label]");
      var gamesScale = Number(gamesForm.getAttribute("data-rating-scale")) || 5;
      var lo = parseFloat(rangeMin.min) || 0;
      var hi = parseFloat(rangeMax.max) || 5;
      var ratingNumber = function (value) {
        var n = gamesScale === 10 ? value * 2 : value;
        return Math.round(n * 10) / 10;
      };
      var syncRange = function (active) {
        var min = parseFloat(rangeMin.value);
        var max = parseFloat(rangeMax.value);
        if (min > max) {
          if (active === rangeMin) min = max;
          else max = min;
          rangeMin.value = min;
          rangeMax.value = max;
        }
        // The most recently touched thumb sits on top so equal thumbs separate.
        rangeMin.style.zIndex = active === rangeMin ? "5" : "3";
        rangeMax.style.zIndex = active === rangeMax ? "5" : "4";
        var span = hi - lo || 1;
        rangeFill.style.left = ((min - lo) / span * 100) + "%";
        rangeFill.style.width = ((max - min) / span * 100) + "%";
        if (hiddenMin) hiddenMin.value = min > lo ? String(min * 2) : "";
        if (hiddenMax) hiddenMax.value = max < hi ? String(max * 2) : "";
        if (ratingLabel) {
          var unit = gamesScale === 10 ? "" : "★";
          if (min === lo && max === hi) ratingLabel.textContent = "";
          else if (max === hi) ratingLabel.textContent = ratingNumber(min) + "+";
          else if (min === max) ratingLabel.textContent = ratingNumber(min) + unit;
          else ratingLabel.textContent = ratingNumber(min) + "–" + ratingNumber(max) + unit;
        }
      };
      [rangeMin, rangeMax].forEach(function (input) {
        input.addEventListener("pointerdown", function () { syncRange(input); });
        input.addEventListener("input", function () { syncRange(input); });
      });
      syncRange(null);
    }

    // Only one dropdown stays open at a time, and clicking outside closes it.
    var popovers = Array.prototype.slice.call(gamesForm.querySelectorAll("[data-filter-combo], [data-year-picker]"));
    popovers.forEach(function (popover) {
      popover.addEventListener("toggle", function () {
        if (!popover.open) return;
        popovers.forEach(function (other) {
          if (other !== popover) other.open = false;
        });
      });
    });
    document.addEventListener("click", function (evt) {
      popovers.forEach(function (popover) {
        if (popover.open && !popover.contains(evt.target)) popover.open = false;
      });
    });
    document.addEventListener("keydown", function (evt) {
      if (evt.key !== "Escape") return;
      popovers.forEach(function (popover) {
        if (!popover.open) return;
        popover.open = false;
        var summary = popover.querySelector("summary");
        if (summary) summary.focus();
      });
    });

    // Multi-select combos: in-panel search, empty message and selected count.
    gamesForm.querySelectorAll("[data-filter-combo]").forEach(function (combo) {
      var search = combo.querySelector("[data-combo-search]");
      var empty = combo.querySelector("[data-combo-empty]");
      var items = Array.prototype.slice.call(combo.querySelectorAll("[data-combo-item]"));
      var countEl = combo.closest(".filter-field") ? combo.closest(".filter-field").querySelector("[data-combo-count]") : null;
      if (search) {
        search.addEventListener("input", function () {
          var q = search.value.trim().toLowerCase();
          var shown = 0;
          items.forEach(function (item) {
            var match = !q || item.textContent.toLowerCase().indexOf(q) !== -1;
            item.hidden = !match;
            if (match) shown++;
          });
          if (empty) empty.hidden = shown > 0;
        });
      }
      var updateCount = function () {
        if (!countEl) return;
        var n = items.filter(function (item) {
          var box = item.querySelector('input[type="checkbox"]');
          return box && box.checked;
        }).length;
        countEl.textContent = n ? n + " selected" : "";
      };
      items.forEach(function (item) {
        var box = item.querySelector('input[type="checkbox"]');
        if (box) box.addEventListener("change", updateCount);
      });
      updateCount();
    });

    // Applied tag chips: clicking the × clears the matching checkbox and
    // reapplies the filters. Tags applied from a link have no checkbox, so
    // those are dropped from the query string instead.
    var selectedTags = gamesForm.querySelector("[data-selected-tags]");
    if (selectedTags) {
      selectedTags.addEventListener("click", function (evt) {
        var chip = evt.target.closest("[data-remove-tag]");
        if (!chip) return;
        var name = chip.getAttribute("data-remove-tag");
        var box = null;
        gamesForm.querySelectorAll('[data-tag-combo] input[type="checkbox"]').forEach(function (input) {
          if (!box && input.value === name) box = input;
        });
        if (box) {
          box.checked = false;
          box.dispatchEvent(new Event("change", { bubbles: true }));
          if (gamesForm.requestSubmit) gamesForm.requestSubmit();
          else gamesForm.submit();
          return;
        }
        var url = new URL(window.location.href);
        ["tag", "genre", "theme"].forEach(function (key) {
          var kept = url.searchParams.getAll(key).filter(function (value) { return value !== name; });
          url.searchParams.delete(key);
          kept.forEach(function (value) { url.searchParams.append(key, value); });
        });
        url.searchParams.delete("page");
        window.location.assign(url.toString());
      });
    }

    // Release status is a pair of toggle buttons writing one hidden field.
    var releaseInput = gamesForm.querySelector("[data-release-input]");
    var releaseButtons = Array.prototype.slice.call(gamesForm.querySelectorAll("[data-release-option]"));
    releaseButtons.forEach(function (btn) {
      btn.addEventListener("click", function () {
        var on = !btn.classList.contains("on");
        releaseButtons.forEach(function (other) {
          other.classList.remove("on");
          other.setAttribute("aria-pressed", "false");
        });
        if (on) {
          btn.classList.add("on");
          btn.setAttribute("aria-pressed", "true");
        }
        if (releaseInput) releaseInput.value = on ? btn.getAttribute("data-release-option") : "";
      });
    });

    // Year pickers page through one decade at a time.
    gamesForm.querySelectorAll("[data-year-picker]").forEach(function (picker) {
      var grid = picker.querySelector("[data-year-grid]");
      var decadeLabel = picker.querySelector("[data-year-decade]");
      var yearLabel = picker.querySelector("[data-year-label]");
      var yearInput = picker.querySelector("[data-year-input]");
      var prev = picker.querySelector("[data-year-prev]");
      var next = picker.querySelector("[data-year-next]");
      if (!grid || !yearInput) return;
      var buttons = Array.prototype.slice.call(grid.querySelectorAll("[data-year]"));
      var decades = [];
      buttons.forEach(function (btn) {
        var decade = Math.floor(parseInt(btn.getAttribute("data-year"), 10) / 10) * 10;
        if (decades.indexOf(decade) === -1) decades.push(decade);
      });
      if (!decades.length) return;
      decades.sort(function (a, b) { return a - b; });
      var selectedYear = parseInt(yearInput.value, 10);
      var current = isNaN(selectedYear) ? decades[decades.length - 1] : Math.floor(selectedYear / 10) * 10;
      if (decades.indexOf(current) === -1) current = decades[decades.length - 1];
      var render = function () {
        buttons.forEach(function (btn) {
          var year = parseInt(btn.getAttribute("data-year"), 10);
          var inDecade = Math.floor(year / 10) * 10 === current;
          btn.hidden = !inDecade;
          btn.classList.toggle("on", year === parseInt(yearInput.value, 10));
        });
        if (decadeLabel) decadeLabel.textContent = current + "s";
        if (prev) prev.disabled = decades.indexOf(current) <= 0;
        if (next) next.disabled = decades.indexOf(current) >= decades.length - 1;
      };
      buttons.forEach(function (btn) {
        btn.addEventListener("click", function () {
          yearInput.value = btn.getAttribute("data-year");
          if (yearLabel) yearLabel.textContent = yearInput.value;
          render();
          picker.open = false;
        });
      });
      if (prev) prev.addEventListener("click", function () {
        var i = decades.indexOf(current) - 1;
        if (i < 0) return;
        current = decades[i];
        render();
      });
      if (next) next.addEventListener("click", function () {
        var i = decades.indexOf(current) + 1;
        if (i >= decades.length) return;
        current = decades[i];
        render();
      });
      render();
    });
  }

  // Journal calendar. The server renders the current month; this keeps day
  // selection, month paging and the per-day session forms in sync afterwards.
  var journalCalendar = document.querySelector("[data-journal-calendar]");
  if (journalCalendar) {
    var journalPanel = journalCalendar.closest(".log-journal-grid");
    var journalGrid = journalCalendar.querySelector("[data-calendar-grid]");
    var journalMonth = journalCalendar.querySelector("[data-calendar-month]");
    var journalYear = journalCalendar.querySelector("[data-calendar-year]");
    var journalDays = (journalCalendar.getAttribute("data-journal-days") || "").split(",").filter(Boolean);
    var journalSelected = journalCalendar.getAttribute("data-initial-day") || "";
    var journalDayLabel = journalPanel.querySelector("[data-journal-day-label]");
    var journalChoices = journalPanel.querySelector("[data-journal-choices]");
    var journalChoiceList = journalPanel.querySelector("[data-journal-choice-list]");
    var journalStatus = journalPanel.querySelector("[data-journal-status]");
    var journalForms = journalPanel.querySelector("[data-journal-forms]");
    var journalCreate = journalForms.querySelector("[data-session-create]");
    var journalAdd = journalPanel.querySelector("[data-journal-add-another]");
    var journalEntries = Array.prototype.slice.call(journalForms.querySelectorAll("[data-session-entry]")).filter(function (entry) {
      return entry !== journalCreate;
    });
    var journalDialog = document.getElementById("session-day-dialog");
    var journalDirty = false;
    var journalPending = "";
    var journalMinYear = parseInt(journalCalendar.getAttribute("data-min-year"), 10) || 1970;
    var journalMaxYear = parseInt(journalCalendar.getAttribute("data-max-year"), 10) || new Date().getFullYear();

    var pad2 = function (n) { return (n < 10 ? "0" : "") + n; };
    var isoDay = function (y, m, d) { return y + "-" + pad2(m) + "-" + pad2(d); };
    var entryDays = function (entry) {
      return (entry.getAttribute("data-session-days") || "").split(",").filter(Boolean);
    };
    var dayLabel = function (day) {
      var parts = day.split("-").map(Number);
      if (parts.length !== 3) return day;
      var date = new Date(parts[0], parts[1] - 1, parts[2]);
      return date.toLocaleDateString(undefined, { weekday: "short", day: "numeric", month: "short", year: "numeric" });
    };
    var storeDay = function (day) {
      try { window.sessionStorage.setItem("luduslog:journal-day", day); } catch (err) { /* private mode */ }
    };

    var paintGrid = function () {
      var year = parseInt(journalYear.value, 10);
      var month = parseInt(journalMonth.value, 10);
      while (journalGrid.children.length > 7) {
        journalGrid.removeChild(journalGrid.lastChild);
      }
      var first = new Date(year, month - 1, 1);
      var offset = (first.getDay() + 6) % 7;
      var total = new Date(year, month, 0).getDate();
      for (var blank = 0; blank < offset; blank++) {
        var spacer = document.createElement("span");
        spacer.className = "calendar-day out";
        journalGrid.appendChild(spacer);
      }
      for (var d = 1; d <= total; d++) {
        var day = isoDay(year, month, d);
        var btn = document.createElement("button");
        btn.type = "button";
        btn.className = "calendar-day";
        btn.setAttribute("data-day", day);
        btn.textContent = d;
        if (journalDays.indexOf(day) !== -1) {
          btn.classList.add("played");
          btn.title = "Played this day";
        }
        if (day === journalSelected) btn.classList.add("selected");
        journalGrid.appendChild(btn);
      }
    };

    var setDayFields = function (root, day) {
      root.querySelectorAll('input[name="days"]').forEach(function (input) { input.value = day; });
    };
    var resetEntry = function (entry) {
      entry.querySelectorAll("input, textarea, select").forEach(function (field) {
        if (field.type === "hidden" || field.name === "_csrf" || field.name === "return_to") return;
        if (field.tagName === "SELECT") { field.selectedIndex = 0; return; }
        if (field.type === "checkbox" || field.type === "radio") { field.checked = false; return; }
        field.value = "";
      });
    };
    var showEntry = function (entry) {
      journalEntries.concat([journalCreate]).forEach(function (item) { item.hidden = item !== entry; });
    };
    var renderChoices = function (matching, active) {
      if (!journalChoices || !journalChoiceList) return;
      journalChoiceList.replaceChildren();
      if (matching.length < 2) { journalChoices.hidden = true; return; }
      matching.forEach(function (entry) {
        var button = document.createElement("button");
        button.type = "button";
        button.className = "linklike";
        button.setAttribute("data-session-choice", entry.getAttribute("data-session-id") || "");
        button.textContent = entry.getAttribute("data-session-summary") || "Session";
        if (entry === active) button.setAttribute("aria-current", "true");
        journalChoiceList.appendChild(button);
      });
      journalChoices.hidden = false;
    };

    var selectJournalDay = function (day) {
      journalSelected = day;
      storeDay(day);
      if (journalDayLabel) journalDayLabel.textContent = dayLabel(day);
      setDayFields(journalCreate, day);
      if (journalStatus) journalStatus.textContent = "";
      var matching = journalEntries.filter(function (entry) { return entryDays(entry).indexOf(day) !== -1; });
      if (matching.length === 0) {
        resetEntry(journalCreate);
        setDayFields(journalCreate, day);
        showEntry(journalCreate);
        renderChoices([], null);
        if (journalAdd) journalAdd.hidden = true;
      } else {
        showEntry(matching[0]);
        renderChoices(matching, matching[0]);
        if (journalAdd) journalAdd.hidden = false;
      }
      journalGrid.querySelectorAll("[data-day]").forEach(function (btn) {
        btn.classList.toggle("selected", btn.getAttribute("data-day") === day);
      });
      journalDirty = false;
    };

    // Restore the day after a save-and-switch reload.
    try {
      var remembered = window.sessionStorage.getItem("luduslog:journal-day");
      if (remembered && remembered.indexOf("-") > 0) {
        var rememberedParts = remembered.split("-").map(Number);
        journalSelected = remembered;
        journalMonth.value = String(rememberedParts[1]);
        journalYear.value = String(rememberedParts[0]);
      }
    } catch (err) { /* private mode */ }

    paintGrid();
    if (journalSelected) selectJournalDay(journalSelected);

    journalGrid.addEventListener("click", function (evt) {
      var btn = evt.target.closest("[data-day]");
      if (!btn) return;
      var day = btn.getAttribute("data-day");
      if (!day || day === journalSelected) return;
      if (journalDirty && journalDialog && journalDialog.showModal) {
        journalPending = day;
        journalDialog.showModal();
        return;
      }
      selectJournalDay(day);
    });

    var pageJournal = function (step) {
      var month = parseInt(journalMonth.value, 10) + step;
      var year = parseInt(journalYear.value, 10);
      if (month < 1) { month = 12; year -= 1; }
      if (month > 12) { month = 1; year += 1; }
      if (year < journalMinYear || year > journalMaxYear) return;
      journalMonth.value = String(month);
      journalYear.value = String(year);
      paintGrid();
    };
    var prev = journalCalendar.querySelector("[data-calendar-prev]");
    var next = journalCalendar.querySelector("[data-calendar-next]");
    if (prev) prev.addEventListener("click", function () { pageJournal(-1); });
    if (next) next.addEventListener("click", function () { pageJournal(1); });
    journalMonth.addEventListener("change", paintGrid);
    journalYear.addEventListener("change", paintGrid);

    if (journalChoiceList) {
      journalChoiceList.addEventListener("click", function (evt) {
        var button = evt.target.closest("[data-session-choice]");
        if (!button) return;
        var id = button.getAttribute("data-session-choice");
        var entry = journalEntries.filter(function (item) { return item.getAttribute("data-session-id") === id; })[0];
        if (!entry) return;
        showEntry(entry);
        renderChoices(journalEntries.filter(function (item) { return entryDays(item).indexOf(journalSelected) !== -1; }), entry);
      });
    }

    if (journalAdd) {
      journalAdd.addEventListener("click", function () {
        resetEntry(journalCreate);
        setDayFields(journalCreate, journalSelected);
        showEntry(journalCreate);
        if (journalChoices) journalChoices.hidden = true;
        journalAdd.hidden = true;
        var note = journalCreate.querySelector('textarea[name="note"]');
        if (note) note.focus();
      });
    }

    journalForms.addEventListener("input", function (evt) {
      if (!evt.target.closest("[data-unsaved-ignore]")) return;
      journalDirty = true;
    });
    journalForms.addEventListener("change", function (evt) {
      if (!evt.target.closest("[data-unsaved-ignore]")) return;
      journalDirty = true;
    });
    journalForms.addEventListener("submit", function () { journalDirty = false; }, true);

    if (journalDialog) {
      var sessionStay = journalDialog.querySelector("[data-session-stay]");
      var sessionDiscard = journalDialog.querySelector("[data-session-discard]");
      var sessionSaveSwitch = journalDialog.querySelector("[data-session-save-switch]");
      if (sessionStay) sessionStay.addEventListener("click", function () {
        journalPending = "";
        journalDialog.close();
      });
      if (sessionDiscard) sessionDiscard.addEventListener("click", function () {
        journalDirty = false;
        journalDialog.close();
        if (journalPending) selectJournalDay(journalPending);
        journalPending = "";
      });
      if (sessionSaveSwitch) sessionSaveSwitch.addEventListener("click", function () {
        var form = journalForms.querySelector("[data-session-entry]:not([hidden]) form.journal-session-form");
        if (!form) { journalDialog.close(); return; }
        var payload = new URLSearchParams(new FormData(form));
        fetch(form.action, {
          method: "POST",
          body: payload,
          credentials: "same-origin",
          headers: { "X-Requested-With": "fetch" }
        }).then(function (resp) {
          if (!resp.ok) throw new Error("save failed");
          journalDirty = false;
          if (journalPending) storeDay(journalPending);
          window.location.reload();
        }).catch(function () {
          if (journalStatus) journalStatus.textContent = "Could not save this session. Try again.";
          journalDialog.close();
        });
      });
    }
  }

  // Unsaved-changes guard for the log editor.
  var unsavedGuard = document.querySelector("[data-unsaved-guard]");
  if (unsavedGuard) {
    var unsavedDialog = document.getElementById("unsaved-dialog");
    var unsavedDirty = false;
    var unsavedPending = "";
    var markDirty = function (evt) {
      if (evt.target.closest("[data-unsaved-ignore]")) return;
      unsavedDirty = true;
    };
    unsavedGuard.addEventListener("input", markDirty, true);
    unsavedGuard.addEventListener("change", markDirty, true);
    unsavedGuard.addEventListener("submit", function () { unsavedDirty = false; }, true);

    window.addEventListener("beforeunload", function (evt) {
      if (!unsavedDirty) return;
      evt.preventDefault();
      evt.returnValue = "";
    });

    document.addEventListener("click", function (evt) {
      if (!unsavedDirty) return;
      if (evt.defaultPrevented || evt.button !== 0 || evt.metaKey || evt.ctrlKey || evt.shiftKey || evt.altKey) return;
      var link = evt.target.closest && evt.target.closest("a[href]");
      if (!link || link.target === "_blank" || link.hasAttribute("download")) return;
      if (link.closest("[data-unsaved-ignore]") || link.closest("dialog")) return;
      var href = link.getAttribute("href");
      if (!href || href.charAt(0) === "#" || href.indexOf("javascript:") === 0) return;
      evt.preventDefault();
      unsavedPending = link.href;
      if (unsavedDialog && unsavedDialog.showModal) unsavedDialog.showModal();
      else if (window.confirm("Leave without saving your changes?")) window.location.assign(unsavedPending);
    });

    if (unsavedDialog) {
      var unsavedStay = unsavedDialog.querySelector("[data-unsaved-stay]");
      var unsavedLeave = unsavedDialog.querySelector("[data-unsaved-leave]");
      if (unsavedStay) unsavedStay.addEventListener("click", function () {
        unsavedPending = "";
        unsavedDialog.close();
      });
      if (unsavedLeave) unsavedLeave.addEventListener("click", function () {
        unsavedDirty = false;
        unsavedDialog.close();
        if (unsavedPending) window.location.assign(unsavedPending);
      });
    }

    // Game-level auto-save: the shelf is a submit menu, Times played saves here.
    document.querySelectorAll("[data-game-save]").forEach(function (form) {
      var status = form.querySelector("[data-game-save-status]");
      var timer = null;
      form.addEventListener("change", function () {
        if (timer) window.clearTimeout(timer);
        if (status) status.textContent = "Saving…";
        timer = window.setTimeout(function () {
          fetch(form.action, {
            method: "POST",
            body: new URLSearchParams(new FormData(form)),
            credentials: "same-origin",
            headers: { "X-Requested-With": "fetch" }
          }).then(function (resp) {
            if (status) status.textContent = resp.ok ? "Saved" : "Could not save";
            if (resp.ok) window.setTimeout(function () { if (status) status.textContent = ""; }, 1800);
          }).catch(function () {
            if (status) status.textContent = "Could not save";
          });
        }, 250);
      });
    });
  }

  // Feed composer: target selection, session/review/reply modes and game search.
  var feedComposer = document.querySelector("[data-feed-composer]");
  if (feedComposer) {
    var composerForm = feedComposer.querySelector("[data-composer-form]");
    var composerText = feedComposer.querySelector("[data-composer-text]");
    var composerSubmit = feedComposer.querySelector("[data-composer-submit]");
    var composerLabel = feedComposer.querySelector("[data-composer-label-text]");
    var composerEditor = feedComposer.querySelector("[data-composer-editor]");
    var composerTargetsBox = feedComposer.querySelector("[data-composer-target-list]");
    var composerActions = Array.prototype.slice.call(feedComposer.querySelectorAll("[data-composer-action]"));
    var composerFields = Array.prototype.slice.call(feedComposer.querySelectorAll("[data-composer-fields]"));
    var composerReplyBanner = feedComposer.querySelector("[data-composer-reply-banner]");
    var composerReplyName = feedComposer.querySelector("[data-composer-reply-name]");
    var composerCancelReply = feedComposer.querySelector("[data-composer-cancel]");
    var composerSubject = feedComposer.querySelector("[data-composer-subject-id]");
    var composerMode = "session";
    var composerCurrent = {
      slug: feedComposer.getAttribute("data-default-slug") || "",
      logId: feedComposer.getAttribute("data-default-log") || "",
      gameId: feedComposer.getAttribute("data-default-game-id") || "0"
    };

    var composerHasLog = function () { return composerCurrent.logId && composerCurrent.logId !== "0"; };
    var composerHasGame = function () { return composerCurrent.slug !== ""; };
    var composerAction = function () {
      if (composerMode === "reply") return "/comments";
      if (composerMode === "review") return composerHasLog() ? "/logs/" + composerCurrent.logId + "/review" : "#";
      if (composerHasLog()) return "/logs/" + composerCurrent.logId + "/sessions";
      return composerHasGame() ? "/games/" + composerCurrent.slug + "/sessions" : "#";
    };
    var composerReady = function () {
      if (composerMode === "reply") return true;
      if (composerMode === "review") return composerHasLog();
      return composerHasGame();
    };
    var syncComposer = function () {
      if (!composerForm) return;
      composerForm.setAttribute("action", composerAction());
      composerFields.forEach(function (field) {
        var on = field.getAttribute("data-composer-fields") === composerMode;
        field.hidden = !on;
        field.disabled = !on;
      });
      if (composerText) {
        if (composerMode === "review") composerText.setAttribute("name", "review");
        else if (composerMode === "reply") composerText.setAttribute("name", "body");
        else composerText.setAttribute("name", "note");
      }
      if (composerLabel) {
        composerLabel.textContent = composerMode === "review" ? "Your review" : composerMode === "reply" ? "Your reply" : "What happened?";
      }
      if (composerSubmit) {
        composerSubmit.textContent = composerMode === "review" ? "Post review" : composerMode === "reply" ? "Post reply" : "Post session";
        composerSubmit.disabled = !composerReady();
      }
      if (composerText) composerText.disabled = !composerReady();
      composerActions.forEach(function (button) {
        var kind = button.getAttribute("data-composer-action");
        var active = kind === composerMode;
        button.setAttribute("aria-pressed", active ? "true" : "false");
        button.disabled = composerMode === "reply" || (kind === "review" && !composerHasLog()) || (kind === "session" && !composerHasGame());
      });
      if (composerEditor) {
        var href = composerHasGame() ? "/games/" + composerCurrent.slug + "/log" : "#";
        if (composerHasGame() && composerHasLog()) href += "?log=" + composerCurrent.logId + "&tab=logs";
        composerEditor.setAttribute("href", href);
      }
    };
    var paintTargets = function () {
      if (!composerTargetsBox) return;
      composerTargetsBox.querySelectorAll("[data-composer-target]").forEach(function (button) {
        var on = button.getAttribute("data-game-slug") === composerCurrent.slug &&
          (button.getAttribute("data-log-id") || "") === (composerCurrent.logId || "");
        button.classList.toggle("selected", on);
        button.setAttribute("aria-pressed", on ? "true" : "false");
      });
    };
    var applyTarget = function (button) {
      if (!button) return;
      composerCurrent.slug = button.getAttribute("data-game-slug") || "";
      composerCurrent.gameId = button.getAttribute("data-game-id") || "0";
      composerCurrent.logId = button.getAttribute("data-log-id") || "";
      if (composerTargetsBox && !composerTargetsBox.contains(button)) {
        composerTargetsBox.replaceChildren(button.cloneNode(true));
        paintTargets();
      } else {
        paintTargets();
      }
      if (composerMode === "review" && !composerHasLog()) composerMode = "session";
      syncComposer();
    };

    if (composerTargetsBox) {
      composerTargetsBox.addEventListener("click", function (evt) {
        applyTarget(evt.target.closest("[data-composer-target]"));
      });
    }
    composerActions.forEach(function (button) {
      button.addEventListener("click", function () {
        if (button.disabled) return;
        composerMode = button.getAttribute("data-composer-action");
        syncComposer();
        if (composerText) composerText.focus();
      });
    });

    var composerSearch = document.getElementById("composer-search-dialog");
    var composerSearchInput = feedComposer.querySelector("[data-composer-search-input]");
    var composerSearchResults = feedComposer.querySelector("[data-composer-search-results]");
    var runComposerSearch = function () {
      if (!composerSearchInput || !composerSearchResults) return;
      var q = composerSearchInput.value.trim();
      if (q.length < 2) {
        composerSearchResults.innerHTML = '<p class="muted">Type at least two characters.</p>';
        return;
      }
      composerSearchResults.innerHTML = '<p class="muted">Searching…</p>';
      fetch("/feed/composer/targets?q=" + encodeURIComponent(q), { credentials: "same-origin", headers: { "Accept": "text/html" } })
        .then(function (resp) { return resp.text(); })
        .then(function (html) {
          composerSearchResults.innerHTML = html || '<p class="muted">No matching games.</p>';
          composerSearchResults.querySelectorAll(".composer-target").forEach(function (button) {
            button.classList.remove("selected");
          });
        })
        .catch(function () {
          composerSearchResults.innerHTML = '<p class="muted">Search failed. Try again.</p>';
        });
    };
    var openSearch = feedComposer.querySelector("[data-composer-search-open]");
    if (openSearch && composerSearch) {
      openSearch.addEventListener("click", function () {
        if (composerSearch.showModal) composerSearch.showModal();
        if (composerSearchInput) composerSearchInput.focus();
      });
    }
    var searchSubmit = feedComposer.querySelector("[data-composer-search-submit]");
    if (searchSubmit) searchSubmit.addEventListener("click", runComposerSearch);
    if (composerSearchInput) {
      composerSearchInput.addEventListener("keydown", function (evt) {
        if (evt.key === "Enter") { evt.preventDefault(); runComposerSearch(); }
      });
    }
    if (composerSearchResults) {
      composerSearchResults.addEventListener("click", function (evt) {
        var button = evt.target.closest("[data-composer-target]");
        if (!button) return;
        applyTarget(button);
        if (composerSearch && composerSearch.close) composerSearch.close();
      });
    }
    var searchClose = feedComposer.querySelector("[data-composer-search-close]");
    if (searchClose && composerSearch) searchClose.addEventListener("click", function () { composerSearch.close(); });

    var replyDialog = document.getElementById("composer-reply-dialog");
    var enterReply = function (id, username) {
      if (!id) return;
      composerMode = "reply";
      if (composerSubject) composerSubject.value = id;
      if (composerReplyName) composerReplyName.textContent = username ? "@" + username : "this post";
      if (composerReplyBanner) composerReplyBanner.hidden = false;
      syncComposer();
      if (composerText) { composerText.focus(); }
      if (composerSearch && composerSearch.open) composerSearch.close();
    };
    var exitReply = function () {
      composerMode = "session";
      if (composerSubject) composerSubject.value = "";
      if (composerReplyBanner) composerReplyBanner.hidden = true;
      syncComposer();
    };
    if (composerCancelReply) composerCancelReply.addEventListener("click", exitReply);
    window.luduslogReply = enterReply;
    if (replyDialog) {
      var replyKeep = replyDialog.querySelector("[data-composer-keep]");
      var replyDiscard = replyDialog.querySelector("[data-composer-discard]");
      var pendingReply = null;
      if (replyKeep) replyKeep.addEventListener("click", function () { pendingReply = null; replyDialog.close(); });
      if (replyDiscard) replyDiscard.addEventListener("click", function () {
        replyDialog.close();
        if (composerText) composerText.value = "";
        if (pendingReply) enterReply(pendingReply.id, pendingReply.username);
        pendingReply = null;
      });
      window.luduslogPendingReply = function (id, username) {
        pendingReply = { id: id, username: username };
      };
      window.luduslogShowReplyDialog = function () { if (replyDialog.showModal) replyDialog.showModal(); };
    }

    syncComposer();
  }

  // Reply links: start a composer reply when one exists, otherwise reveal the
  // inline comments on that post.
  if (!feedComposer) {
    document.addEventListener("click", function (evt) {
      var link = evt.target.closest && evt.target.closest("[data-composer-reply]");
      if (!link) return;
      var article = link.closest("article");
      var box = article && article.querySelector(".post-comments");
      if (!box) return;
      evt.preventDefault();
      box.hidden = !box.hidden;
      var area = box.querySelector("textarea");
      if (!box.hidden && area) area.focus();
    });
  } else {
    document.addEventListener("click", function (evt) {
      var link = evt.target.closest && evt.target.closest("[data-composer-reply]");
      if (!link) return;
      evt.preventDefault();
      var id = link.getAttribute("data-post-id");
      var username = link.getAttribute("data-username") || "";
      if (composerText && composerText.value.trim() !== "" && window.luduslogShowReplyDialog) {
        if (window.luduslogPendingReply) window.luduslogPendingReply(id, username);
        window.luduslogShowReplyDialog();
        return;
      }
      window.luduslogReply(id, username);
    });
  }

  // Forms that ask for confirmation before submitting (for example removing
  // the last game from a list, which deletes the list).
  document.addEventListener("submit", function (evt) {
    var form = evt.target;
    var message = form && form.getAttribute && form.getAttribute("data-confirm");
    if (message && !window.confirm(message)) evt.preventDefault();
  }, true);

  // List game manager: staged add/remove of multiple games on list create/edit.
  document.querySelectorAll("[data-game-manager]").forEach(function (manager) {
    var rows = manager.querySelector("[data-game-manager-rows]");
    var input = manager.querySelector("[data-game-manager-input]");
    var results = manager.querySelector("[data-game-manager-results]");
    var empty = manager.querySelector("[data-game-manager-empty]");
    var error = manager.querySelector("[data-game-manager-error]");
    var form = manager.closest("form");
    if (!rows || !input || !results) return;
    var timer = null;
    var controller = null;

    var ids = function () {
      return Array.prototype.slice.call(rows.querySelectorAll('input[name="game_id"]')).map(function (el) {
        return String(el.value || "");
      }).filter(Boolean);
    };
    var sync = function () {
      var has = ids().length > 0;
      if (empty) empty.hidden = has;
      if (error && has) { error.hidden = true; error.textContent = ""; }
    };
    var esc = function (s) {
      return String(s || "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/\"/g, "&quot;").replace(/'/g, "&#39;");
    };
    var addGame = function (game) {
      var id = String(game.ID || game.id || "");
      if (!id || ids().indexOf(id) !== -1) {
        results.innerHTML = "";
        input.value = "";
        return;
      }
      var title = game.Title || game.title || "";
      var cover = game.Cover || game.cover_url || game.cover || "";
      var year = game.ReleaseYear || game.release_year || game.year || "";
      var row = document.createElement("div");
      row.className = "game-manager-row";
      row.setAttribute("data-game-row", "");
      row.setAttribute("data-game-id", id);
      row.innerHTML =
        '<input type="hidden" name="game_id" value="' + esc(id) + '">' +
        '<img class="game-pick-cover" src="' + esc(cover) + '" alt="">' +
        '<div class="game-pick-meta">' +
          '<strong></strong>' +
          (year ? '<span class="muted"></span>' : '') +
        '</div>' +
        '<button type="button" class="linklike" data-game-remove>Remove</button>';
      row.querySelector("strong").textContent = title;
      var yearEl = row.querySelector(".muted");
      if (yearEl) yearEl.textContent = String(year);
      rows.appendChild(row);
      results.innerHTML = "";
      input.value = "";
      sync();
      input.focus();
    };

    var search = function () {
      var q = input.value.trim();
      if (q.length < 2) { results.innerHTML = ""; return; }
      if (controller && controller.abort) controller.abort();
      controller = window.AbortController ? new AbortController() : null;
      fetch("/lists/game-search?q=" + encodeURIComponent(q), {
        credentials: "same-origin",
        headers: { "Accept": "application/json" },
        signal: controller ? controller.signal : undefined
      }).then(function (resp) { return resp.json(); }).then(function (items) {
        if (!Array.isArray(items) || !items.length) {
          results.innerHTML = '<p class="muted" style="padding:.5rem .1rem 0">No matching games.</p>';
          return;
        }
        results.innerHTML = '<div class="game-pick-results">' + items.map(function (game) {
          var year = game.ReleaseYear || "";
          return '<button type="button" class="game-pick-result" data-game-pick-json="1"' +
            ' data-game-id="' + esc(game.ID) + '"' +
            ' data-game-slug="' + esc(game.Slug || "") + '"' +
            ' data-game-title="' + esc(game.Title || "") + '"' +
            ' data-game-cover="' + esc(game.Cover || "") + '"' +
            ' data-game-year="' + esc(year) + '">' +
            '<img class="game-pick-cover" src="' + esc(game.Cover || "") + '" alt="">' +
            '<span class="game-pick-meta"><strong>' + esc(game.Title || "") + '</strong>' +
            (year ? '<span class="muted">' + esc(year) + '</span>' : '') +
            '</span></button>';
        }).join("") + '</div>';
      }).catch(function (err) {
        if (err && err.name === "AbortError") return;
        results.innerHTML = '<p class="muted">Search failed. Try again.</p>';
      });
    };

    input.addEventListener("input", function () {
      if (timer) window.clearTimeout(timer);
      timer = window.setTimeout(search, 220);
    });
    input.addEventListener("keydown", function (evt) {
      if (evt.key === "Escape") { results.innerHTML = ""; input.blur(); }
    });
    results.addEventListener("click", function (evt) {
      var button = evt.target.closest("[data-game-pick], [data-game-pick-json]");
      if (!button) return;
      addGame({
        ID: button.getAttribute("data-game-id"),
        Title: button.getAttribute("data-game-title"),
        Slug: button.getAttribute("data-game-slug"),
        Cover: button.getAttribute("data-game-cover"),
        ReleaseYear: button.getAttribute("data-game-year")
      });
    });
    manager.addEventListener("click", function (evt) {
      var remove = evt.target.closest("[data-game-remove]");
      if (!remove) return;
      var row = remove.closest("[data-game-row]");
      if (row) row.remove();
      sync();
    });
    document.addEventListener("click", function (evt) {
      if (!manager.contains(evt.target)) results.innerHTML = "";
    });
    if (form) {
      form.addEventListener("submit", function (evt) {
        if (ids().length > 0) return;
        if (form.getAttribute("data-mode") === "edit") {
          if (window.confirm("This list has no games. Saving will delete the list. Continue?")) return;
          evt.preventDefault();
          return;
        }
        evt.preventDefault();
        if (error) {
          error.textContent = "Add at least one game before saving this list.";
          error.hidden = false;
        }
        input.focus();
      });
    }
    sync();
  });

  // List page: sort/direction selects navigate to their selected URL.
  document.querySelectorAll("[data-list-nav]").forEach(function (el) {
    el.addEventListener("change", function () {
      if (el.value) window.location.href = el.value;
    });
  });

  // List editor: direction doesn't apply to user-order sorting.
  document.querySelectorAll("[data-sort-select]").forEach(function (sel) {
    var form = sel.closest("form");
    var dir = form ? form.querySelector("[data-sort-dir]") : null;
    if (!dir) return;
    var sync = function () {
      var userOrder = sel.value === "user";
      dir.disabled = userOrder;
      if (userOrder) dir.value = "asc";
    };
    sel.addEventListener("change", sync);
    sync();
  });

  // List editor game manager: search, add, remove, drag reorder and submit.
  document.querySelectorAll("[data-game-manager]").forEach(function (manager) {
    var form = manager.closest("form");
    var rows = manager.querySelector("[data-game-manager-rows]");
    var input = manager.querySelector("[data-game-manager-input]");
    var results = manager.querySelector("[data-game-manager-results]");
    var empty = manager.querySelector("[data-game-manager-empty]");
    var error = manager.querySelector("[data-game-manager-error]");
    if (!rows || !input || !results) return;
    var timer = null;
    var controller = null;
    var dragged = null;

    var ids = function () {
      return Array.prototype.map.call(rows.querySelectorAll('input[name="game_id"]'), function (el) { return el.value; })
        .filter(function (v) { return v && v !== "0"; });
    };
    var sync = function () {
      var count = rows.querySelectorAll("[data-game-row]").length;
      if (empty) empty.hidden = count > 0;
      if (error && count > 0) { error.hidden = true; error.textContent = ""; }
    };
    var esc = function (v) {
      return String(v == null ? "" : v)
        .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
    };
    var addGame = function (item) {
      var id = String(item.ID || item.id || "");
      if (!id || id === "0") return;
      if (ids().indexOf(id) !== -1) { input.value = ""; results.innerHTML = ""; return; }
      var title = item.Title || item.title || "Untitled";
      var cover = item.Cover || item.cover || item.cover_url || "/static/placeholder.svg";
      var year = item.ReleaseYear || item.release_year || item.year || "";
      var row = document.createElement("div");
      row.className = "list-game-tile";
      row.setAttribute("data-game-row", "");
      row.setAttribute("data-game-id", id);
      row.setAttribute("draggable", "true");
      row.innerHTML =
        '<input type="hidden" name="game_id" value="' + esc(id) + '">' +
        '<div class="list-game-tile-cover"><img class="game-cover" src="' + esc(cover) + '" alt="" loading="lazy">' +
        '<button type="button" class="list-game-tile-remove linklike" data-game-remove aria-label="Remove">Remove</button></div>' +
        '<div class="list-game-tile-meta"><strong class="list-game-tile-title"></strong><span class="muted"></span></div>';
      row.querySelector(".list-game-tile-title").textContent = title;
      row.querySelector("[data-game-remove]").setAttribute("aria-label", "Remove " + title);
      var yearEl = row.querySelector(".muted");
      if (year) { yearEl.textContent = String(year); } else { yearEl.remove(); }
      rows.appendChild(row);
      input.value = "";
      results.innerHTML = "";
      sync();
    };
    var search = function () {
      var q = input.value.trim();
      if (q.length < 2) { results.innerHTML = ""; return; }
      if (controller && controller.abort) controller.abort();
      controller = window.AbortController ? new AbortController() : null;
      fetch("/lists/game-search?q=" + encodeURIComponent(q), {
        credentials: "same-origin",
        headers: { "Accept": "text/html" },
        signal: controller ? controller.signal : undefined
      }).then(function (resp) { return resp.text(); }).then(function (html) {
        results.innerHTML = html;
      }).catch(function (err) {
        if (err && err.name === "AbortError") return;
        results.innerHTML = '<p class="game-picker-empty muted">Search failed. Try again.</p>';
      });
    };

    input.addEventListener("input", function () {
      if (timer) window.clearTimeout(timer);
      timer = window.setTimeout(search, 220);
    });
    input.addEventListener("keydown", function (evt) {
      if (evt.key === "Escape") { results.innerHTML = ""; input.blur(); }
    });
    results.addEventListener("click", function (evt) {
      var button = evt.target.closest("[data-game-pick], [data-game-pick-json]");
      if (!button) return;
      addGame({
        ID: button.getAttribute("data-game-id"),
        Title: button.getAttribute("data-game-title"),
        Slug: button.getAttribute("data-game-slug"),
        Cover: button.getAttribute("data-game-cover"),
        ReleaseYear: button.getAttribute("data-game-year")
      });
    });
    manager.addEventListener("click", function (evt) {
      var remove = evt.target.closest("[data-game-remove]");
      if (!remove) return;
      var row = remove.closest("[data-game-row]");
      if (row) row.remove();
      sync();
    });
    rows.addEventListener("dragstart", function (evt) {
      dragged = evt.target.closest("[data-game-row]");
      if (!dragged) return;
      dragged.classList.add("dragging");
      if (evt.dataTransfer) {
        evt.dataTransfer.effectAllowed = "move";
        evt.dataTransfer.setData("text/plain", dragged.getAttribute("data-game-id") || "");
      }
    });
    rows.addEventListener("dragend", function () {
      if (dragged) dragged.classList.remove("dragging");
      rows.querySelectorAll(".drag-over").forEach(function (el) { el.classList.remove("drag-over"); });
      dragged = null;
    });
    rows.addEventListener("dragover", function (evt) {
      if (!dragged) return;
      evt.preventDefault();
      var over = evt.target.closest("[data-game-row]");
      rows.querySelectorAll(".drag-over").forEach(function (el) { if (el !== over) el.classList.remove("drag-over"); });
      if (!over || over === dragged) return;
      over.classList.add("drag-over");
      var rect = over.getBoundingClientRect();
      var after = (evt.clientX - rect.left) > (rect.width / 2);
      rows.insertBefore(dragged, after ? over.nextSibling : over);
    });
    rows.addEventListener("drop", function (evt) {
      if (!dragged) return;
      evt.preventDefault();
      rows.querySelectorAll(".drag-over").forEach(function (el) { el.classList.remove("drag-over"); });
    });
    document.addEventListener("click", function (evt) {
      if (!manager.contains(evt.target)) results.innerHTML = "";
    });
    if (form) {
      form.addEventListener("submit", function (evt) {
        if (ids().length > 0) return;
        if (form.getAttribute("data-mode") === "edit") {
          if (window.confirm("This list has no games. Saving will delete the list. Continue?")) return;
          evt.preventDefault();
          return;
        }
        evt.preventDefault();
        if (error) {
          error.textContent = "Add at least one game before saving this list.";
          error.hidden = false;
        }
        input.focus();
      });
    }
    sync();
  });

  // Game picker used by the list page add-game form.
  document.querySelectorAll("[data-game-picker]").forEach(function (picker) {
    var hidden = picker.querySelector("[data-game-picker-id]");
    var input = picker.querySelector("[data-game-picker-input]");
    var results = picker.querySelector("[data-game-picker-results]");
    var wrap = picker.querySelector("[data-game-picker-search-wrap]");
    var display = picker.querySelector("[data-game-picker-selected]");
    var titleEl = picker.querySelector("[data-game-picker-title]");
    var yearEl = picker.querySelector("[data-game-picker-year]");
    var coverEl = picker.querySelector("[data-game-picker-cover]");
    var clearBtn = picker.querySelector("[data-game-picker-clear]");
    if (!hidden || !input || !results) return;
    var slugInput = document.createElement("input");
    slugInput.type = "hidden";
    slugInput.name = "game_slug";
    picker.appendChild(slugInput);
    var timer = null;
    var controller = null;

    var choose = function (button) {
      var slug = button.getAttribute("data-game-slug") || "";
      slugInput.value = slug;
      hidden.value = "0";
      if (titleEl) titleEl.textContent = button.getAttribute("data-game-title") || "";
      if (yearEl) yearEl.textContent = button.getAttribute("data-game-year") || "";
      var cover = button.getAttribute("data-game-cover") || "";
      if (coverEl && cover) { coverEl.src = cover; coverEl.hidden = false; }
      if (display) display.classList.remove("is-empty");
      if (clearBtn) clearBtn.hidden = false;
      if (wrap) wrap.hidden = true;
      results.innerHTML = "";
      input.value = "";
    };
    var clear = function () {
      hidden.value = "";
      slugInput.value = "";
      if (titleEl) titleEl.textContent = "No game selected";
      if (yearEl) yearEl.textContent = "";
      if (coverEl) { coverEl.hidden = true; coverEl.removeAttribute("src"); }
      if (display) display.classList.add("is-empty");
      if (clearBtn) clearBtn.hidden = true;
      if (wrap) wrap.hidden = false;
      input.value = "";
      results.innerHTML = "";
      input.focus();
    };
    var search = function () {
      var q = input.value.trim();
      if (q.length < 2) { results.innerHTML = ""; return; }
      if (controller && controller.abort) controller.abort();
      controller = window.AbortController ? new AbortController() : null;
      fetch("/lists/game-search?q=" + encodeURIComponent(q), {
        credentials: "same-origin",
        headers: { "Accept": "text/html" },
        signal: controller ? controller.signal : undefined
      }).then(function (resp) { return resp.text(); }).then(function (html) {
        results.innerHTML = html;
      }).catch(function (err) {
        if (err && err.name === "AbortError") return;
        results.innerHTML = '<p class="muted">Search failed. Try again.</p>';
      });
    };
    input.addEventListener("input", function () {
      if (timer) window.clearTimeout(timer);
      timer = window.setTimeout(search, 220);
    });
    results.addEventListener("click", function (evt) {
      var button = evt.target.closest("[data-game-pick]");
      if (button) choose(button);
    });
    if (clearBtn) clearBtn.addEventListener("click", clear);
  });
})();
