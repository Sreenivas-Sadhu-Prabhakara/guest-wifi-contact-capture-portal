/* Guest-WiFi Contact Capture Portal — the guest-facing splash.
 *
 * It asks only for what the operator configured, shows the privacy notice, and
 * will not submit until the guest agrees to it. Marketing is a separate,
 * optional tick — a WiFi sign-in is never by itself marketing consent. After a
 * capture it shows the WiFi instructions and, if set, a review link the guest
 * taps on their own device (the tool sends nothing). */
(function () {
  "use strict";

  function byId(id) { return document.getElementById(id); }
  function set(id, hidden) { byId(id).hidden = hidden; }
  function flash(message, level) {
    var box = byId("splash-flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  var cfg = null;

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (res) {
      return res.json().then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the portal returned " + res.status));
        return p;
      });
    });
  }

  function loadSplash() {
    api("GET", "/api/splash").then(function (s) {
      cfg = s;
      set("loading", true);
      byId("nr-name").textContent = s.businessName || "Guest WiFi";
      if (!s.ready) { set("not-ready", false); return; }

      byId("biz-name").textContent = s.businessName;
      byId("biz-tagline").textContent = s.tagline || "";
      byId("biz-tagline").hidden = !s.tagline;
      byId("consent-text").textContent = s.consentText;

      set("f-name", !s.askName);
      set("f-email", !s.askEmail);
      set("f-phone", !s.askPhone);
      if (s.offersMarketing) {
        byId("marketing-text").textContent = s.marketingOptInText;
        set("f-marketing", false);
      }
      set("splash-form", false);
    }).catch(function (e) { byId("loading").textContent = e.message; });
  }

  byId("splash-form").addEventListener("submit", function (e) {
    e.preventDefault();
    if (!byId("g-consent").checked) {
      flash("Please tick that you agree, so we may give you WiFi.", "bad");
      return;
    }
    var body = {
      name: cfg.askName ? byId("g-name").value : "",
      email: cfg.askEmail ? byId("g-email").value : "",
      phone: cfg.askPhone ? byId("g-phone").value : "",
      marketing: cfg.offersMarketing ? byId("g-marketing").checked : false
    };
    byId("go").disabled = true;
    api("POST", "/api/capture", body).then(function (r) {
      set("splash-form", true);
      byId("wifi-instructions").textContent = r.wifiInstructions || "You're connected. Enjoy your stay.";
      if (r.reviewPrompt) { byId("review-prompt").textContent = r.reviewPrompt; set("review-prompt", false); }
      if (r.reviewUrl) {
        var a = byId("review-link");
        a.setAttribute("href", r.reviewUrl);
        set("review-link", false);
      }
      if (r.marketing) {
        byId("marketing-ack").textContent = "Thanks — we'll keep you posted about offers. You can ask us to stop any time.";
        set("marketing-ack", false);
      }
      set("done", false);
    }).catch(function (err) {
      byId("go").disabled = false;
      flash(err.message, "bad");
    });
  });

  loadSplash();
})();
