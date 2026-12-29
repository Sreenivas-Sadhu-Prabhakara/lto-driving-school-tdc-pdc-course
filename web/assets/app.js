/* Driving-School TDC/PDC Course Register — the local interface.
 *
 * Every rule lives in the Go package behind /api: whether hours count, whether
 * a record may be issued, what a serial is. This file draws the answers and
 * sends what is typed; it works nothing out for itself. Peso amounts go to the
 * server as typed and are read there.
 *
 * Everything is built with createElement and textContent, never innerHTML:
 * names are whatever was typed and go into the page as text. */
(function () {
  "use strict";

  /* ---------- helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }
  function append(parent) { for (var i = 1; i < arguments.length; i++) if (arguments[i]) parent.appendChild(arguments[i]); return parent; }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) box.scrollIntoView({ block: "nearest" });
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  // post sends one entry, reports its warnings, and redraws from the server.
  function post(entry, extra, done) {
    var body = { entry: entry };
    if (extra) Object.keys(extra).forEach(function (k) { body[k] = extra[k]; });
    return api("POST", "api/entry", body).then(function (res) {
      var msg = "Saved as entry " + res.entry.seq + ".";
      if (res.warnings.length) {
        flash(msg + " Check: " + res.warnings.join(" · "), "warn");
      } else {
        flash(msg, "ok");
      }
      if (done) done(res);
      return load();
    }).catch(fail);
  }

  function voidEntry(seq, what) {
    var reason = window.prompt("Void " + what + " (entry " + seq + ")? It stays in the register, marked void. Reason:");
    if (reason === null) return;
    if (!reason.trim()) { flash("A void needs a reason.", "bad"); return; }
    post({ kind: "void", ref: seq, reason: reason });
  }

  // Integer centavos to "PHP 1,000.00" without any floating-point step.
  function pesos(c) {
    var neg = c < 0; if (neg) c = -c;
    var s = String(c); while (s.length < 3) s = "0" + s;
    var whole = s.slice(0, -2), frac = s.slice(-2), out = "";
    for (var i = 0; i < whole.length; i++) {
      if (i > 0 && (whole.length - i) % 3 === 0) out += ",";
      out += whole[i];
    }
    return (neg ? "-" : "") + "PHP " + out + "." + frac;
  }
  function pesosInput(c) { return pesos(c).replace("PHP ", ""); }

  function hm(min) {
    if (min % 60 === 0) return (min / 60) + " h";
    if (min < 60) return min + " min";
    return Math.floor(min / 60) + " h " + (min % 60) + " min";
  }
  function hmInput(min) { return min % 60 === 0 ? String(min / 60) : Math.floor(min / 60) + ":" + ("0" + (min % 60)).slice(-2); }
  // "7" or "7:30" to minutes. Anything else is refused, never guessed.
  function parseHM(raw) {
    var m = /^\s*(\d{1,3})(?::([0-5]\d))?\s*$/.exec(raw || "");
    if (!m) return null;
    return parseInt(m[1], 10) * 60 + (m[2] ? parseInt(m[2], 10) : 0);
  }

  function option(value, label) { var o = el("option", null, label); o.value = value; return o; }
  function fillSelect(select, items, placeholder) {
    var keep = select.value;
    clear(select);
    if (placeholder) select.appendChild(option("", placeholder));
    items.forEach(function (it) { select.appendChild(option(it[0], it[1])); });
    if (Array.prototype.some.call(select.options, function (o) { return o.value === keep; })) select.value = keep;
  }

  function chip(text, level) { return el("span", "chip " + (level || ""), text); }

  function courseLabel(en) {
    if (en.course === "TDC") return "Theoretical (TDC)";
    return "Practical " + en.licenceCode + " (" + en.category + ")";
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
      byId("panel-" + b.getAttribute("data-tab")).hidden = !on;
    });
    if (name === "history") loadLog();
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { show(b.getAttribute("data-tab")); }); });

  /* ---------- state ---------- */

  var state = null;

  function load() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      draw();
    }).catch(fail);
  }

  function draw() {
    byId("data-file").textContent = state.dataFile;
    byId("not-lto").textContent = state.notLto + " A record is issued only when every rule in the Rules tab is met. It does not make the student, the school or anyone else compliant; LTO decides that.";
    var cb = byId("chain-banner");
    cb.hidden = state.chain.ok;
    cb.textContent = state.chain.ok ? "" : "The register file does not verify: " + state.chain.problem + ". It was changed outside this tool. No completion record can be issued until a good backup is put back.";
    var rb = byId("rules-banner");
    var unconfirmed = state.rulesSeq === 0 || !state.rules.confirmed;
    rb.hidden = !unconfirmed;
    rb.textContent = unconfirmed ? "The course rules have not been confirmed by the school. Every figure is a press-reported default until you check it in the Rules tab. No record can be issued before then." : "";
    drawStudents();
    drawSchedule();
    drawHours();
    drawRecords();
    drawRegister();
    drawRules();
  }

  /* ---------- students ---------- */

  function codeOptions() {
    var out = [];
    ["motorcycle", "light", "heavy"].forEach(function (cat) {
      (state.rules.codes[cat] || []).forEach(function (c) { out.push([c, c + " (" + cat + ")"]); });
    });
    return out;
  }

  function capHint() {
    var course = byId("en-course").value, rule;
    if (course === "TDC") rule = state.rules.tdc;
    else {
      var code = byId("en-code").value, cat = null;
      ["motorcycle", "light", "heavy"].forEach(function (c) { if ((state.rules.codes[c] || []).indexOf(code) >= 0) cat = c; });
      rule = cat ? state.rules.pdc[cat] : null;
    }
    byId("en-cap").textContent = rule && rule.feeCap > 0 ? "Fee cap in your rules: " + pesos(rule.feeCap) + ". A higher fee is saved with a warning." : "";
  }

  function drawStudents() {
    fillSelect(byId("en-student"), state.students.map(function (s) {
      return [s.id, s.name + (s.ltmsClientId ? " · LTMS " + s.ltmsClientId : " · no LTMS ID")];
    }), state.students.length ? "Choose a student" : "Add a student first");
    fillSelect(byId("en-code"), codeOptions());
    byId("en-code-field").hidden = byId("en-course").value !== "PDC";
    capHint();

    var filter = byId("en-filter").value, list = byId("enrol-list");
    clear(list);
    var shown = state.enrolments.filter(function (en) {
      var p = en.progress;
      if (filter === "ready") return p.ready;
      if (filter === "issued") return !!p.issued;
      if (filter === "open") return !p.issued;
      return true;
    });
    shown.forEach(function (en) { list.appendChild(enrolCard(en)); });
    byId("enrol-empty").hidden = shown.length > 0;
  }

  function enrolCard(en) {
    var p = en.progress, card = el("div", "rec");
    var head = append(el("div", "rec-head"), el("strong", null, en.studentName), el("span", "muted", courseLabel(en) + " · " + en.id));
    var status = p.issued ? chip("issued " + p.issued, "green") : p.ready ? chip("ready to issue", "green") : chip("not ready", "amber");
    head.appendChild(status);
    card.appendChild(head);

    var rule = p.rule;
    var meter = el("div", "meter");
    var pct = Math.min(100, Math.floor(p.countedMinutes * 10 / rule.minMinutes) * 10);
    var bar = el("span", "bar"); bar.appendChild(el("i", "w" + pct)); meter.appendChild(bar);
    meter.appendChild(el("span", null, hm(p.countedMinutes) + " of " + hm(rule.minMinutes) + " counted · " + p.countedDays + " of " + p.requiredDays + " day(s)" +
      (p.pendingMinutes ? " · " + hm(p.pendingMinutes) + " awaiting sign-off" : "") +
      (p.overCapMinutes ? " · " + hm(p.overCapMinutes) + " over the daily cap" : "")));
    card.appendChild(meter);

    var dl = el("dl", "kv");
    function kv(k, v) { append(dl, el("dt", null, k), el("dd", null, v)); }
    kv("Fee", pesos(en.fee));
    kv("Enrolment recorded", en.enrolledOn);
    if (p.days.length) kv("Days", p.days.map(function (d) { return d.date + " " + hm(d.counted) + (d.logged > d.counted ? " (of " + hm(d.logged) + ")" : ""); }).join(", "));
    if (p.modules.length) kv("Modules", p.modules.map(function (m) { return m.name + " " + hm(m.counted) + (m.required ? " / " + hm(m.required) : ""); }).join(", "));
    if (p.oneDayFinding) kv("One-day finding", "entry " + p.oneDayFinding);
    card.appendChild(dl);

    if (p.blockers.length && !p.issued) {
      var ul = el("ul", "reasons bad");
      p.blockers.forEach(function (b) { ul.appendChild(el("li", null, b)); });
      card.appendChild(ul);
    }
    if (p.warnings.length) {
      var wl = el("ul", "reasons warn");
      p.warnings.forEach(function (b) { wl.appendChild(el("li", null, b)); });
      card.appendChild(wl);
    }

    var acts = el("div", "acts");
    if (p.ready) {
      var issue = el("button", "btn primary small", "Issue completion record");
      issue.type = "button";
      issue.addEventListener("click", function () { issueRecord(en); });
      acts.appendChild(issue);
    }
    if (en.course === "PDC" && en.category === "motorcycle" && state.rules.motoOneDay && !p.oneDayFinding && !p.issued) {
      var fb = el("button", "btn ghost small", "Record one-day finding");
      fb.type = "button";
      fb.addEventListener("click", function () { findingForm(card, en); fb.disabled = true; });
      acts.appendChild(fb);
    }
    if (!en.hours.length && !p.issued) {
      var vb = el("button", "btn ghost small", "Void enrolment");
      vb.type = "button";
      vb.addEventListener("click", function () { voidEntry(en.seq, "this enrolment"); });
      acts.appendChild(vb);
    }
    card.appendChild(acts);
    return card;
  }

  function findingForm(card, en) {
    var box = el("form", "sub-card");
    var insSel = el("select"); insSel.id = "fd-ins-" + en.id;
    fillSelect(insSel, state.instructors.filter(function (i) { return i.valid && i.teaches.indexOf("PDC-motorcycle") >= 0; })
      .map(function (i) { return [i.id, i.name]; }), "Choose the instructor");
    var note = el("textarea"); note.id = "fd-note-" + en.id; note.rows = 2;
    var l1 = el("label", null, "Instructor making the finding"); l1.htmlFor = insSel.id;
    var l2 = el("label", null, "What the instructor observed"); l2.htmlFor = note.id;
    append(box, el("p", "hint", "A motorcycle practical course may finish in one day only when the instructor finds the student already has the knowledge. Record what they saw; it is kept with the record."),
      append(el("div", "field"), l1, insSel), append(el("div", "field"), l2, note));
    var save = el("button", "btn primary small", "Save finding"); save.type = "submit";
    box.appendChild(append(el("div", "btnrow"), save));
    box.addEventListener("submit", function (ev) {
      ev.preventDefault();
      post({ kind: "finding", finding: { enrolmentId: en.id, instructorId: insSel.value, note: note.value } });
    });
    card.appendChild(box);
  }

  function issueRecord(en) {
    if (!window.confirm("Issue the next serial for " + en.studentName + ", " + courseLabel(en) + "? A serial cannot be taken back, only voided.")) return;
    post({ kind: "cert", cert: { enrolmentId: en.id } }, null, function (res) {
      window.open("record.html?serial=" + encodeURIComponent(res.entry.cert.serial), "_blank", "noopener");
    });
  }

  byId("student-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    post({ kind: "student", student: { name: byId("st-name").value, ltmsClientId: byId("st-ltms").value } }, null, function () {
      byId("st-name").value = ""; byId("st-ltms").value = "";
    });
  });

  byId("en-course").addEventListener("change", function () {
    byId("en-code-field").hidden = this.value !== "PDC";
    byId("en-fee").value = ""; // a fee typed for one course does not carry to another
    capHint();
  });
  byId("en-code").addEventListener("change", function () { byId("en-fee").value = ""; capHint(); });
  byId("en-filter").addEventListener("change", drawStudents);

  byId("enrol-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var course = byId("en-course").value;
    if (!byId("en-student").value) { flash("Choose a student.", "bad"); return; }
    post({ kind: "enrol", enrolment: { studentId: byId("en-student").value, course: course, licenceCode: course === "PDC" ? byId("en-code").value : "" } },
      { fee: byId("en-fee").value }, function () { byId("en-fee").value = ""; });
  });

  /* ---------- schedule ---------- */

  function sessionCourse() {
    var v = byId("ss-course").value.split("-");
    return { course: v[0], category: v[1] || "" };
  }

  function drawSchedule() {
    var sc = sessionCourse(), key = sc.course === "TDC" ? "TDC" : "PDC-" + sc.category;
    var mods = sc.course === "TDC" ? state.rules.tdcModules : state.rules.pdcModules;
    fillSelect(byId("ss-module"), mods.map(function (m) { return [m.name, m.name]; }), mods.length ? null : "Add modules in the Rules tab first");
    fillSelect(byId("ss-ins"), state.instructors.filter(function (i) { return i.teaches.indexOf(key) >= 0; })
      .map(function (i) { return [i.id, i.name + " · accredited until " + i.accreditedUntil]; }), "Choose an instructor");
    byId("ss-plate-field").hidden = sc.course !== "PDC";
    fillSelect(byId("ss-plate"), state.vehicles.filter(function (v) { return v.category === sc.category; })
      .map(function (v) { return [v.plate, v.plate + " · " + (v.description || v.category) + " · registered until " + v.registeredUntil]; }), "Choose a vehicle");
    if (!byId("ss-date").value) byId("ss-date").value = state.today;

    var list = byId("session-list");
    clear(list);
    state.sessions.forEach(function (ss) {
      var card = el("div", "rec");
      var head = append(el("div", "rec-head"),
        el("strong", null, ss.date + " · " + ss.start + "–" + ss.end),
        el("span", "muted", (ss.course === "TDC" ? "TDC" : "PDC " + ss.category) + " · " + ss.module + " · " + ss.id));
      head.appendChild(ss.date > state.today ? chip("upcoming", "") : chip(ss.hours.length + " logged", ss.hours.length ? "green" : "amber"));
      card.appendChild(head);
      card.appendChild(el("p", "line", ss.instructorName + (ss.plate ? " · vehicle " + ss.plate : "") + " · " + hm(ss.minutes)));
      if (ss.students.length) card.appendChild(el("p", "line muted", "Logged: " + ss.students.join(", ")));
      if (!ss.hours.length) {
        var vb = el("button", "btn ghost small", "Cancel session");
        vb.type = "button";
        vb.addEventListener("click", function () { voidEntry(ss.seq, "session " + ss.id); });
        card.appendChild(append(el("div", "acts"), vb));
      }
      list.appendChild(card);
    });
    byId("session-empty").hidden = state.sessions.length > 0;
  }

  byId("ss-course").addEventListener("change", function () {
    // The instructor, vehicle and module chosen for one course do not carry to another.
    byId("ss-ins").value = ""; byId("ss-plate").value = "";
    drawSchedule();
  });

  byId("session-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var sc = sessionCourse();
    post({ kind: "session", session: { course: sc.course, category: sc.category, date: byId("ss-date").value, start: byId("ss-start").value,
      end: byId("ss-end").value, instructorId: byId("ss-ins").value, plate: sc.course === "PDC" ? byId("ss-plate").value : "", module: byId("ss-module").value } });
  });

  /* ---------- hours ---------- */

  function drawHours() {
    var past = state.sessions.filter(function (ss) { return ss.date <= state.today; });
    fillSelect(byId("h-session"), past.map(function (ss) {
      return [ss.id, ss.date + " " + ss.start + "–" + ss.end + " · " + (ss.course === "TDC" ? "TDC" : "PDC " + ss.category) + " · " + ss.module + " · " + ss.instructorName];
    }), past.length ? "Choose a session" : "No sessions dated today or earlier");
    drawSessionStudents();

    var pending = {}, order = [];
    state.enrolments.forEach(function (en) {
      en.hours.forEach(function (h) {
        if (h.signoffSeq) return;
        var k = h.hours.instructorId;
        if (!pending[k]) { pending[k] = []; order.push(k); }
        pending[k].push({ h: h, en: en });
      });
    });
    var list = byId("signoff-list");
    clear(list);
    order.forEach(function (insId) {
      var items = pending[insId], name = items[0].h.hours.instructorName;
      var card = el("div", "rec");
      card.appendChild(append(el("div", "rec-head"), el("strong", null, name), el("span", "muted", items.length + " entr" + (items.length === 1 ? "y" : "ies"))));
      var ul = el("ul", "plain");
      items.forEach(function (it) {
        var li = el("li", null, it.h.hours.date + " · " + it.en.studentName + " · " + it.h.hours.module + " · " + hm(it.h.hours.minutes) + " · entry " + it.h.seq);
        var vb = el("button", "linkish", "void");
        vb.type = "button";
        vb.addEventListener("click", function () { voidEntry(it.h.seq, "these hours"); });
        li.appendChild(document.createTextNode(" "));
        li.appendChild(vb);
        ul.appendChild(li);
      });
      card.appendChild(ul);
      var sb = el("button", "btn primary small", "Sign off as " + name);
      sb.type = "button";
      sb.addEventListener("click", function () {
        if (!window.confirm(name + ": you confirm these " + items.length + " entries are the hours each student completed with you?")) return;
        post({ kind: "signoff", signoff: { instructorId: insId, refs: items.map(function (it) { return it.h.seq; }) } });
      });
      card.appendChild(append(el("div", "acts"), sb));
      list.appendChild(card);
    });
    byId("signoff-empty").hidden = order.length > 0;
  }

  function drawSessionStudents() {
    var box = byId("h-students");
    clear(box);
    var id = byId("h-session").value;
    var ss = state.sessions.filter(function (x) { return x.id === id; })[0];
    if (!ss) return;
    var logged = {};
    ss.hours.forEach(function (h) { logged[h.hours.enrolmentId] = h; });
    var eligible = state.enrolments.filter(function (en) { return en.course === ss.course && (en.category || "") === (ss.category || "") && !en.progress.issued; });
    if (!eligible.length) { box.appendChild(el("p", "empty", "No open enrolment in this course.")); return; }
    eligible.forEach(function (en) {
      var row = el("div", "rec row-inline");
      row.appendChild(el("strong", null, en.studentName));
      var h = logged[en.id];
      if (h) {
        row.appendChild(el("span", "muted", hm(h.hours.minutes) + " logged · entry " + h.seq + (h.signoffSeq ? " · signed off" : " · awaiting sign-off")));
        if (!h.signoffSeq || !en.progress.issued) {
          var vb = el("button", "btn ghost small", "Void to correct");
          vb.type = "button";
          vb.addEventListener("click", function () { voidEntry(h.seq, "these hours"); });
          row.appendChild(vb);
        }
      } else {
        var inp = el("input"); inp.type = "text"; inp.id = "hm-" + en.id; inp.value = hmInput(ss.minutes); inp.inputMode = "numeric";
        var lab = el("label", "sr", "Hours attended by " + en.studentName); lab.htmlFor = inp.id;
        var lb = el("button", "btn primary small", "Log");
        lb.type = "button";
        lb.addEventListener("click", function () {
          var min = parseHM(inp.value);
          if (min === null) { flash("\"" + inp.value + "\" is not hours (7) or hours and minutes (7:30).", "bad"); return; }
          post({ kind: "hours", hours: { sessionId: ss.id, enrolmentId: en.id, minutes: min } });
        });
        append(row, lab, append(el("span", "inp hm"), inp), lb);
      }
      box.appendChild(row);
    });
  }
  byId("h-session").addEventListener("change", drawSessionStudents);

  /* ---------- records ---------- */

  function drawRecords() {
    var ready = byId("ready-list");
    clear(ready);
    var r = state.enrolments.filter(function (en) { return en.progress.ready; });
    r.forEach(function (en) { ready.appendChild(enrolCard(en)); });
    byId("ready-empty").hidden = r.length > 0;

    var list = byId("cert-list");
    clear(list);
    state.certs.slice().reverse().forEach(function (c) {
      var card = el("div", "rec" + (c.live ? "" : " void"));
      var head = append(el("div", "rec-head"), el("strong", "mono", c.cert.serial), el("span", "muted", c.cert.studentName + " · " + c.cert.issuedOn));
      head.appendChild(c.live ? chip("live", "green") : chip("VOID", "red"));
      card.appendChild(head);
      card.appendChild(el("p", "line", (c.cert.course === "TDC" ? "Theoretical" : "Practical " + c.cert.licenceCode) + " · " + hm(c.cert.minutes) + " over " + c.cert.days + " day(s) · check " + c.cert.check));
      if (!c.live) card.appendChild(el("p", "line bad-text", "Voided by entry " + c.voidSeq + ": " + c.voidReason));
      var acts = el("div", "acts");
      var pr = el("a", "btn ghost small", "Open / print");
      pr.href = "record.html?serial=" + encodeURIComponent(c.cert.serial);
      pr.target = "_blank"; pr.rel = "noopener";
      acts.appendChild(pr);
      if (c.live) {
        var vb = el("button", "btn ghost small", "Void");
        vb.type = "button";
        vb.addEventListener("click", function () { voidEntry(c.seq, "record " + c.cert.serial); });
        acts.appendChild(vb);
      }
      card.appendChild(acts);
      list.appendChild(card);
    });
    byId("cert-empty").hidden = state.certs.length > 0;
  }

  byId("verify-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("GET", "api/verify?text=" + encodeURIComponent(byId("verify-text").value)).then(function (v) {
      var out = byId("verify-out");
      clear(out);
      var level = v.status === "valid" ? "yes" : v.status === "no-check" ? "unknown" : "no";
      var box = el("div", "verdict " + level);
      var title = { valid: "In the register, check code matches", "no-check": "In the register, check code not given", void: "VOIDED record", altered: "Does NOT match the register", unknown: "Not in this register", unreadable: "No serial found", unverifiable: "Register file broken: cannot verify" }[v.status];
      append(box, el("div", "k", "Verification"), el("div", "v", title), el("div", "sub", v.message));
      if (v.record) {
        var c = v.record.cert, dl = el("dl", "kv");
        [["Student", c.studentName], ["LTMS client ID", c.ltmsClientId], ["Course", c.course === "TDC" ? "Theoretical" : "Practical " + c.licenceCode],
          ["Hours", hm(c.minutes) + " over " + c.days + " day(s), " + c.firstDay + " to " + c.lastDay], ["Issued", c.issuedOn]].concat(v.status === "altered" ? [] : [["Check code", c.check]])
          .forEach(function (kv) { append(dl, el("dt", null, kv[0]), el("dd", null, kv[1])); });
        box.appendChild(dl);
      }
      out.appendChild(box);
    }).catch(fail);
  });

  /* ---------- accreditation register ---------- */

  function drawRegister() {
    var cs = byId("chain-status");
    clear(cs);
    var v = el("div", "verdict " + (state.chain.ok ? "yes" : "no"));
    append(v, el("div", "k", "Register file"),
      el("div", "v", state.chain.ok ? "Hash chain verifies" : "Hash chain BROKEN"),
      el("div", "sub", state.chain.ok ? state.chain.entries + " entries, each linked to the one before by SHA-256. This shows no entry up to the last one was changed, inserted or removed by a plain edit of the file. Entries cut from the end of the file leave no break, so note this count. It does not show the entries were true." : state.chain.problem));
    cs.appendChild(v);

    if (state.hasSchool && !document.activeElement.closest("#school-form")) {
      byId("sc-name").value = state.school.name; byId("sc-accr").value = state.school.accreditationNo;
      byId("sc-until").value = state.school.accreditedUntil; byId("sc-prefix").value = state.school.serialPrefix;
      byId("sc-address").value = state.school.address;
    }

    var il = byId("ins-list");
    clear(il);
    state.instructors.forEach(function (i) {
      var card = el("div", "rec");
      var head = append(el("div", "rec-head"), el("strong", null, i.name), el("span", "muted", "accreditation " + i.accreditationNo + " · " + i.id));
      head.appendChild(i.valid ? chip("valid to " + i.accreditedUntil, "green") : chip("EXPIRED " + i.accreditedUntil, "red"));
      card.appendChild(head);
      card.appendChild(el("p", "line", "Teaches: " + i.teaches.join(", ")));
      var eb = el("button", "btn ghost small", "Edit");
      eb.type = "button";
      eb.addEventListener("click", function () { editInstructor(i); });
      card.appendChild(append(el("div", "acts"), eb));
      il.appendChild(card);
    });
    if (!state.instructors.length) il.appendChild(el("p", "empty", "No instructors yet."));

    var vl = byId("veh-list");
    clear(vl);
    state.vehicles.forEach(function (x) {
      var card = el("div", "rec");
      var head = append(el("div", "rec-head"), el("strong", "mono", x.plate), el("span", "muted", x.category + (x.description ? " · " + x.description : "") + (x.dualControl ? " · dual controls" : "")));
      head.appendChild(x.valid ? chip("registered to " + x.registeredUntil, "green") : chip("EXPIRED " + x.registeredUntil, "red"));
      card.appendChild(head);
      vl.appendChild(card);
    });
    if (!state.vehicles.length) vl.appendChild(el("p", "empty", "No vehicles yet."));
  }

  function editInstructor(i) {
    byId("ins-id").value = i.id; byId("ins-name").value = i.name; byId("ins-accr").value = i.accreditationNo; byId("ins-until").value = i.accreditedUntil;
    document.querySelectorAll("input[name=teaches]").forEach(function (cb) { cb.checked = i.teaches.indexOf(cb.value) >= 0; });
    byId("ins-form-title").textContent = "Update " + i.name + " (a new version; the old one stays in the history)";
    byId("ins-cancel").hidden = false;
    byId("ins-name").focus();
  }
  function resetInstructor() {
    byId("ins-form").reset(); byId("ins-id").value = "";
    byId("ins-form-title").textContent = "Add an instructor"; byId("ins-cancel").hidden = true;
  }
  byId("ins-cancel").addEventListener("click", resetInstructor);

  byId("school-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    post({ kind: "school", school: { name: byId("sc-name").value, accreditationNo: byId("sc-accr").value, accreditedUntil: byId("sc-until").value,
      serialPrefix: byId("sc-prefix").value, address: byId("sc-address").value } }).then(function () { document.activeElement.blur(); });
  });

  byId("ins-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var teaches = [];
    document.querySelectorAll("input[name=teaches]:checked").forEach(function (cb) { teaches.push(cb.value); });
    post({ kind: "instructor", instructor: { id: byId("ins-id").value, name: byId("ins-name").value, accreditationNo: byId("ins-accr").value,
      accreditedUntil: byId("ins-until").value, teaches: teaches } }, null, resetInstructor);
  });

  byId("veh-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    post({ kind: "vehicle", vehicle: { plate: byId("veh-plate").value, category: byId("veh-cat").value, registeredUntil: byId("veh-until").value,
      description: byId("veh-desc").value, dualControl: byId("veh-dual").checked } }, null, function () { byId("veh-form").reset(); });
  });

  /* ---------- rules ---------- */

  var rulesDrawnFor = -1;
  var COURSES = [["TDC", "Theoretical course (TDC)"], ["motorcycle", "Practical, motorcycle"], ["light", "Practical, light vehicle"], ["heavy", "Practical, heavy vehicle"]];

  function ruleOf(r, key) { return key === "TDC" ? r.tdc : r.pdc[key]; }

  function fillRules(r) {
    byId("r-from").value = r.effectiveFrom;
    var box = byId("rules-courses");
    clear(box);
    COURSES.forEach(function (c) {
      var rule = ruleOf(r, c[0]), fs = el("fieldset", "rulebox");
      fs.appendChild(el("legend", null, c[1]));
      var grid = el("div", "row4");
      [["min", "Minimum hours", hmInput(rule.minMinutes)], ["days", "Minimum days", String(rule.minDays)],
        ["cap", "Hours counted per day (0 = no cap)", hmInput(rule.maxMinutesPerDay)], ["fee", "Fee cap, pesos (empty = none)", rule.feeCap ? pesosInput(rule.feeCap) : ""]]
        .forEach(function (f) {
          var inp = el("input"); inp.type = "text"; inp.id = "r-" + c[0] + "-" + f[0]; inp.value = f[2];
          var lab = el("label", null, f[1]); lab.htmlFor = inp.id;
          grid.appendChild(append(el("div", "field"), lab, append(el("div", "inp"), inp)));
        });
      fs.appendChild(grid);
      fs.appendChild(el("p", "source", "Source: " + rule.source));
      box.appendChild(fs);
    });
    byId("r-moto1").checked = r.motoOneDay;
    ["motorcycle", "light", "heavy"].forEach(function (cat) { byId("r-codes-" + cat).value = (r.codes[cat] || []).join(" "); });
    function mods(list) { return list.map(function (m) { return m.name + (m.minMinutes ? " | " + hmInput(m.minMinutes) : ""); }).join("\n"); }
    byId("r-tdc-mods").value = mods(r.tdcModules);
    byId("r-pdc-mods").value = mods(r.pdcModules);
    // Confirmation never carries over: each saved version is confirmed afresh.
    byId("r-confirm").checked = false;
    byId("r-by").value = ""; byId("r-note").value = "";
  }

  function drawRules() {
    var st = byId("rules-status");
    clear(st);
    var ok = state.rulesSeq > 0 && state.rules.confirmed;
    var v = el("div", "verdict " + (ok ? "yes" : "no"));
    append(v, el("div", "k", "Rules in force"),
      el("div", "v", ok ? "Confirmed by " + state.rules.confirmedBy : state.rulesSeq ? "Saved but NOT confirmed" : "Built-in defaults, NOT confirmed"),
      el("div", "sub", ok ? "Entry " + state.rulesSeq + ", in force from " + state.rules.effectiveFrom + (state.rules.confirmationNote ? ", checked against " + state.rules.confirmationNote : "") + "." : "Records stay blocked until the figures are checked and confirmed."));
    st.appendChild(v);
    if (rulesDrawnFor !== state.rulesSeq) { fillRules(state.rules); rulesDrawnFor = state.rulesSeq; }
  }

  function parseModules(text, label) {
    var out = [];
    text.split("\n").forEach(function (line) {
      if (!line.trim()) return;
      var parts = line.split("|"), min = 0;
      if (parts.length > 2) throw new Error(label + ": \"" + line + "\" has more than one |");
      if (parts.length === 2) {
        min = parseHM(parts[1]);
        if (min === null) throw new Error(label + ": \"" + parts[1].trim() + "\" is not hours (2) or hours and minutes (2:30)");
      }
      out.push({ name: parts[0].trim(), minMinutes: min });
    });
    return out;
  }

  byId("rules-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    try {
      var r = { effectiveFrom: byId("r-from").value, tdc: null, pdc: {}, motoOneDay: byId("r-moto1").checked, codes: {},
        tdcModules: parseModules(byId("r-tdc-mods").value, "Theoretical modules"), pdcModules: parseModules(byId("r-pdc-mods").value, "Practical modules"),
        confirmed: byId("r-confirm").checked, confirmedBy: byId("r-by").value, confirmationNote: byId("r-note").value };
      var caps = {};
      COURSES.forEach(function (c) {
        var min = parseHM(byId("r-" + c[0] + "-min").value), cap = parseHM(byId("r-" + c[0] + "-cap").value);
        var days = /^\s*\d{1,2}\s*$/.test(byId("r-" + c[0] + "-days").value) ? parseInt(byId("r-" + c[0] + "-days").value, 10) : null;
        if (min === null || cap === null || days === null) throw new Error(c[1] + ": hours are typed as 15 or 7:30, days as a whole number");
        var rule = { minMinutes: min, minDays: days, maxMinutesPerDay: cap, feeCap: 0, source: ruleOf(state.rules, c[0]).source };
        caps[c[0]] = byId("r-" + c[0] + "-fee").value;
        if (c[0] === "TDC") r.tdc = rule; else r.pdc[c[0]] = rule;
      });
      ["motorcycle", "light", "heavy"].forEach(function (cat) { r.codes[cat] = byId("r-codes-" + cat).value.split(/[\s,]+/).filter(Boolean); });
    } catch (e) { fail(e); return; }
    rulesDrawnFor = -1;
    post({ kind: "rules", rules: r }, { feeCaps: caps });
  });

  byId("r-defaults").addEventListener("click", function () {
    var d = JSON.parse(JSON.stringify(state.defaults));
    d.tdcModules = state.rules.tdcModules; d.pdcModules = state.rules.pdcModules;
    fillRules(d);
    flash("The reported figures are in the form. Nothing is saved until you press Save rules.", "warn");
  });

  /* ---------- history ---------- */

  function describe(e) {
    switch (e.kind) {
      case "school": return "School details: " + e.school.name + ", prefix " + e.school.serialPrefix;
      case "rules": return "Rules version from " + e.rules.effectiveFrom + (e.rules.confirmed ? ", confirmed by " + e.rules.confirmedBy : ", not confirmed");
      case "instructor": return "Instructor " + e.instructor.id + ": " + e.instructor.name + ", accreditation " + e.instructor.accreditationNo + " to " + e.instructor.accreditedUntil;
      case "vehicle": return "Vehicle " + e.vehicle.plate + " (" + e.vehicle.category + "), registered to " + e.vehicle.registeredUntil;
      case "student": return "Student " + e.student.id + ": " + e.student.name;
      case "enrol": return "Enrolment " + e.enrolment.id + ": " + e.enrolment.studentId + " in " + e.enrolment.course + (e.enrolment.licenceCode ? " " + e.enrolment.licenceCode : "") + ", fee " + pesos(e.enrolment.fee);
      case "session": return "Session " + e.session.id + ": " + e.session.date + " " + e.session.start + "–" + e.session.end + ", " + e.session.module;
      case "hours": return "Hours: " + hm(e.hours.minutes) + " for " + e.hours.enrolmentId + " in " + e.hours.sessionId + " (" + e.hours.date + ")" + (e.hours.replaces ? ", replaces entry " + e.hours.replaces : "");
      case "signoff": return "Sign-off by " + e.signoff.instructorId + " of entries " + e.signoff.refs.join(", ");
      case "finding": return "One-day finding for " + e.finding.enrolmentId + " by " + e.finding.instructorId + ": " + e.finding.note;
      case "cert": return "Completion record " + e.cert.serial + " for " + e.cert.studentName;
      case "void": return "VOID of entry " + e.ref + ": " + e.reason;
    }
    return e.kind;
  }

  function loadLog() {
    api("GET", "api/log").then(function (res) {
      var list = byId("log-list");
      clear(list);
      res.entries.slice().reverse().forEach(function (e) {
        var card = el("div", "rec" + (e.kind === "void" ? " void" : ""));
        card.appendChild(append(el("div", "rec-head"), el("strong", "mono", "#" + e.seq), el("span", "muted", "recorded " + e.recordedAt.replace("T", " "))));
        card.appendChild(el("p", "line", describe(e)));
        card.appendChild(el("p", "line mono hash", e.hash.slice(0, 16) + "…"));
        list.appendChild(card);
      });
      byId("log-empty").hidden = res.entries.length > 0;
    }).catch(fail);
  }

  load();
})();
