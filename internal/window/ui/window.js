// The store's window. It asks the program behind it for everything, and that program alone touches the internet.
(function () {
  "use strict";
  var $ = function (i) { return document.getElementById(i); };
  var key = location.hash.slice(1);
  if (/^[0-9a-f]{64}$/.test(key)) sessionStorage.setItem("hub", key); else key = sessionStorage.getItem("hub") || "";
  history.replaceState(null, "", "/");
  var now = null, where = { at: "apps", app: "" }, other = false, shape = "", places = {};
  var known = ["quill", "thistle", "drive", "player", "thistledown"];
  var shelves = ["Everyday", "Files", "Games and Minecraft", "Terminal and code"];

  function el(tag, attrs) {
    var e = document.createElement(tag);
    for (var k in attrs || {}) {
      if (attrs[k] === false || attrs[k] == null) continue;
      if (k === "on") e.addEventListener("click", attrs[k]); else e.setAttribute(k, attrs[k] === true ? "" : attrs[k]);
    }
    for (var i = 2; i < arguments.length; i++) [].concat(arguments[i]).forEach(function (c) { if (c || c === 0) e.append(c); });
    return e;
  }
  function place(a) { var i = known.indexOf(a.alias); return i < 0 ? known.length : i; }
  function size(n) { return n >= 1e7 ? Math.round(n / 1e6) + " MB" : Math.max(n / 1e6, 0.1).toFixed(1) + " MB"; }
  function find(id) { return now.apps.filter(function (a) { return a.id === id; })[0]; }
  function say(t) { $("said").textContent = ""; setTimeout(function () { $("said").textContent = t; }, 50); }

  function ask(path, body) {
    var o = { headers: { "X-Hub": key } };
    if (body) { o.method = "POST"; o.headers["Content-Type"] = "application/json"; o.body = JSON.stringify(body); }
    return fetch(path, o).then(function (r) { return r.ok ? r.json() : r.text().then(function (t) { throw new Error(t.trim()); }); });
  }
  var problem = "";
  function act(what, id, more) {
    problem = "";
    return ask("/api/do", Object.assign({ what: what, id: id || "" }, more)).then(take, function (e) { problem = e.message; shape = ""; draw(); });
  }

  function picture(kind, a, w, h, cls) {
    var i = el("img", { src: "/pic/" + kind + "/" + a.alias, width: w, height: h, alt: "", loading: "lazy", class: cls });
    i.addEventListener("error", function () { i.style.visibility = "hidden"; });
    return i;
  }
  var doing = { install: "Getting it", update: "Updating", uninstall: "Taking it off", hold: "Holding it", unhold: "Letting it update" };
  function loom(a) {
    var j = a.job, i = el("i", { "data-weave": a.id });
    i.style.backgroundImage = 'url("/pic/cloth/' + a.alias + '")';
    return el("div", { class: "loom" },
      el("div", { class: "weave", role: "progressbar", "aria-label": doing[j.what] + ": " + a.name, "aria-valuemin": 0, "aria-valuemax": 100 }, i),
      el("p", {}, el("span", { "data-far": a.id }), j.what !== "uninstall" && el("button", { type: "button", "data-key": "stop" + a.id, on: function () { act("stop", a.id); } }, "Cancel")));
  }
  function meters() {
    now.apps.forEach(function (a) {
      if (!a.job || a.job.failed) return;
      var j = a.job, p = j.total ? Math.round(j.done / j.total * 100) : 0;
      document.querySelectorAll('[data-weave="' + a.id + '"]').forEach(function (i) { i.style.width = p + "%"; i.parentNode.setAttribute("aria-valuenow", p); });
      document.querySelectorAll('[data-far="' + a.id + '"]').forEach(function (s) { s.textContent = !j.going ? "Waiting its turn" : !j.total ? doing[j.what] + "…" : j.done < j.total ? size(j.done) + " of " + size(j.total) : "Putting it in place…"; });
    });
  }
  function button(text, main, k, f, label) { return el("button", { type: "button", class: main ? "btn" : "plain", "data-key": k, "aria-label": label, on: f }, text); }
  function acts(a, full) {
    if (a.job && !a.job.failed) return loom(a);
    var o = []; // full: true on its own page, false in the list of yours, unset on a card
    if (!a.installed && a.fits) o.push(button("Get", true, "get" + a.id, function () { act("install", a.id); }, "Get " + a.name));
    if (!a.installed && !a.fits) o.push(el("span", { class: "note" }, "Not for this computer yet"));
    if (a.installed && a.update && !a.held) o.push(button("Update", true, "up" + a.id, function () { act("install", a.id); }, "Update " + a.name));
    if (a.installed && a.window && (full !== undefined || !a.update || a.held)) o.push(button("Open", !a.update && full, "run" + a.id, function () { say("Opening " + a.name); act("run", a.id); }, "Open " + a.name));
    if (a.installed && full) {
      o.push(button(a.held ? "Let it update" : "Hold at " + a.installed, false, "hold" + a.id, function () { act(a.held ? "unhold" : "hold", a.id); }));
      o.push(button("Uninstall", false, "off" + a.id, function () { off(a); }));
    }
    return el("div", { class: "acts" }, o);
  }
  function wrong(a) {
    return a.job && a.job.failed && el("div", { class: "wrong", role: "alert" }, el("p", {}, a.job.failed.charAt(0).toUpperCase() + a.job.failed.slice(1) + "."), el("button", { type: "button", "data-key": "ok" + a.id, on: function () { act("clear", a.id); } }, "OK"));
  }

  function off(a) {
    var d = $("off"), t = $("off-purge"), box = t.querySelector("input");
    $("off-title").textContent = "Uninstall " + a.name + "?";
    var any = a.settings && a.settings.length;
    $("off-says").textContent = any ? "All of it comes off this computer. Your settings stay, in case you put it back." : "All of it comes off this computer.";
    t.hidden = !any; box.checked = false; t.querySelector("small").textContent = any ? a.settings.join(", ") : "";
    d.returnValue = "no";
    d.onclose = function () { if (d.returnValue === "yes") act("uninstall", a.id, { purge: box.checked }); };
    d.showModal();
  }

  function go(at, app) {
    places[where.at + where.app] = window.scrollY;
    where = { at: at, app: app || "" };
    problem = ""; shape = ""; draw();
    window.scrollTo(0, at === "one" ? 0 : places[at] || 0);
    if (at === "one") $("main").focus({ preventScroll: true });
  }
  function card(a) {
    return el("li", { class: "card" },
      el("button", { type: "button", class: "see", "data-key": "see" + a.id, on: function () { go("one", a.id); }, "aria-label": "About " + a.name }, picture("shot", a, 640, 400, "shot")),
      el("div", { class: "what" }, picture("icon", a, 48, 48),
        el("div", {}, el("button", { type: "button", class: "see", tabindex: -1, on: function () { go("one", a.id); } }, el("strong", {}, a.name)), el("span", {}, a.summary)),
        a.job && !a.job.failed ? "" : acts(a), a.job && !a.job.failed ? loom(a) : "", wrong(a)));
  }
  function apps() {
    var ws = $("find").value.toLowerCase().split(/\s+/).filter(Boolean), out = [], n = 0, hidden = 0;
    var names = shelves.concat(now.apps.map(function (a) { return a.shelf; })).filter(function (s, i, l) { return l.indexOf(s) === i; });
    names.forEach(function (s) {
      var l = now.apps.filter(function (a) {
        if (a.shelf !== s || a.id === "xyz.etworks.HubApp" || a.alias === "edxhub" || !ws.every(function (w) { return a.words.indexOf(w) > -1; })) return false;
        if (!a.fits && !a.installed && !other) { hidden++; return false; }
        return true;
      });
      l.sort(function (a, b) { return place(a) - place(b); });
      n += l.length;
      if (l.length) out.push(el("section", { class: "shelf" }, el("h2", {}, s), el("ul", {}, l.map(card))));
    });
    if (!n) out.push(el("p", { class: "none" }, now.asking ? "Getting the list of apps…" : now.trouble && !now.apps.length ? "The apps will show here once the store can be reached." : ws.length ? "Nothing here matches that. Try another word." : "Nothing here for this computer yet."));
    if (hidden || other) out.push(el("p", { class: "more" }, button(other ? "Only show what runs on this computer" : hidden === 1 ? "Show 1 app for other computers" : "Show " + hidden + " apps for other computers", false, "other", function () { other = !other; shape = ""; draw(); })));
    return out;
  }
  function yours() {
    var l = now.apps.filter(function (a) { return a.installed; }), ups = l.filter(function (a) { return a.update && !a.held; });
    l.sort(function (a, b) { return (b.update && !b.held) - (a.update && !a.held) || a.name.localeCompare(b.name); });
    return [el("div", { class: "top" }, el("h2", {}, !l.length ? "Nothing of yours yet" : ups.length ? (ups.length === 1 ? "1 update is ready" : ups.length + " updates are ready") : "Everything is up to date"),
      el("div", { class: "acts" }, button(now.asking ? "Checking…" : "Check for updates", false, "check", function () { act("refresh"); }), ups.length > 1 && button("Update all", true, "all", function () { act("all"); }))),
      !l.length && el("p", {}, "Apps you get from the store show here, where you can update them or take them off."),
      el("ul", { class: "rows" }, l.map(function (a) {
        return el("li", {}, picture("icon", a, 48, 48), el("div", {}, el("button", { type: "button", class: "see", "data-key": "see" + a.id, on: function () { go("one", a.id); } }, a.name),
          el("p", { class: a.update && !a.held ? "new" : "" }, a.installed + (a.held ? ", held there" : a.update ? ", and " + (a.version === a.installed ? "a newer copy" : a.version) + " is out" : !a.window && a.commands ? ". Type " + a.commands.join(" or ") + " in a terminal" : ""))), acts(a, false), wrong(a));
      }))];
  }
  function one(a) {
    if (!a) { where = { at: "apps", app: "" }; return apps(); }
    var row = function (k, v, c) { return v && [el("dt", {}, k), el("dd", { class: c }, v)]; };
    var link = function (u, t) { return u && el("a", { href: u, target: "_blank", rel: "noreferrer" }, t); };
    var from = places.from || "apps";
    return [el("p", { class: "back" }, el("button", { type: "button", "data-key": "back", on: function () { go(from); } }, from === "yours" ? "Back to yours" : "Back to all apps")),
      el("header", { class: "title" }, picture("icon", a, 80, 80), el("div", {}, el("h2", {}, a.name), el("p", {}, a.summary)), acts(a, true)), wrong(a),
      el("div", { class: "cols" },
        el("section", { class: "about" }, picture("shot", a, 1280, 800, "shot"), el("ul", {}, (a.about || []).map(function (t) { return el("li", {}, t); })),
          a.commands && !a.window && el("p", {}, a.installed ? "Type " : "It runs in a terminal. Once you have it, type ", el("code", {}, a.commands.join(" ")), a.installed ? " in a terminal to use it." : ".")),
        el("section", { class: "side", "aria-label": "Details" }, a.sum && picture("cloth", a, 640, 64, "strip"), el("dl", {},
          row("Seal", a.seal, "words"), row("Version", a.installed && a.installed !== a.version ? a.installed + " here, " + a.version + " in the store" : a.version), row("In the store since", a.listed), a.size && row("Download", size(a.size)), row("Needs", a.needs), row("Licence", a.licence),
          row("Comes for", a.on.join(", ")), a.store !== "edx" && row("Store", a.store), (a.homepage || a.source) && row("More", el("span", {}, link(a.homepage, "Website"), " ", link(a.source, "Source code"))))))];
  }

  function draw() {
    if (!now) return;
    var s = JSON.stringify([where, other, $("find").value, problem, now.apps.map(function (a) { return Object.assign({}, a, { job: a.job && [a.job.what, a.job.failed] }); }), now.asking, now.trouble, now.old, now.note]);
    if (s !== shape) {
      shape = s;
      var had = document.activeElement && document.activeElement.getAttribute("data-key");
      var notes = [];
      if (problem) notes.push(el("p", { role: "alert" }, el("span", {}, problem.charAt(0).toUpperCase() + problem.slice(1) + "."), button("OK", false, "pok", function () { problem = ""; shape = ""; draw(); })));
      if (now.trouble) notes.push(el("p", {}, el("span", {}, "The store can't be used right now: " + now.trouble), button("Try again", false, "again", function () { act("refresh"); })));
      else if (now.old) notes.push(el("p", {}, el("span", {}, "The store can't be reached, so this is its list from " + now.old + "."), button("Try again", false, "again", function () { act("refresh"); })));
      if (now.note) notes.push(el("p", {}, el("span", {}, now.note.charAt(0).toUpperCase() + now.note.slice(1)), button("OK", false, "note", function () { act("clear"); })));
      $("notes").replaceChildren.apply($("notes"), notes);
      var parts = [].concat(where.at === "one" ? one(find(where.app)) : where.at === "yours" ? yours() : apps()).filter(Boolean);
      $("main").replaceChildren.apply($("main"), parts);
      var n = now.apps.filter(function (a) { return a.update && !a.held; }).length, w = $("waiting");
      w.hidden = !n; w.textContent = n; w.setAttribute("aria-label", n === 1 ? "1 update" : n + " updates");
      document.querySelectorAll("[data-go]").forEach(function (b) { b.setAttribute("aria-pressed", String(b.dataset.go === (where.at === "one" ? places.from || "apps" : where.at))); });
      if (had) { var f = document.querySelector('[data-key="' + had + '"]'); if (f) f.focus({ preventScroll: true }); }
    }
    meters();
  }
  function take(v) {
    if (now && v.mark < now.mark) return;
    if (now) v.apps.forEach(function (a) {
      var b = find(a.id);
      if (b && b.job && !a.job) say(a.name + (a.installed ? " is ready" : b.installed ? " is off this computer" : " wasn't installed"));
    });
    now = v; draw();
  }
  function listen() {
    ask("/api/wait?since=" + (now ? now.mark : 0)).then(function (v) { take(v); tries = 0; listen(); }, function () {
      if (++tries > 3) { $("main").replaceChildren(el("p", { class: "none" }, "EDX Hub has stopped. Close this window and open it again.")); return; }
      setTimeout(listen, 700);
    });
  }
  var tries = 0;
  document.querySelectorAll("[data-go]").forEach(function (b) { b.addEventListener("click", function () { places.from = b.dataset.go; go(b.dataset.go); window.scrollTo(0, 0); }); });
  $("find").addEventListener("input", function () { if (where.at !== "apps") { places.from = "apps"; where = { at: "apps", app: "" }; } draw(); });
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && where.at === "one" && !$("off").open) go(places.from || "apps");
    if (e.key === "/" && !/INPUT/.test(document.activeElement.tagName)) { e.preventDefault(); $("find").focus(); }
  });
  listen();
})();
