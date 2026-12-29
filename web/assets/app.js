/* Guest-WiFi Contact Capture Portal — the operator dashboard.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy
 * of the eligibility logic to drift out of step with the tested one.
 *
 * Everything is built with createElement and textContent, never innerHTML: a
 * name, an email or a note is whatever a guest typed, and it goes into the page
 * as text, never as markup. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var n = document.createElement(tag);
    if (className) n.className = className;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (res) {
      var type = res.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!res.ok) throw new Error("the tool returned " + res.status);
        return res.text();
      }
      return res.json().then(function (payload) {
        if (!res.ok) throw new Error((payload && payload.error) || ("the tool returned " + res.status));
        return payload;
      });
    });
  }

  var state = null;

  var STATES = {
    "marketing": { cls: "green", label: "marketing consent" },
    "wifi-only": { cls: "grey", label: "WiFi only" },
    "withdrawn": { cls: "amber", label: "withdrawn" },
    "erased": { cls: "red", label: "erased" }
  };
  function styleFor(s) { return STATES[s] || { cls: "grey", label: s }; }

  /* ---------- tabs ---------- */
  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + b.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- load ---------- */
  function load() {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      renderCounts();
      renderContacts();
      renderExport();
      renderBranding();
      renderRules();
      renderLedger();
    }).catch(fail);
  }

  /* ---------- counts ---------- */
  function renderCounts() {
    var c = state.counts, box = byId("counts");
    clear(box);
    function tile(n, label, cls) {
      var d = el("div", "c " + (cls || "grey"));
      d.appendChild(el("div", "n", n));
      d.appendChild(el("div", "l", label));
      box.appendChild(d);
    }
    tile(c.total, "captured", "grey");
    tile(c.marketing, "marketing ok", "green");
    tile(c.wifiOnly, "wifi only", "grey");
    tile(c.withdrawn, "withdrawn", "amber");
    tile(c.erased, "erased", "red");
    tile(c.dueForDeletion, "due to delete", c.dueForDeletion > 0 ? "red" : "grey");
  }

  /* ---------- contacts ---------- */
  function field(dl, label, value, mono) {
    var d = el("div");
    d.appendChild(el("dt", null, label));
    d.appendChild(el("dd", mono ? "mono" : null, value));
    dl.appendChild(d);
  }

  function renderContacts() {
    var box = byId("contacts");
    clear(box);
    var note = byId("contacts-note");
    if (!state.contacts.length) {
      box.appendChild(el("p", "empty", "No contacts captured yet. Open the guest splash at /portal, or configure it under Splash & settings."));
      note.textContent = "";
      return;
    }
    note.textContent = "Newest capture first. Totals above are derived by replaying the ledger, not stored.";
    state.contacts.forEach(function (c) {
      var st = styleFor(c.state);
      var card = el("div", "rec " + st.cls);

      var head = el("div", "head");
      head.appendChild(el("span", "who", c.name || c.email || c.phone || c.key));
      head.appendChild(el("span", "sp"));
      head.appendChild(el("span", "chip " + st.cls, st.label));
      card.appendChild(head);

      var dl = el("dl");
      if (c.email) field(dl, "Email", c.email);
      if (c.phone) field(dl, "Phone", c.phone);
      if (c.site) field(dl, "Site", c.site);
      field(dl, "Captured", c.captureCount > 1 ? (c.firstCaptured + " → " + c.lastCaptured + " (" + c.captureCount + "×)") : c.lastCaptured);
      field(dl, "Region", c.region);
      if (c.enquiryWindowEnds) {
        var open = c.enquiryWindowEnds >= state.today;
        field(dl, "Enquiry window", (open ? "open until " : "closed ") + c.enquiryWindowEnds);
      }
      if (c.state === "erased" && c.deletableOn) {
        var due = c.deletableOn <= state.today;
        field(dl, "Keep until", c.deletableOn + (due ? " — now due to delete" : ""));
      }
      card.appendChild(dl);

      var v = el("p", "verdict-line", c.verdict.reason);
      var rule = el("span", "rule");
      rule.appendChild(document.createTextNode("Basis: " + c.verdict.ruleName + " "));
      rule.appendChild(el("span", c.verdict.ruleConfirmed ? "" : "unv", c.verdict.ruleConfirmed ? "(confirmed)" : "(check current rules)"));
      v.appendChild(rule);
      card.appendChild(v);

      if (c.lookAlike && c.lookAlike.length) {
        var la = el("div", "lookalike");
        la.appendChild(document.createTextNode("Looks like another contact — check before you withdraw or erase, so you reach the right person: "));
        c.lookAlike.forEach(function (k, i) {
          if (i) la.appendChild(document.createTextNode(", "));
          la.appendChild(el("code", null, k));
        });
        card.appendChild(la);
      }

      if (c.state !== "erased") {
        var acts = el("div", "acts");
        if (c.state === "marketing") {
          var wbtn = el("button", null, "Record withdrawal");
          wbtn.addEventListener("click", function () { recordAgainst("withdraw", c); });
          acts.appendChild(wbtn);
        }
        var ebtn = el("button", "danger", "Record erasure request");
        ebtn.addEventListener("click", function () { recordAgainst("erase", c); });
        acts.appendChild(ebtn);
        card.appendChild(acts);
      }

      box.appendChild(card);
    });
  }

  function recordAgainst(kind, c) {
    var who = c.name || c.email || c.phone || c.key;
    var msg = kind === "withdraw"
      ? "Record that " + who + " has withdrawn marketing consent? This adds a new ledger entry; it does not delete anything."
      : "Record an erasure request from " + who + "? Their data stays on the ledger for the minimum retention, then you delete it. This cannot be undone except by them signing in again.";
    if (!window.confirm(msg)) return;
    var note = window.prompt("Optional note (how the request was made):", "");
    if (note === null) return;
    api("POST", "/api/" + kind, { key: c.key, note: note }).then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      renderCounts(); renderContacts(); renderExport(); renderLedger();
      flash(kind === "withdraw" ? "Withdrawal recorded." : "Erasure request recorded.", "ok");
    }).catch(fail);
  }

  /* ---------- export ---------- */
  function renderExport() {
    var n = state.counts.marketing;
    var s = byId("export-summary");
    if (n === 0) {
      s.textContent = "No contact has given marketing consent yet — the export will contain only its header row.";
    } else {
      s.textContent = n + (n === 1 ? " contact has" : " contacts have") + " given marketing consent and will be in the export.";
    }
  }

  /* ---------- ledger ---------- */
  function renderLedger() {
    api("GET", "/api/ledger").then(function (data) {
      var v = byId("verify");
      clear(v);
      if (data.verify.ok) {
        v.className = "verify ok";
        v.appendChild(el("span", "chip green", "verified"));
        v.appendChild(el("span", null, data.verify.entries + " entries, hash chain intact."));
      } else {
        v.className = "verify bad";
        v.appendChild(el("span", "chip red", "broken"));
        v.appendChild(el("span", null, "Entry " + data.verify.brokenSeq + ": " + data.verify.reason));
      }

      var box = byId("ledger");
      clear(box);
      if (!data.events.length) {
        box.appendChild(el("p", "empty", "No entries yet."));
        return;
      }
      var kinds = { capture: "capture", withdraw: "withdrawal", erase: "erasure request" };
      data.events.forEach(function (ev) {
        var card = el("div", "rec entry");
        var head = el("div", "head");
        head.appendChild(el("span", "seq", "#" + ev.seq));
        head.appendChild(el("span", "who", kinds[ev.kind] || ev.kind));
        head.appendChild(el("span", "sp"));
        head.appendChild(el("span", "chip grey", ev.recordedAt.replace("T", " ").replace("Z", " UTC")));
        card.appendChild(head);

        var dl = el("dl");
        field(dl, "Contact key", ev.key, true);
        if (ev.kind === "capture") {
          if (ev.name) field(dl, "Name", ev.name);
          if (ev.email) field(dl, "Email", ev.email);
          if (ev.phone) field(dl, "Phone", ev.phone);
          if (ev.site) field(dl, "Site", ev.site);
          field(dl, "Marketing opt-in", ev.marketing ? "yes" : "no");
          field(dl, "Review prompt shown", ev.reviewPrompted ? "yes" : "no");
        }
        if (ev.note) field(dl, "Note", ev.note);
        card.appendChild(dl);

        card.appendChild(el("p", "hash", "hash " + ev.hash));
        box.appendChild(card);
      });
    }).catch(fail);
  }

  /* ---------- branding / settings ---------- */
  function renderBranding() {
    var c = state.config;
    byId("cf-name").value = c.businessName || "";
    byId("cf-tagline").value = c.tagline || "";
    byId("cf-region").value = c.region || "IN";
    byId("cf-consent").value = c.consentText || "";
    byId("cf-mkt").value = c.marketingOptInText || "";
    byId("cf-ask-name").checked = !!c.askName;
    byId("cf-ask-email").checked = !!c.askEmail;
    byId("cf-ask-phone").checked = !!c.askPhone;
    byId("cf-wifi").value = c.wifiInstructions || "";
    byId("cf-review-url").value = c.reviewUrl || "";
    byId("cf-review-prompt").value = c.reviewPrompt || "";
    byId("cf-enquiry").value = c.enquiryDays;
    byId("cf-retention").value = c.retentionDays;

    byId("enquiry-basis").textContent = basisText(state.enquiryBasis);
    byId("retention-basis").textContent = basisText(state.retentionBasis);

    var rb = byId("ready-banner");
    if (state.ready) {
      rb.className = "banner";
      rb.textContent = "The guest splash is live at /portal and will capture contacts.";
    } else {
      rb.className = "banner warn";
      rb.textContent = "The splash will not capture anyone yet: it needs a business name and a privacy notice below.";
    }
  }

  function basisText(b) {
    if (b.sourced) return "sourced figure — edit only if the rule has changed";
    return "your own policy — no statutory figure cited; check current rules";
  }

  byId("config-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var cfg = {
      businessName: byId("cf-name").value,
      tagline: byId("cf-tagline").value,
      region: byId("cf-region").value,
      consentText: byId("cf-consent").value,
      marketingOptInText: byId("cf-mkt").value,
      askName: byId("cf-ask-name").checked,
      askEmail: byId("cf-ask-email").checked,
      askPhone: byId("cf-ask-phone").checked,
      wifiInstructions: byId("cf-wifi").value,
      reviewUrl: byId("cf-review-url").value,
      reviewPrompt: byId("cf-review-prompt").value,
      enquiryDays: parseInt(byId("cf-enquiry").value, 10) || 0,
      retentionDays: parseInt(byId("cf-retention").value, 10) || 0
    };
    api("PUT", "/api/config", cfg).then(function (s) {
      state = s;
      renderCounts(); renderContacts(); renderExport(); renderBranding();
      byId("config-saved").textContent = "Saved.";
      setTimeout(function () { byId("config-saved").textContent = ""; }, 2500);
    }).catch(fail);
  });

  /* ---------- rules ---------- */
  function renderRules() {
    var box = byId("rules");
    clear(box);
    state.rules.forEach(function (r) {
      var card = el("div", "rule");
      card.appendChild(el("h3", null, r.name));
      card.appendChild(el("p", "says", r.says));
      var stamp = el("p");
      var s = el("span", "stamp " + (r.confirmed ? "ok" : "unv"), r.confirmed ? "confirmed " + r.checked : "check current rules");
      stamp.appendChild(s);
      card.appendChild(stamp);
      var src = el("p", "src");
      src.appendChild(document.createTextNode("Source: "));
      var a = el("a", null, r.source);
      a.setAttribute("href", r.source);
      a.setAttribute("rel", "noreferrer");
      src.appendChild(a);
      card.appendChild(src);
      box.appendChild(card);
    });

    var scope = byId("scope");
    clear(scope);
    [
      "It does not open the internet. Your router grants access; this is the splash and the consent record behind it.",
      "It does not send any email, SMS or WhatsApp. It prepares your list; you send from your own registered channel.",
      "It cannot see your DLT registration (India). A contact being marketable here does not mean an SMS to them is lawful.",
      "It does not sync between devices or machines. The data is one file on this computer.",
      "It does not decide the law for you. The figures are editable and each shows whether it is sourced or your own policy."
    ].forEach(function (t) { scope.appendChild(el("li", null, t)); });
  }

  load();
})();
