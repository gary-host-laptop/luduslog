/* LudusLog progressive enhancement. The site works fully without this file. */
(function () {
  "use strict";

  var themeToggleClass = "icon-btn relative grid size-9 cursor-pointer place-items-center rounded-full border border-border bg-transparent p-0 text-foreground no-underline transition-colors hover:border-primary hover:bg-primary/15 hover:text-card-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary";
  var gamePickResultClass = "game-pick-result flex w-full cursor-pointer items-center justify-start gap-[0.7rem] rounded-[6px] border border-transparent bg-transparent px-[0.55rem] py-[0.45rem] text-left text-[inherit] text-foreground transition-colors hover:border-primary hover:text-foreground focus-visible:border-primary focus-visible:text-foreground focus-visible:outline-none";
  var calendarDayClass = "flex min-h-8 cursor-pointer items-center justify-center rounded-[6px] border-0 bg-transparent text-[0.85rem] text-foreground hover:not-disabled:bg-secondary disabled:cursor-default [&.played]:bg-primary/15 [&.played]:font-semibold [&.played]:text-card-foreground [&.played:hover:not-disabled]:bg-primary/15 [&.started]:ring-2 [&.started]:ring-inset [&.started]:ring-[var(--chart-2)] [&.started]:font-semibold [&.started]:text-[var(--chart-2)] [&.finished]:border-2 [&.finished]:border-dashed [&.finished]:border-[var(--chart-3)] [&.finished]:font-semibold [&.finished]:text-[var(--chart-3)] [&.out]:opacity-35 [&.selected]:font-semibold [&.selected]:text-card-foreground [&.selected]:outline [&.selected]:outline-2 [&.selected]:-outline-offset-2 [&.selected]:outline-primary";

  function cookie(name) {
    var parts = document.cookie ? document.cookie.split("; ") : [];
    for (var i = 0; i < parts.length; i++) {
      var kv = parts[i].split("=");
      if (kv[0] === name) return decodeURIComponent(kv.slice(1).join("="));
    }
    return "";
  }

  // Programmatic control of the shadcn dialog component.
  function openTemplDialog(id) {
    if (window.templ && window.templ.dialog) window.templ.dialog.open(id);
  }

  function closeTemplDialog(id) {
    if (window.templ && window.templ.dialog) window.templ.dialog.close(id);
  }

  // Shadcn select triggers carry the value in their hidden sibling input.
  function selectInput(trigger) {
    if (!trigger) return null;
    if (trigger.tagName === "SELECT") return trigger;
    var el = trigger.nextElementSibling;
    while (el && !(el.matches && el.matches('input[aria-hidden="true"][tabindex="-1"]'))) el = el.nextElementSibling;
    return el;
  }

  function selectFieldValue(trigger) {
    var input = selectInput(trigger);
    return input ? input.value : "";
  }

  function setSelectFieldValue(trigger, value) {
    if (!trigger) return;
    if (trigger.tagName === "SELECT") { trigger.value = value; return; }
    if (window.templ && window.templ.select) window.templ.select.setValue(trigger, value);
    var input = selectInput(trigger);
    if (input && input.value !== value) {
      input.value = value;
      input.dispatchEvent(new Event("change", { bubbles: true }));
    }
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

  // Dropdown menu items that contain a form submit button: a keyboard or
  // programmatic click on the item itself forwards to the button.
  document.addEventListener("click", function (evt) {
    var item = evt.target.closest && evt.target.closest("[data-menu-submit]");
    if (!item || evt.target !== item) return;
    var btn = item.querySelector('button[type="submit"], input[type="submit"]');
    if (btn) btn.click();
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
    btn.className = themeToggleClass;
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
      var card = document.createElement("div");
      card.className = "game-pick-results grid max-h-[320px] gap-1 overflow-auto rounded-[6px] border border-border bg-card p-1 shadow-md";
      if (!items || items.length === 0) {
        if (input.value.trim().length < 2) return;
        var empty = document.createElement("p");
        empty.className = "m-0 px-[0.45rem] py-[0.35rem] text-[0.82rem] text-muted-foreground";
        empty.textContent = "No games found.";
        card.appendChild(empty);
        results.appendChild(card);
        return;
      }
      items.forEach(function (g) {
        var btn = document.createElement("button");
        btn.type = "button";
        btn.className = gamePickResultClass;
        var img = document.createElement("img");
        img.className = "game-pick-cover h-[54px] w-[40px] flex-none rounded-[5px] border border-border bg-background object-cover";
        img.src = g.Cover || "";
        img.alt = "";
        var meta = document.createElement("span");
        meta.className = "game-pick-meta grid min-w-0 flex-1 gap-[0.1rem] text-left leading-[1.25]";
        var title = document.createElement("strong");
        title.className = "block overflow-hidden text-ellipsis whitespace-nowrap text-[0.95rem] font-semibold";
        title.textContent = g.Title || "";
        meta.appendChild(title);
        if (g.ReleaseYear) {
          var year = document.createElement("span");
          year.className = "block overflow-hidden text-ellipsis whitespace-nowrap text-[0.8rem] text-muted-foreground";
          year.textContent = String(g.ReleaseYear);
          meta.appendChild(year);
        }
        btn.appendChild(img);
        btn.appendChild(meta);
        btn.addEventListener("click", function () {
          addID.value = String(g.ID || "");
          if (addID.value) addForm.submit();
        });
        card.appendChild(btn);
      });
      results.appendChild(card);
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
    function select(index) {
      if (index < 0 || index >= tabs.length) return;
      panels.forEach(function (panel, i) { panel.hidden = i !== index; });
      if (seeAll) {
        var href = tabs[index].getAttribute("data-see-all");
        seeAll.hidden = !href;
        if (href) seeAll.setAttribute("href", href);
      }
    }
    section.addEventListener("tabs-value-change", function (evt) {
      for (var i = 0; i < tabs.length; i++) {
        if (tabs[i].getAttribute("data-templ-value") === evt.detail.value) { select(i); return; }
      }
    });
    var initial = 0;
    tabs.forEach(function (tab, i) { if (tab.getAttribute("aria-selected") === "true") initial = i; });
    select(initial);
  });

  // Spoiler toggles.
  document.addEventListener("click", function (evt) {
    var btn = evt.target.closest("[data-spoiler-toggle]");
    if (!btn) return;
    var target = document.getElementById(btn.getAttribute("data-spoiler-toggle"));
    if (target) target.hidden = !target.hidden;
  });

  // Screenshot lightbox. Without dialog support the thumbnail links open the
  // full image in a new tab exactly as they do without JavaScript.
  var lightbox = document.getElementById("screenshot-lightbox");
  var shots = Array.prototype.slice.call(document.querySelectorAll("[data-lightbox]"));
  if (lightbox && shots.length) {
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
        openTemplDialog("screenshot-lightbox");
      });
    });
    lightbox.querySelector("[data-lightbox-prev]").addEventListener("click", function () { showShot(shotIndex - 1); });
    lightbox.querySelector("[data-lightbox-next]").addEventListener("click", function () { showShot(shotIndex + 1); });
    lightbox.addEventListener("keydown", function (evt) {
      if (evt.key === "ArrowLeft") { evt.preventDefault(); showShot(shotIndex - 1); }
      if (evt.key === "ArrowRight") { evt.preventDefault(); showShot(shotIndex + 1); }
    });
    var lightboxClose = lightbox.querySelector("[data-templ-dialog-close]");
    if (lightboxClose) lightboxClose.addEventListener("click", function () {
      lightboxImg.removeAttribute("src");
      lightboxImg.alt = "";
    });
  }

  // No-cookie video player: the iframe is created only after a click, and
  // removed on close so playback stops and no further requests are made.
  var videoDialog = document.getElementById("video-player");
  var videoLinks = document.querySelectorAll("[data-video-id]");
  if (videoDialog && videoLinks.length) {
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
        openTemplDialog("video-player");
      });
    });
    var videoClose = videoDialog.querySelector("[data-templ-dialog-close]");
    if (videoClose) videoClose.addEventListener("click", function () {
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
    function select(key) {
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
    root.addEventListener("tabs-value-change", function (evt) { select(evt.detail.value); });
    var initial = "logs";
    tabs.forEach(function (tab) {
      if (tab.getAttribute("aria-selected") === "true") initial = tab.getAttribute("data-log-tab");
    });
    var hash = (window.location.hash || "").replace("#", "");
    if (hash && tabs.some(function (tab) { return tab.getAttribute("data-log-tab") === hash; })) initial = hash;
    if (window.templ && window.templ.tabs) window.templ.tabs.setActive(root, initial);
    select(initial);
  });

  // Journal day chips: fill any empty date inputs in the nearest form with
  // today's date, leaving dates the user already typed alone.
  document.querySelectorAll("[data-today]").forEach(function (btn) {
    btn.addEventListener("click", function () {
      var form = btn.closest("form");
      if (!form) return;
      var today = new Date().toISOString().slice(0, 10);
      form.querySelectorAll('input[type="date"]').forEach(function (input) {
        if (!input.value) {
          input.value = today;
          input.dispatchEvent(new Event("change", { bubbles: true }));
        }
      });
    });
  });

  // Date pickers: the native date input remains the form field, while the
  // visible trigger opens an in-app calendar sized to the field.
  var datePickerMonths = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
  var datePickerPad = function (n) { return n < 10 ? "0" + n : String(n); };
  var datePickerISO = function (date) {
    return date.getFullYear() + "-" + datePickerPad(date.getMonth() + 1) + "-" + datePickerPad(date.getDate());
  };
  var datePickerParse = function (value) {
    var match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value || "");
    if (!match) return null;
    var date = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]));
    if (date.getFullYear() !== Number(match[1]) || date.getMonth() !== Number(match[2]) - 1 || date.getDate() !== Number(match[3])) return null;
    return date;
  };
  var datePickerLabel = function (date) {
    return date.toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
  };
  var closeOpenDatePicker = null;
  var datePickerDayBase = "flex h-8 min-w-0 cursor-pointer items-center justify-center rounded-[6px] border-0 bg-transparent p-0 text-[0.8rem] text-foreground hover:bg-accent focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-primary";
  document.querySelectorAll("[data-date-picker]").forEach(function (picker) {
    var input = picker.querySelector("[data-date-picker-input]");
    var trigger = picker.querySelector("[data-date-picker-trigger]");
    var popup = picker.querySelector("[data-date-picker-popup]");
    var valueLabel = picker.querySelector("[data-date-picker-label]");
    var monthLabel = picker.querySelector("[data-date-picker-month]");
    var grid = picker.querySelector("[data-date-picker-grid]");
    var prev = picker.querySelector("[data-date-picker-prev]");
    var next = picker.querySelector("[data-date-picker-next]");
    var todayButton = picker.querySelector("[data-date-picker-today]");
    var clearButton = picker.querySelector("[data-date-picker-clear]");
    if (!input || !trigger || !popup || !valueLabel || !monthLabel || !grid || !prev || !next || !todayButton || !clearButton) return;

    var viewYear = 0;
    var viewMonth = 0;
    var focusISO = "";

    input.hidden = true;
    trigger.hidden = false;
    var fieldLabel = document.querySelector('label[for="' + input.id + '"]');
    if (fieldLabel) fieldLabel.htmlFor = trigger.id;

    var renderTrigger = function () {
      var date = datePickerParse(input.value);
      valueLabel.textContent = date ? datePickerLabel(date) : "";
      trigger.toggleAttribute("data-placeholder", !date);
    };

    var focusDay = function (iso) {
      var button = grid.querySelector('[data-date-picker-day="' + iso + '"]');
      if (button) button.focus({ preventScroll: true });
    };

    var positionPopup = function () {
      if (popup.hidden) return;
      var rect = trigger.getBoundingClientRect();
      var gap = 4;
      var popupHeight = popup.offsetHeight;
      var viewportWidth = document.documentElement.clientWidth || window.innerWidth;
      var viewportHeight = document.documentElement.clientHeight || window.innerHeight;
      var width = Math.min(rect.width, viewportWidth - 8);
      var left = Math.min(Math.max(4, rect.left), Math.max(4, viewportWidth - width - 4));
      var top = rect.bottom + gap;
      if (top + popupHeight > viewportHeight - 4 && rect.top - gap - popupHeight >= 4) {
        top = rect.top - gap - popupHeight;
      } else if (top + popupHeight > viewportHeight - 4) {
        top = Math.max(4, viewportHeight - popupHeight - 4);
      }
      popup.style.left = left + "px";
      popup.style.top = top + "px";
      popup.style.width = width + "px";
    };

    var renderGrid = function () {
      monthLabel.textContent = datePickerMonths[viewMonth] + " " + viewYear;
      grid.innerHTML = "";
      var first = new Date(viewYear, viewMonth, 1);
      var offset = (first.getDay() + 6) % 7;
      var days = new Date(viewYear, viewMonth + 1, 0).getDate();
      var total = Math.ceil((offset + days) / 7) * 7;
      var todayISO = datePickerISO(new Date());
      var selectedISO = input.value;
      for (var cell = 0; cell < total; cell++) {
        var day = cell - offset + 1;
        if (day < 1 || day > days) {
          var spacer = document.createElement("span");
          spacer.setAttribute("aria-hidden", "true");
          grid.appendChild(spacer);
          continue;
        }
        var date = new Date(viewYear, viewMonth, day);
        var iso = datePickerISO(date);
        var button = document.createElement("button");
        button.type = "button";
        button.className = datePickerDayBase;
        button.setAttribute("data-date-picker-day", iso);
        button.setAttribute("aria-label", datePickerLabel(date));
        button.textContent = String(day);
        if (iso === selectedISO) {
          button.className += " bg-primary font-semibold text-primary-foreground hover:bg-primary";
          button.setAttribute("aria-current", "date");
        } else if (iso === todayISO) {
          button.className += " font-semibold ring-1 ring-primary/50 ring-inset";
        }
        button.tabIndex = iso === focusISO ? 0 : -1;
        button.addEventListener("click", function (isoValue) {
          return function () { setDate(isoValue); };
        }(iso));
        grid.appendChild(button);
      }
    };

    var close = function (restoreFocus) {
      if (popup.hidden) return;
      popup.hidden = true;
      trigger.setAttribute("aria-expanded", "false");
      if (closeOpenDatePicker === close) closeOpenDatePicker = null;
      if (restoreFocus) trigger.focus();
    };

    var open = function () {
      if (closeOpenDatePicker && closeOpenDatePicker !== close) closeOpenDatePicker(false);
      var selected = datePickerParse(input.value);
      var base = selected || new Date();
      viewYear = base.getFullYear();
      viewMonth = base.getMonth();
      focusISO = selected ? input.value : datePickerISO(base);
      closeOpenDatePicker = close;
      renderGrid();
      popup.hidden = false;
      positionPopup();
      trigger.setAttribute("aria-expanded", "true");
      focusDay(focusISO);
    };

    var setDate = function (iso) {
      input.value = iso;
      input.dispatchEvent(new Event("input", { bubbles: true }));
      input.dispatchEvent(new Event("change", { bubbles: true }));
      renderTrigger();
      close(true);
    };

    var shiftViewMonth = function (delta) {
      var shifted = new Date(viewYear, viewMonth + delta, 1);
      viewYear = shifted.getFullYear();
      viewMonth = shifted.getMonth();
      focusISO = datePickerISO(shifted);
      renderGrid();
    };

    trigger.addEventListener("click", function () {
      if (popup.hidden) open();
      else close(true);
    });
    prev.addEventListener("click", function () { shiftViewMonth(-1); });
    next.addEventListener("click", function () { shiftViewMonth(1); });
    todayButton.addEventListener("click", function () { setDate(datePickerISO(new Date())); });
    clearButton.addEventListener("click", function () { setDate(""); });
    input.addEventListener("change", renderTrigger);

    popup.addEventListener("keydown", function (evt) {
      if (evt.key === "Escape") {
        evt.preventDefault();
        close(true);
        return;
      }
      var deltas = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 };
      if (!(evt.key in deltas) || !grid.contains(document.activeElement)) return;
      var activeDay = document.activeElement.getAttribute("data-date-picker-day");
      var current = datePickerParse(activeDay);
      if (!current) return;
      evt.preventDefault();
      current.setDate(current.getDate() + deltas[evt.key]);
      viewYear = current.getFullYear();
      viewMonth = current.getMonth();
      focusISO = datePickerISO(current);
      renderGrid();
      focusDay(focusISO);
    });

    document.addEventListener("pointerdown", function (evt) {
      if (!popup.hidden && !picker.contains(evt.target)) close(false);
    });
    window.addEventListener("resize", positionPopup);
    document.addEventListener("scroll", positionPopup, true);

    renderTrigger();
  });

  // Games page filters. Each control only mirrors what the plain form would
  // submit, so the page keeps working when this file is unavailable.
  // htmx replaces the whole filter panel, so this runs again after each swap.
  var gamesPopovers = function () {
    var form = document.querySelector("[data-games-filters]");
    if (!form) return [];
    return Array.prototype.slice.call(form.querySelectorAll("[data-filter-combo], [data-year-picker]"));
  };
  var closeGamesPopover = function (popover) {
    if (!popover || !popover.hasAttribute("data-open")) return;
    if (window.templ && window.templ.collapsible) {
      window.templ.collapsible.setOpen(popover, false);
    } else {
      var trigger = popover.querySelector("[data-slot=collapsible-trigger]");
      if (trigger) trigger.click();
    }
  };
  document.addEventListener("click", function (evt) {
    gamesPopovers().forEach(function (popover) {
      if (popover.hasAttribute("data-open") && !popover.contains(evt.target)) closeGamesPopover(popover);
    });
  });
  document.addEventListener("keydown", function (evt) {
    if (evt.key !== "Escape") return;
    gamesPopovers().forEach(function (popover) {
      if (!popover.hasAttribute("data-open")) return;
      closeGamesPopover(popover);
      var trigger = popover.querySelector("[data-slot=collapsible-trigger]");
      if (trigger) trigger.focus();
    });
  });

  function initGamesFilters() {
    var gamesForm = document.querySelector("[data-games-filters]");
    if (!gamesForm || gamesForm.getAttribute("data-filters-ready") === "1") return;
    gamesForm.setAttribute("data-filters-ready", "1");
    // Rating slider: mirror the shadcn slider values into the hidden min/max
    // fields and the star label.
    var range = gamesForm.querySelector("[data-range-slider]");
    if (range) {
      var sliderRoot = range.querySelector('[data-slot="slider"]');
      var hiddenMin = range.querySelector("[data-rating-min]");
      var hiddenMax = range.querySelector("[data-rating-max]");
      var ratingLabel = gamesForm.querySelector("[data-rating-label]");
      var gamesScale = Number(gamesForm.getAttribute("data-rating-scale")) || 5;
      var lo = 0;
      var hi = 5;
      var ratingNumber = function (value) {
        var n = gamesScale === 10 ? value * 2 : value;
        return Math.round(n * 10) / 10;
      };
      var syncRange = function (values) {
        var min = Number(values[0] || lo);
        var max = Number(values[1] || hi);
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
      if (sliderRoot) {
        sliderRoot.addEventListener("slider-change", function (evt) {
          syncRange(evt.detail.values);
        });
        if (window.templ && window.templ.slider) syncRange(window.templ.slider.values(sliderRoot));
      }
    }

    // Only one dropdown stays open at a time. Closing on an outside click or
    // Escape is handled once above, against the current form.
    var popovers = Array.prototype.slice.call(gamesForm.querySelectorAll("[data-filter-combo], [data-year-picker]"));
    popovers.forEach(function (popover) {
      popover.addEventListener("collapsible-open-change", function (evt) {
        if (!evt.detail || !evt.detail.open) return;
        popovers.forEach(function (other) {
          if (other !== popover) closeGamesPopover(other);
        });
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

    // Release status is a shadcn toggle group writing one hidden field.
    var releaseInput = gamesForm.querySelector("[data-release-input]");
    var releaseGroup = gamesForm.querySelector("[data-release-group]");
    if (releaseGroup && releaseInput) {
      releaseGroup.addEventListener("toggle-group-value-change", function (evt) {
        var value = evt.detail && evt.detail.value;
        releaseInput.value = value && value.length ? value[0] : "";
      });
    }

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
          closeGamesPopover(picker);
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

  initGamesFilters();
  document.body.addEventListener("htmx:afterSwap", initGamesFilters);

  // Profile Games-tab filters: rating slider hidden field, tri-state toggle
  // groups, and the category multi-select menu feeding hidden inputs.
  function profileCategoryForm(el) {
    return el && el.closest ? el.closest("[data-profile-games-filters]") : null;
  }

  function syncProfileCategoryLabel(form) {
    if (!form) return;
    var label = form.querySelector("[data-category-label]");
    if (!label) return;
    var inputs = form.querySelectorAll("[data-category-inputs] input[name=category]");
    if (inputs.length === 0) {
      label.textContent = "Any category";
    } else if (inputs.length === 1) {
      var value = inputs[0].value;
      var item = document.querySelector('[data-category-item][data-category-value="' + value + '"]');
      label.textContent = item ? item.textContent.trim() : value;
    } else {
      label.textContent = inputs.length + " categories";
    }
  }

  document.addEventListener("dropdownmenu-checked-change", function (evt) {
    var item = evt.target instanceof Element ? evt.target.closest("[data-category-item]") : null;
    if (!item) return;
    var form = profileCategoryForm(item);
    // Menu content is portaled out of the form, so fall back to the one form
    // on the current profile page.
    if (!form) form = document.querySelector("[data-profile-games-filters]");
    if (!form) return;
    var holder = form.querySelector("[data-category-inputs]");
    if (!holder) return;
    var value = item.getAttribute("data-category-value");
    var checked = evt.detail ? !!evt.detail.checked : !item.hasAttribute("data-checked");
    var existing = null;
    holder.querySelectorAll('input[name="category"]').forEach(function (input) {
      if (input.value === value) existing = input;
    });
    if (checked && !existing) {
      var input = document.createElement("input");
      input.type = "hidden";
      input.name = "category";
      input.value = value;
      holder.appendChild(input);
    } else if (!checked && existing) {
      existing.remove();
    }
    syncProfileCategoryLabel(form);
  });

  function syncProfileTagLabel(form) {
    if (!form) return;
    var label = form.querySelector("[data-tags-label]");
    if (!label) return;
    var inputs = form.querySelectorAll("[data-tag-inputs] input[name=tag]");
    if (inputs.length === 0) {
      label.textContent = "Any tag";
    } else if (inputs.length === 1) {
      label.textContent = inputs[0].value;
    } else {
      label.textContent = inputs.length + " tags";
    }
  }

  document.addEventListener("dropdownmenu-checked-change", function (evt) {
    var item = evt.target instanceof Element ? evt.target.closest("[data-tag-item]") : null;
    if (!item) return;
    var form = profileCategoryForm(item) || document.querySelector("[data-profile-games-filters]");
    if (!form) return;
    var holder = form.querySelector("[data-tag-inputs]");
    if (!holder) return;
    var value = item.getAttribute("data-tag-value");
    var checked = evt.detail ? !!evt.detail.checked : !item.hasAttribute("data-checked");
    var existing = null;
    holder.querySelectorAll('input[name="tag"]').forEach(function (input) {
      if (input.value === value) existing = input;
    });
    if (checked && !existing) {
      var input = document.createElement("input");
      input.type = "hidden";
      input.name = "tag";
      input.value = value;
      holder.appendChild(input);
    } else if (!checked && existing) {
      existing.remove();
    }
    syncProfileTagLabel(form);
  });

  function initProfileGamesFilters() {
    var forms = document.querySelectorAll("[data-profile-games-filters]");
    forms.forEach(function (form) {
      if (form.getAttribute("data-profile-filters-ready") === "1") return;
      form.setAttribute("data-profile-filters-ready", "1");
      // The selects render without a name so the no-JS fallback selects are
      // the only named controls; hand the name to the runtime-owned input.
      form.querySelectorAll("[data-profile-field]").forEach(function (trigger) {
        var input = trigger.nextElementSibling;
        while (input && input.tagName !== "INPUT") input = input.nextElementSibling;
        if (input && !input.name) input.name = trigger.getAttribute("data-profile-field");
      });
      syncProfileCategoryLabel(form);
      syncProfileTagLabel(form);

      var range = form.querySelector("[data-profile-rating-slider]");
      if (range) {
        var sliderRoot = range.querySelector('[data-slot="slider"]');
        var hiddenRating = form.querySelector("[data-rating-input]");
        var hiddenMaxRating = form.querySelector("[data-rating-max-input]");
        var ratingLabel = form.querySelector("[data-rating-label]");
        var scale = Number(form.getAttribute("data-rating-scale")) || 5;
        var syncRating = function (values) {
          var minStars = Number(values && values.length ? values[0] : 0);
          var maxStars = Number(values && values.length > 1 ? values[1] : 5);
          if (isNaN(minStars) || minStars < 0) minStars = 0;
          if (isNaN(maxStars) || maxStars > 5) maxStars = 5;
          var minPoints = Math.round(minStars * 2 * 10) / 10;
          var maxPoints = Math.round(maxStars * 2 * 10) / 10;
          if (hiddenRating) hiddenRating.value = minStars > 0 ? String(minPoints) : "";
          if (hiddenMaxRating) hiddenMaxRating.value = maxStars < 5 ? String(maxPoints) : "";
          if (ratingLabel) {
            var unit = scale === 10 ? "" : "★";
            var display = function (stars) {
              return String(scale === 10 ? Math.round(stars * 2 * 10) / 10 : stars);
            };
            if (minStars <= 0 && maxStars >= 5) {
              ratingLabel.textContent = "";
            } else if (maxStars >= 5) {
              ratingLabel.textContent = display(minStars) + "+" + unit;
            } else if (minStars === maxStars) {
              ratingLabel.textContent = display(minStars) + unit;
            } else {
              ratingLabel.textContent = display(minStars) + "–" + display(maxStars) + unit;
            }
          }
        };
        if (sliderRoot) {
          sliderRoot.addEventListener("slider-change", function (evt) {
            syncRating(evt.detail && evt.detail.values);
          });
          if (window.templ && window.templ.slider) syncRating(window.templ.slider.values(sliderRoot));
        }
      }

      form.querySelectorAll("[data-filter-seg]").forEach(function (seg) {
        var input = seg.querySelector("[data-filter-toggle-input]");
        var group = seg.querySelector("[data-filter-toggle-group]");
        if (!input || !group) return;
        group.addEventListener("toggle-group-value-change", function (evt) {
          var value = evt.detail && evt.detail.value;
          var first = value && value.length ? value[0] : "";
          input.value = first === "any" ? "" : first;
        });
      });
    });
  }

  initProfileGamesFilters();
  document.body.addEventListener("htmx:afterSwap", initProfileGamesFilters);

  // Profile Games/Library options: collapse sort controls, actions and filters
  // while keeping the view switch visible. Filters stay visible without JS.
  var profileOptionsKey = "luduslog:profile-options-collapsed";
  var profileOptionsCollapsed = function () {
    try { return window.sessionStorage.getItem(profileOptionsKey) === "1"; } catch (err) { return false; }
  };
  var setProfileOptionsCollapsed = function (collapsed) {
    try { window.sessionStorage.setItem(profileOptionsKey, collapsed ? "1" : "0"); } catch (err) {}
  };
  var syncProfileOptions = function () {
    var toggle = document.querySelector("[data-profile-options-toggle]");
    var collapsed = profileOptionsCollapsed();
    if (toggle) toggle.setAttribute("aria-expanded", collapsed ? "false" : "true");
    document.querySelectorAll("[data-profile-options-region]").forEach(function (region) {
      region.hidden = collapsed;
    });
  };
  document.addEventListener("click", function (evt) {
    var toggle = evt.target instanceof Element ? evt.target.closest("[data-profile-options-toggle]") : null;
    if (!toggle) return;
    setProfileOptionsCollapsed(!profileOptionsCollapsed());
    syncProfileOptions();
  });
  syncProfileOptions();
  document.body.addEventListener("htmx:afterSwap", syncProfileOptions);

  // Journal calendar. The server renders the current month; this keeps day
  // selection, month paging, played/date markers and the per-day session forms
  // in sync afterwards.
  var journalCalendar = document.querySelector("[data-journal-calendar]");
  if (journalCalendar) {
    var journalPanel = journalCalendar.closest(".log-journal-grid");
    var journalGrid = journalCalendar.querySelector("[data-calendar-grid]");
    var journalMonth = journalCalendar.querySelector("[data-calendar-month]");
    var journalYear = journalCalendar.querySelector("[data-calendar-year]");
    var journalMonthInput = selectInput(journalMonth);
    var journalYearInput = selectInput(journalYear);
    var journalDays = (journalCalendar.getAttribute("data-journal-days") || "").split(",").filter(Boolean);
    var journalSelected = journalCalendar.getAttribute("data-initial-day") || "";
    var journalToday = journalCalendar.getAttribute("data-today") || "";
    var journalStartedAt = journalCalendar.getAttribute("data-started-at") || "";
    var journalFinishedAt = journalCalendar.getAttribute("data-finished-at") || "";
    var journalDayLabel = journalPanel.querySelector("[data-journal-day-label]");
    var journalChoices = journalPanel.querySelector("[data-journal-choices]");
    var journalChoiceList = journalPanel.querySelector("[data-journal-choice-list]");
    var journalStatus = journalPanel.querySelector("[data-journal-status]");
    var journalDatesForm = journalPanel.querySelector("[data-journal-dates-form]");
    var journalLogStarted = document.querySelector('#log-panel-logs [name="started_at"]');
    var journalLogFinished = document.querySelector('#log-panel-logs [name="finished_at"]');
    var journalForms = journalPanel.querySelector("[data-journal-forms]");
    var journalCreate = journalForms.querySelector("[data-session-create]");
    var journalAdd = journalPanel.querySelector("[data-journal-add-another]");
    var journalEntries = Array.prototype.slice.call(journalForms.querySelectorAll("[data-session-entry]")).filter(function (entry) {
      return entry !== journalCreate;
    });
    var journalDialog = document.getElementById("session-day-dialog");
    var journalDirty = false;
    var journalPending = null;
    var journalBusy = false;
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
    var showJournalStatus = function (message, isError) {
      if (!journalStatus) return;
      journalStatus.textContent = message || "";
      journalStatus.classList.toggle("is-error", !!isError);
    };
    var latestJournalDay = function () {
      var candidates = journalDays.concat([journalStartedAt, journalFinishedAt].filter(Boolean));
      candidates.sort();
      return candidates.length ? candidates[candidates.length - 1] : "";
    };
    var dayTitle = function (day) {
      var labels = [];
      if (journalDays.indexOf(day) !== -1) labels.push("Played");
      if (day === journalStartedAt) labels.push("Started");
      if (day === journalFinishedAt) labels.push("Finished");
      return labels.length ? labels.join(" \u00b7 ") : day;
    };
    var setButtonDisabled = function (selector, disabled) {
      var btn = journalCalendar.querySelector(selector);
      if (btn) btn.disabled = !!disabled;
    };
    var syncJournalControls = function () {
      journalCalendar.setAttribute("data-latest", latestJournalDay());
      journalCalendar.setAttribute("data-started-at", journalStartedAt);
      journalCalendar.setAttribute("data-finished-at", journalFinishedAt);
      setButtonDisabled("[data-calendar-latest]", !latestJournalDay());
      setButtonDisabled("[data-calendar-start]", !journalStartedAt);
      setButtonDisabled("[data-calendar-finish]", !journalFinishedAt);
      var clear = journalDatesForm && journalDatesForm.querySelector("[data-journal-clear-dates]");
      if (clear) clear.disabled = !journalStartedAt && !journalFinishedAt;
    };

    var paintGrid = function () {
      var year = parseInt(selectFieldValue(journalYear), 10);
      var month = parseInt(selectFieldValue(journalMonth), 10);
      while (journalGrid.children.length > 7) {
        journalGrid.removeChild(journalGrid.lastChild);
      }
      var first = new Date(year, month - 1, 1);
      var offset = (first.getDay() + 6) % 7;
      var total = new Date(year, month, 0).getDate();
      for (var blank = 0; blank < offset; blank++) {
        var spacer = document.createElement("span");
        spacer.className = "calendar-day out " + calendarDayClass;
        journalGrid.appendChild(spacer);
      }
      for (var d = 1; d <= total; d++) {
        var day = isoDay(year, month, d);
        var btn = document.createElement("button");
        btn.type = "button";
        btn.className = "calendar-day " + calendarDayClass;
        btn.setAttribute("data-day", day);
        btn.textContent = d;
        if (journalDays.indexOf(day) !== -1) btn.classList.add("played");
        if (day === journalStartedAt) btn.classList.add("started");
        if (day === journalFinishedAt) btn.classList.add("finished");
        if (day === journalSelected) btn.classList.add("selected");
        btn.title = dayTitle(day);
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
        button.className = "linklike inline-flex cursor-pointer items-center gap-[0.3rem] border-0 bg-transparent p-0 font-[inherit] text-[0.82rem] text-muted-foreground hover:text-foreground [&.on]:font-bold [&.on]:text-primary";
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
      showJournalStatus("", false);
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

    var showJournalDay = function (day) {
      var parts = (day || "").split("-").map(Number);
      if (parts.length !== 3 || !parts[0] || !parts[1] || !parts[2]) return;
      if (parts[0] < journalMinYear || parts[0] > journalMaxYear) return;
      setSelectFieldValue(journalMonth, String(parts[1]));
      setSelectFieldValue(journalYear, String(parts[0]));
      paintGrid();
      selectJournalDay(day);
    };

    var requestJournalDay = function (day) {
      if (!day) return;
      if (journalDirty && journalDialog) {
        journalPending = { day: day };
        openTemplDialog("session-day-dialog");
        return;
      }
      showJournalDay(day);
    };

    var saveJournalDates = function (started, finished) {
      if (!journalDatesForm || journalBusy) return;
      journalBusy = true;
      showJournalStatus("", false);
      var body = new URLSearchParams();
      var csrf = journalDatesForm.querySelector('input[name="_csrf"]');
      if (csrf) body.set("_csrf", csrf.value);
      body.set("started_at", started || "");
      body.set("finished_at", finished || "");
      fetch(journalDatesForm.action, {
        method: "POST",
        body: body,
        credentials: "same-origin",
        headers: { "X-Requested-With": "fetch" }
      }).then(function (resp) {
        return resp.json().catch(function () { return {}; }).then(function (data) {
          if (!resp.ok) throw new Error(data.error || "Could not save dates.");
          return data;
        });
      }).then(function (data) {
        journalBusy = false;
        journalStartedAt = data.started_at || "";
        journalFinishedAt = data.finished_at || "";
        var formStart = journalDatesForm.querySelector('input[name="started_at"]');
        var formFinish = journalDatesForm.querySelector('input[name="finished_at"]');
        if (formStart) formStart.value = journalStartedAt;
        if (formFinish) formFinish.value = journalFinishedAt;
        if (journalLogStarted) journalLogStarted.value = journalStartedAt;
        if (journalLogFinished) journalLogFinished.value = journalFinishedAt;
        syncJournalControls();
        paintGrid();
        showJournalStatus("Dates saved.", false);
      }).catch(function (err) {
        journalBusy = false;
        showJournalStatus(err.message || "Could not save dates.", true);
      });
    };

    // Restore the day after a save-and-switch reload.
    try {
      var remembered = window.sessionStorage.getItem("luduslog:journal-day");
      if (remembered && remembered.indexOf("-") > 0) {
        var rememberedParts = remembered.split("-").map(Number);
        if (rememberedParts[0] >= journalMinYear && rememberedParts[0] <= journalMaxYear) {
          journalSelected = remembered;
          setSelectFieldValue(journalMonth, String(rememberedParts[1]));
          setSelectFieldValue(journalYear, String(rememberedParts[0]));
        }
      }
    } catch (err) { /* private mode */ }

    paintGrid();
    syncJournalControls();
    if (journalSelected) selectJournalDay(journalSelected);

    journalGrid.addEventListener("click", function (evt) {
      var btn = evt.target.closest("[data-day]");
      if (!btn) return;
      var day = btn.getAttribute("data-day");
      if (!day || day === journalSelected) return;
      requestJournalDay(day);
    });

    var pageJournal = function (step) {
      var month = parseInt(selectFieldValue(journalMonth), 10) + step;
      var year = parseInt(selectFieldValue(journalYear), 10);
      if (month < 1) { month = 12; year -= 1; }
      if (month > 12) { month = 1; year += 1; }
      if (year < journalMinYear || year > journalMaxYear) return;
      setSelectFieldValue(journalMonth, String(month));
      setSelectFieldValue(journalYear, String(year));
      paintGrid();
    };
    var prev = journalCalendar.querySelector("[data-calendar-prev]");
    var next = journalCalendar.querySelector("[data-calendar-next]");
    if (prev) prev.addEventListener("click", function () { pageJournal(-1); });
    if (next) next.addEventListener("click", function () { pageJournal(1); });
    if (journalMonthInput) journalMonthInput.addEventListener("change", paintGrid);
    if (journalYearInput) journalYearInput.addEventListener("change", paintGrid);

    var bindJump = function (selector, getDay) {
      var btn = journalCalendar.querySelector(selector);
      if (!btn) return;
      btn.addEventListener("click", function () {
        var day = getDay();
        if (day) requestJournalDay(day);
      });
    };
    bindJump("[data-calendar-today]", function () { return journalToday; });
    bindJump("[data-calendar-latest]", function () { return latestJournalDay(); });
    bindJump("[data-calendar-start]", function () { return journalStartedAt; });
    bindJump("[data-calendar-finish]", function () { return journalFinishedAt; });

    if (journalDatesForm) {
      journalDatesForm.addEventListener("submit", function (evt) { evt.preventDefault(); });
      journalDatesForm.addEventListener("click", function (evt) {
        var btn = evt.target.closest("[data-journal-set-date], [data-journal-clear-dates]");
        if (!btn || btn.disabled) return;
        evt.preventDefault();
        if (btn.hasAttribute("data-journal-clear-dates")) {
          saveJournalDates("", "");
          return;
        }
        if (!journalSelected) {
          showJournalStatus("Pick a day on the calendar first.", true);
          return;
        }
        if (btn.getAttribute("data-journal-set-date") === "started") {
          saveJournalDates(journalSelected, journalFinishedAt);
        } else {
          saveJournalDates(journalStartedAt, journalSelected);
        }
      });
    }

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
        journalPending = null;
        closeTemplDialog("session-day-dialog");
      });
      if (sessionDiscard) sessionDiscard.addEventListener("click", function () {
        journalDirty = false;
        closeTemplDialog("session-day-dialog");
        var pending = journalPending;
        journalPending = null;
        if (pending && pending.day) showJournalDay(pending.day);
      });
      if (sessionSaveSwitch) sessionSaveSwitch.addEventListener("click", function () {
        var form = journalForms.querySelector("[data-session-entry]:not([hidden]) form.journal-session-form");
        if (!form) { closeTemplDialog("session-day-dialog"); return; }
        var payload = new URLSearchParams(new FormData(form));
        var pending = journalPending;
        journalPending = null;
        fetch(form.action, {
          method: "POST",
          body: payload,
          credentials: "same-origin",
          headers: { "X-Requested-With": "fetch" }
        }).then(function (resp) {
          if (!resp.ok) throw new Error("save failed");
          journalDirty = false;
          if (pending && pending.day) storeDay(pending.day);
          return null;
        }).then(function () {
          closeTemplDialog("session-day-dialog");
          window.location.reload();
        }).catch(function () {
          showJournalStatus("Could not save this session. Try again.", true);
          closeTemplDialog("session-day-dialog");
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
      if (link.closest("[data-unsaved-ignore]") || link.closest('[data-slot="dialog-content"]')) return;
      var href = link.getAttribute("href");
      if (!href || href.charAt(0) === "#") return;
      var targetUrl = null;
      try { targetUrl = new URL(href, window.location.href); } catch (err) { return; }
      if (targetUrl.protocol !== "http:" && targetUrl.protocol !== "https:") return;
      evt.preventDefault();
      unsavedPending = targetUrl.href;
      if (unsavedDialog) openTemplDialog("unsaved-dialog");
      else if (window.confirm("Leave without saving your changes?")) window.location.assign(unsavedPending);
    });

    if (unsavedDialog) {
      var unsavedStay = unsavedDialog.querySelector("[data-unsaved-stay]");
      var unsavedLeave = unsavedDialog.querySelector("[data-unsaved-leave]");
      if (unsavedStay) unsavedStay.addEventListener("click", function () {
        unsavedPending = "";
        closeTemplDialog("unsaved-dialog");
      });
      if (unsavedLeave) unsavedLeave.addEventListener("click", function () {
        unsavedDirty = false;
        closeTemplDialog("unsaved-dialog");
        if (unsavedPending) window.location.assign(unsavedPending);
      });
    }

    // Game-level auto-save: the shelf is a submit menu, Times played saves here.
    document.querySelectorAll("[data-game-save]").forEach(function (form) {
      var status = form.querySelector("[data-game-save-status]");
      var countInput = form.querySelector("[data-played-input]");
      var stepButtons = Array.prototype.slice.call(form.querySelectorAll("[data-played-step]"));
      var timer = null;
      function syncCountBounds() {
        if (!countInput) return;
        var value = parseInt(countInput.value, 10);
        if (isNaN(value)) value = 0;
        var min = parseInt(countInput.getAttribute("min") || "0", 10);
        var max = parseInt(countInput.getAttribute("max") || "9999", 10);
        stepButtons.forEach(function (btn) {
          var step = parseInt(btn.getAttribute("data-played-step"), 10) || 0;
          var next = value + step;
          btn.disabled = next < min || next > max;
        });
      }
      function saveCount() {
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
      }
      form.addEventListener("change", function () {
        syncCountBounds();
        saveCount();
      });
      stepButtons.forEach(function (btn) {
        btn.addEventListener("click", function () {
          if (!countInput) return;
          var step = parseInt(btn.getAttribute("data-played-step"), 10) || 0;
          var value = parseInt(countInput.value, 10);
          if (isNaN(value)) value = 0;
          var min = parseInt(countInput.getAttribute("min") || "0", 10);
          var max = parseInt(countInput.getAttribute("max") || "9999", 10);
          var next = Math.max(min, Math.min(max, value + step));
          if (next === value) return;
          countInput.value = String(next);
          syncCountBounds();
          saveCount();
        });
      });
      syncCountBounds();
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
    var composerActionsBox = feedComposer.querySelector("[data-composer-actions]");
    var composerCompose = feedComposer.querySelector("[data-composer-compose]");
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
      if (composerMode === "review") return composerHasLog() ? "/logs/" + encodeURIComponent(composerCurrent.logId) + "/review" : "#";
      if (composerHasLog()) return "/logs/" + encodeURIComponent(composerCurrent.logId) + "/sessions";
      return composerHasGame() ? "/games/" + encodeURIComponent(composerCurrent.slug) + "/sessions" : "#";
    };
    var composerReady = function () {
      if (composerMode === "reply") return true;
      if (composerMode === "review") return composerHasLog();
      return composerHasGame();
    };
    var syncComposer = function () {
      if (!composerForm) return;
      composerForm.setAttribute("action", composerAction());
      if (composerCompose) composerCompose.hidden = composerMode === "reply";
      if (composerActionsBox) composerActionsBox.hidden = composerMode === "reply";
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
        var href = composerHasGame() ? "/games/" + encodeURIComponent(composerCurrent.slug) + "/log" : "#";
        if (composerHasGame() && composerHasLog()) href += "?log=" + encodeURIComponent(composerCurrent.logId) + "&tab=logs";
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
        composerSearchResults.innerHTML = '<p class="text-muted-foreground">Type at least two characters.</p>';
        return;
      }
      composerSearchResults.innerHTML = '<p class="text-muted-foreground">Searching…</p>';
      fetch("/feed/composer/targets?q=" + encodeURIComponent(q), { credentials: "same-origin", headers: { "Accept": "text/html" } })
        .then(function (resp) { return resp.text(); })
        .then(function (html) {
          composerSearchResults.innerHTML = html || '<p class="text-muted-foreground">No matching games.</p>';
          composerSearchResults.querySelectorAll(".composer-target").forEach(function (button) {
            button.classList.remove("selected");
          });
        })
        .catch(function () {
          composerSearchResults.innerHTML = '<p class="text-muted-foreground">Search failed. Try again.</p>';
        });
    };
    var openSearch = feedComposer.querySelector("[data-composer-search-open]");
    if (openSearch && composerSearch) {
      openSearch.addEventListener("click", function () {
        openTemplDialog("composer-search-dialog");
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
        closeTemplDialog("composer-search-dialog");
      });
    }
    var searchClose = feedComposer.querySelector("[data-composer-search-close]");
    if (searchClose) searchClose.addEventListener("click", function () { closeTemplDialog("composer-search-dialog"); });

    var replyDialog = document.getElementById("composer-reply-dialog");
    var enterReply = function (id, username) {
      if (!id) return;
      composerMode = "reply";
      if (composerSubject) composerSubject.value = id;
      if (composerReplyName) composerReplyName.textContent = username ? "@" + username : "this post";
      if (composerReplyBanner) composerReplyBanner.hidden = false;
      syncComposer();
      if (composerText) { composerText.focus(); }
      closeTemplDialog("composer-search-dialog");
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
      if (replyKeep) replyKeep.addEventListener("click", function () { pendingReply = null; closeTemplDialog("composer-reply-dialog"); });
      if (replyDiscard) replyDiscard.addEventListener("click", function () {
        closeTemplDialog("composer-reply-dialog");
        if (composerText) composerText.value = "";
        if (pendingReply) enterReply(pendingReply.id, pendingReply.username);
        pendingReply = null;
      });
      window.luduslogPendingReply = function (id, username) {
        pendingReply = { id: id, username: username };
      };
      window.luduslogShowReplyDialog = function () { openTemplDialog("composer-reply-dialog"); };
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

  // Searchable pill tag editor shared by lists, logs, catalog games and filters.
  function initTagEditors(root) {
    (root || document).querySelectorAll("[data-tag-editor]").forEach(function (editor) {
      if (editor.getAttribute("data-tag-ready") === "1") return;
      editor.setAttribute("data-tag-ready", "1");
      var box = editor.querySelector("[data-tag-box]");
      var pills = editor.querySelector("[data-tag-pills]");
      var input = editor.querySelector("[data-tag-input]");
      var results = editor.querySelector("[data-tag-results]");
      var hiddenContainer = editor.querySelector("[data-tag-hidden-inputs]");
      var mirror = editor.querySelector("[data-tag-value-input]");
      var fieldName = editor.getAttribute("data-tag-name") || "tags";
      var form = editor.closest("form");
      if (!pills || !input || !results) return;
      var timer = null;
      var controller = null;

      var values = function () {
        return Array.prototype.slice.call(pills.querySelectorAll("[data-tag-pill]")).map(function (pill) {
          return String(pill.getAttribute("data-tag-value") || "");
        }).filter(Boolean);
      };
      var syncHidden = function () {
        var list = values();
        if (hiddenContainer) {
          hiddenContainer.querySelectorAll("input[name]").forEach(function (el) { el.remove(); });
          list.forEach(function (tag) {
            var field = document.createElement("input");
            field.type = "hidden";
            field.name = fieldName;
            field.value = tag;
            hiddenContainer.appendChild(field);
          });
        } else if (mirror) {
          mirror.value = list.join(", ");
        }
        if (mirror) mirror.value = list.join(", ");
      };
      var hasTag = function (value) {
        var key = String(value || "").toLowerCase();
        return values().some(function (tag) { return tag.toLowerCase() === key; });
      };
      var hideResults = function () {
        results.hidden = true;
        results.innerHTML = "";
      };
      var addTag = function (raw) {
        var value = String(raw || "").trim();
        if (!value) return;
        if (!hasTag(value)) {
          var pill = document.createElement("span");
          pill.className = "inline-flex h-5 w-fit shrink-0 items-center justify-center gap-[0.25rem] overflow-hidden whitespace-nowrap rounded-4xl border border-transparent bg-secondary py-0.5 pr-1.5 pl-2 text-xs font-medium text-secondary-foreground";
          pill.setAttribute("data-tag-pill", "");
          pill.setAttribute("data-tag-value", value);
          var label = document.createElement("span");
          label.textContent = value;
          pill.appendChild(label);
          var remove = document.createElement("button");
          remove.type = "button";
          remove.className = "inline-flex size-4 cursor-pointer items-center justify-center rounded-full border-0 bg-transparent p-0 text-[0.9rem] leading-none text-muted-foreground hover:text-foreground";
          remove.setAttribute("data-tag-remove", "");
          remove.setAttribute("aria-label", "Remove " + value);
          remove.textContent = "\u00d7";
          pill.appendChild(remove);
          pills.appendChild(pill);
        }
        syncHidden();
        input.value = "";
        hideResults();
        input.focus();
      };
      var optionButton = function (value) {
        var button = document.createElement("button");
        button.type = "button";
        button.className = "flex w-full cursor-pointer items-center rounded-[6px] border border-transparent bg-transparent px-[0.5rem] py-[0.35rem] text-left text-[0.84rem] text-foreground transition-colors hover:border-primary hover:text-foreground focus-visible:border-primary focus-visible:text-foreground focus-visible:outline-none";
        button.setAttribute("data-tag-option", value);
        button.textContent = value;
        return button;
      };
      var showResults = function (items, query) {
        var list = Array.isArray(items) ? items.filter(function (tag) { return !hasTag(tag); }) : [];
        var q = String(query || "").trim();
        if (!list.length && !q) { hideResults(); return; }
        var wrap = document.createElement("div");
        wrap.className = "grid max-h-[220px] gap-1 overflow-auto rounded-[6px] border border-border bg-card p-1 shadow-md";
        list.forEach(function (tag) {
          wrap.appendChild(optionButton(tag));
        });
        if (!list.length) {
          var empty = document.createElement("p");
          empty.className = "m-0 px-[0.5rem] py-[0.35rem] text-[0.82rem] text-muted-foreground";
          empty.textContent = "No matching tags.";
          wrap.appendChild(empty);
        }
        results.innerHTML = "";
        results.appendChild(wrap);
        results.hidden = false;
      };
      var search = function () {
        var q = input.value.trim();
        if (!q) { hideResults(); return; }
        if (controller && controller.abort) controller.abort();
        controller = window.AbortController ? new AbortController() : null;
        fetch("/lists/tag-search?q=" + encodeURIComponent(q), {
          credentials: "same-origin",
          headers: { "Accept": "application/json" },
          signal: controller ? controller.signal : undefined
        }).then(function (resp) {
          if (!resp.ok) throw new Error("tag search failed");
          return resp.json();
        }).then(function (items) {
          if (input.value.trim() !== q) return;
          showResults(items, q);
        }).catch(function (err) {
          if (err && err.name === "AbortError") return;
          results.innerHTML = '<div class="rounded-[6px] border border-border bg-card p-2"><p class="m-0 text-muted-foreground">Search failed. Try again.</p></div>';
          results.hidden = false;
        });
      };

      pills.addEventListener("click", function (evt) {
        var remove = evt.target.closest("[data-tag-remove]");
        if (!remove) return;
        var pill = remove.closest("[data-tag-pill]");
        if (pill) pill.remove();
        syncHidden();
        input.focus();
      });
      input.addEventListener("input", function () {
        if (timer) window.clearTimeout(timer);
        timer = window.setTimeout(search, 180);
      });
      input.addEventListener("keydown", function (evt) {
        if (evt.key === "Enter") {
          evt.preventDefault();
          var option = results.hidden ? null : results.querySelector("[data-tag-option]");
          if (option) addTag(option.getAttribute("data-tag-option"));
          return;
        }
        if (evt.key === "Backspace" && !input.value) {
          var all = pills.querySelectorAll("[data-tag-pill]");
          if (all.length) {
            all[all.length - 1].remove();
            syncHidden();
          }
          return;
        }
        if (evt.key === "Escape") {
          hideResults();
          input.blur();
        }
      });
      results.addEventListener("click", function (evt) {
        var option = evt.target.closest("[data-tag-option]");
        if (!option) return;
        addTag(option.getAttribute("data-tag-option"));
      });
      document.addEventListener("click", function (evt) {
        if (!editor.contains(evt.target)) hideResults();
      });
      if (box) {
        box.addEventListener("click", function (evt) {
          if (evt.target === box) input.focus();
        });
      }
      if (form) {
        form.addEventListener("submit", syncHidden);
      }
      syncHidden();
    });
  }

  initTagEditors(document);
  document.body.addEventListener("htmx:afterSwap", function (evt) {
    initTagEditors(evt.target || document);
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
      row.className = "list-game-tile min-w-0 [&.dragging]:opacity-45 [&.drag-over_.game-cover]:outline [&.drag-over_.game-cover]:outline-2 [&.drag-over_.game-cover]:outline-primary [&.drag-over_.game-cover]:outline-offset-2 [&_.game-cover]:w-full [&_.game-cover]:rounded-lg";
      row.setAttribute("data-game-row", "");
      row.setAttribute("data-game-id", id);
      row.setAttribute("draggable", "true");
      row.innerHTML =
        '<input type="hidden" name="game_id" value="' + esc(id) + '">' +
        '<div class="list-game-tile-cover relative"><img class="game-cover aspect-[3/4] block w-full rounded-[6px] border border-border bg-secondary object-cover [.group:hover_&]:border-primary [.is-played_&]:opacity-45 [.is-played_&]:grayscale" src="' + esc(cover) + '" alt="" loading="lazy">' +
        '<button type="button" class="list-game-tile-remove linklike absolute right-[0.35rem] top-[0.35rem] cursor-pointer rounded-[4px] border-0 bg-black/72 px-[0.4rem] py-[0.15rem] text-[0.72rem] text-white hover:bg-black/90 hover:text-white hover:no-underline inline-flex items-center gap-[0.3rem] bg-transparent p-0 font-[inherit] text-[0.82rem] text-muted-foreground hover:text-foreground [&.on]:font-bold [&.on]:text-primary" data-game-remove aria-label="Remove">Remove</button></div>' +
        '<div class="list-game-tile-meta mt-[0.4rem] grid gap-[0.1rem]"><strong class="list-game-tile-title overflow-hidden text-ellipsis whitespace-nowrap text-[0.84rem] leading-[1.3]"></strong><span class="text-muted-foreground text-[0.74rem]" data-year-label></span></div>';
      row.querySelector(".list-game-tile-title").textContent = title;
      row.querySelector("[data-game-remove]").setAttribute("aria-label", "Remove " + title);
      var yearEl = row.querySelector("[data-year-label]");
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
        results.innerHTML = '<p class="game-picker-empty mx-0 mb-0 mt-0 px-[0.1rem] pb-0 pt-2 text-muted-foreground">Search failed. Try again.</p>';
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
      if (cover && !/^(https?:\/\/|\/(?!\/))/.test(cover)) cover = "";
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
        results.innerHTML = '<p class="text-muted-foreground">Search failed. Try again.</p>';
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

  // Profile highlights: show only the content controls for the chosen widget type.
  document.querySelectorAll("[data-widget-slot]").forEach(function (slot) {
    var kindTrigger = slot.querySelector("[data-widget-kind]");
    var kindInput = selectInput(kindTrigger);
    if (!kindInput) return;
    var sync = function () {
      var kind = kindInput.value;
      slot.querySelectorAll("[data-widget-content]").forEach(function (group) {
        group.hidden = group.getAttribute("data-widget-content") !== kind;
      });
    };
    kindInput.addEventListener("change", sync);
    sync();
  });
})();
