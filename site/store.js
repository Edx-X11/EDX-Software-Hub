// Works out which computer this is, shows what fits it, and adds Copy buttons. The page works without it too.
(function () {
  "use strict";
  var ua = navigator.userAgent, pf = (navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || "";
  function guess() {
    if (/Android/.test(ua)) return "android/arm64";
    if (/iPhone|iPad|iPod/.test(ua) || (/Mac/.test(pf) && navigator.maxTouchPoints > 1)) return "ios/any"; // an iPad says it's a Mac
    if (/Win/.test(pf)) return "windows/amd64";
    if (/Mac|darwin/i.test(pf)) return "darwin/arm64"; // browsers say Intel for every Mac, and most are Apple silicon now
    if (/FreeBSD/.test(pf + ua)) return "freebsd/amd64";
    if (/Linux|X11|CrOS|Chrome OS/.test(pf + ua)) return /aarch64|arm64/.test(pf + ua) ? "linux/arm64" : /armv/.test(pf + ua) ? "linux/armv7" : "linux/amd64";
    return "";
  }
  var KEY = "edxhub-os", pick = document.getElementById("system"), tabs = document.getElementById("tabs"), mine = guess(), os = null;
  try { os = localStorage.getItem(KEY); } catch (e) {}
  if (os === null) os = mine.split("/")[0];
  function phone(o) { return o === "android" || o === "ios"; }
  function set(s) {
    for (var i = 0; i < pick.options.length; i++) if (pick.options[i].value === s) { pick.selectedIndex = i; return true; }
    return false;
  }
  function all(q, f) { Array.prototype.forEach.call(document.querySelectorAll(q), f); }

  var find = document.getElementById("find");
  function front() {
    var n = 0, ws = find.value.toLowerCase().split(/\s+/).filter(Boolean);
    all(".app", function (li) {
      var fits = !os || li.dataset.fits.split(" ").some(function (p) { return p === "any/any" && !phone(os) || p.split("/")[0] === os; });
      li.hidden = !fits || !ws.every(function (w) { return li.dataset.words.indexOf(w) > -1; });
      if (!li.hidden) n++;
    });
    all(".shelf", function (x) { x.hidden = !x.querySelector("li:not([hidden])"); });
    all("[data-os]", function (b) { b.setAttribute("aria-pressed", String(b.dataset.os === os)); });
    [["iphone", "ios"], ["android", "android"]].forEach(function (x) { var s = document.getElementById(x[0]); if (s) s.hidden = os !== x[1]; });
    document.getElementById("none").hidden = n > 0;
    document.getElementById("count").textContent = n + (n === 1 ? " app" : " apps");
    all("[data-sys]", function (c) { c.hidden = !!os && !phone(os) && c.dataset.sys.split(" ").indexOf(os) < 0; });
  }
  function one() { all("[data-build]", function (b) { b.hidden = b.dataset.build !== pick.value; }); }

  if (pick) { // one app: this computer's download, or the nearest thing to it
    var near = function (o) {
      for (var i = 0; i < pick.options.length; i++) if (pick.options[i].value.split("/")[0] === o) { pick.selectedIndex = i; return true; }
      return false;
    };
    var ok = mine.split("/")[0] === os && set(mine) || os && set(os + "/any") || !phone(os) && set("any/any") || set(os === "darwin" ? "darwin/arm64" : os + "/amd64") || os && near(os);
    if (os && !ok) {
      var m = document.getElementById("missing");
      m.textContent = "It doesn't come for your " + (phone(os) ? "phone" : "computer") + " yet. These are the ones it has.";
      m.hidden = false;
    }
    one();
    pick.addEventListener("change", one);
  } else if (tabs) {
    tabs.hidden = false;
    if (!tabs.querySelector('[data-os="' + os + '"]')) os = "";
    tabs.addEventListener("click", function (e) {
      var b = e.target.closest("button");
      if (!b) return;
      os = b.dataset.os;
      try { localStorage.setItem(KEY, os); } catch (x) {}
      front();
    });
    find.addEventListener("input", front);
    front();
  }

  if (navigator.clipboard) all(".cmd", function (c) {
    var b = document.createElement("button"), t = c.querySelector("code").textContent;
    b.type = "button"; b.textContent = "Copy"; b.setAttribute("aria-label", "Copy: " + t);
    b.addEventListener("click", function () {
      navigator.clipboard.writeText(t).then(function () { b.textContent = "Copied"; setTimeout(function () { b.textContent = "Copy"; }, 1600); });
    });
    c.appendChild(b);
  });
})();
