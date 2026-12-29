/* The printable school completion record. It shows what the register holds for
 * one serial and draws nothing of its own. */
(function () {
  "use strict";
  function byId(id) { return document.getElementById(id); }
  function hm(min) { return min % 60 === 0 ? (min / 60) + " hours" : Math.floor(min / 60) + " h " + (min % 60) + " min"; }
  var serial = new URLSearchParams(location.search).get("serial") || "";
  byId("print").addEventListener("click", function () { window.print(); });
  fetch("api/record?serial=" + encodeURIComponent(serial)).then(function (r) {
    return r.json().then(function (p) { if (!r.ok) throw new Error(p.error || "the tool returned " + r.status); return p; });
  }).then(function (p) {
    var c = p.record.cert;
    byId("r-not-lto").textContent = p.qrText.split("\n")[0];
    if (!p.record.live) {
      byId("r-void").hidden = false;
      byId("r-void").textContent = "VOID — withdrawn by entry " + p.record.voidSeq + ": " + p.record.voidReason;
    }
    byId("r-school").textContent = c.schoolName;
    byId("r-school-sub").textContent = "LTO-accredited driving school" + (c.schoolAccredNo ? ", accreditation no. " + c.schoolAccredNo : "") + (p.school.address ? " · " + p.school.address : "");
    byId("r-title").textContent = c.course === "TDC" ? "Theoretical Driving Course — school completion record" : "Practical Driving Course, licence code " + c.licenceCode + " — school completion record";
    byId("r-name").textContent = c.studentName;
    byId("r-body").textContent = "completed " + hm(c.minutes) + " of signed-off instruction over " + c.days + " day(s), from " + c.firstDay + " to " + c.lastDay + ", against the school's rule of at least " + hm(c.rule.minMinutes) + " over " + c.rule.minDays + " day(s) (rules in force from " + c.rulesFrom + ").";
    var kv = byId("r-kv");
    [["LTMS client ID", c.ltmsClientId], ["Instructors", c.instructors.join("; ")], ["Issued on", c.issuedOn],
      c.oneDayFinding ? ["One-day finding", "instructor's finding recorded as register entry " + c.oneDayFinding] : null]
      .forEach(function (row) {
        if (!row) return;
        var dt = document.createElement("dt"); dt.textContent = row[0];
        var dd = document.createElement("dd"); dd.textContent = row[1];
        kv.appendChild(dt); kv.appendChild(dd);
      });
    byId("r-serial").textContent = "Serial " + c.serial;
    byId("r-check").textContent = "Check " + c.check;
    byId("r-qr").src = "api/qr.svg?serial=" + encodeURIComponent(c.serial);
    byId("paper").hidden = false;
    document.title = c.serial + " · School completion record";
  }).catch(function (e) {
    var f = byId("flash"); f.textContent = e.message; f.setAttribute("data-level", "bad"); f.hidden = false;
  });
})();
