// Works out which computer this is, shows what fits it, and adds Copy buttons. The page works without it too.
(function () {
  "use strict";
  var ua = navigator.userAgent, pf = (navigator.userAgentData && navigator.userAgentData.platform) || navigator.platform || "";
  function guess() {
    if (/Android|iPhone|iPad/.test(ua) || (/Mac/.test(pf) && navigator.maxTouchPoints > 1)) return ""; // a phone: show everything
    if (/Win/.test(pf)) return "windows/amd64";
    if (/Mac|darwin/i.test(pf)) return "darwin/arm64"; // browsers say Intel for every Mac, and most are Apple silicon now
    if (/FreeBSD/.test(pf + ua)) return "freebsd/amd64";
    if (/Linux|X11|CrOS|Chrome OS/.test(pf + ua)) return /aarch64|arm64/.test(pf + ua) ? "linux/arm64" : /armv/.test(pf + ua) ? "linux/armv7" : "linux/amd64";
    return "";
  }
  var KEY = "rbihub-system", pick = document.getElementById("system"), mine = "";
  try { mine = localStorage.getItem(KEY) || ""; } catch (e) {}
  mine = mine || guess();
  function has(list, s) { return !s || list.indexOf(s) > -1 || list.indexOf(s.split("/")[0] + "/any") > -1 || list.indexOf("any/any") > -1; }
  function set(s) {
    for (var i = 0; i < pick.options.length; i++) if (pick.options[i].value === s) { pick.selectedIndex = i; return true; }
    return false;
  }
  function all(q, f) { Array.prototype.forEach.call(document.querySelectorAll(q), f); }

  var find = document.getElementById("find");
  function front() {
    var s = pick.value, n = 0, ws = find.value.toLowerCase().split(/\s+/).filter(Boolean);
    all(".app", function (li) {
      var hay = li.dataset.words;
      li.hidden = !has(li.dataset.fits.split(" "), s) || !ws.every(function (w) { return hay.indexOf(w) > -1; });
      if (!li.hidden) n++;
    });
    all(".shelf", function (x) { x.hidden = !x.querySelector("li:not([hidden])"); });
    document.getElementById("none").hidden = n > 0;
    document.getElementById("count").textContent = n + (n === 1 ? " app" : " apps");
    all("[data-sys]", function (c) { c.hidden = !!s && c.dataset.sys.split(" ").indexOf(s.split("/")[0]) < 0; });
  }
  function one() { all("[data-build]", function (b) { b.hidden = b.dataset.build !== pick.value; }); }

  if (pick && pick.hasAttribute("data-app")) {
    if (mine && !set(mine) && !set(mine.split("/")[0] + "/any") && !set("any/any")) {
      var m = document.getElementById("missing");
      m.textContent = "It doesn't come for your computer yet. These are the ones it has.";
      m.hidden = false;
    }
    one();
    pick.addEventListener("change", one);
  } else if (pick) {
    set(mine); front();
    find.addEventListener("input", front);
    pick.addEventListener("change", function () { try { localStorage.setItem(KEY, pick.value); } catch (e) {} front(); });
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
