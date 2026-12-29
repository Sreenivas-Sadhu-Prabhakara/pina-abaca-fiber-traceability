/* Pina & abaca fibre traceability — the browser client. It talks only to /api
   on the same loopback origin, builds every piece of markup with class names and
   never an inline style attribute (the page's strict policy would drop those),
   and escapes every value a person typed before it goes into the page. */
(function () {
  "use strict";

  var state = { batches: [], stages: [], units: [], anchors: [], org: "", dataFile: "", integrity: {} };
  var sheetCache = {}; // batchId -> last fetched view, for correction pre-fill

  // ---------- plumbing ----------

  function esc(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function api(method, path, body) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    return fetch(path, opts).then(function (r) {
      return r.text().then(function (t) {
        var data = t ? JSON.parse(t) : {};
        if (!r.ok) throw new Error(data.error || ("request failed (" + r.status + ")"));
        return data;
      });
    });
  }

  var flashEl = document.getElementById("flash");
  var flashTimer = null;
  function flash(msg, level) {
    flashEl.hidden = false;
    flashEl.textContent = msg;
    if (level) flashEl.setAttribute("data-level", level); else flashEl.removeAttribute("data-level");
    if (flashTimer) clearTimeout(flashTimer);
    if (level !== "bad") flashTimer = setTimeout(function () { flashEl.hidden = true; }, 6000);
  }
  function flashList(msg, items, level) {
    flashEl.hidden = false;
    var h = "<strong>" + esc(msg) + "</strong><ul>";
    items.forEach(function (i) { h += "<li>" + esc(i) + "</li>"; });
    flashEl.innerHTML = h + "</ul>";
    if (level) flashEl.setAttribute("data-level", level); else flashEl.removeAttribute("data-level");
  }

  function $(id) { return document.getElementById(id); }
  function opt(value, label) {
    var o = document.createElement("option");
    o.value = value;            // always an explicit value
    o.textContent = label;
    return o;
  }
  function fillSelect(sel, items, placeholder) {
    sel.innerHTML = "";
    if (placeholder) sel.appendChild(opt("", placeholder));
    items.forEach(function (it) { sel.appendChild(opt(it.value, it.label)); });
  }

  // ---------- tabs ----------

  var tabs = Array.prototype.slice.call(document.querySelectorAll(".tabs [data-tab]"));
  function showTab(name) {
    tabs.forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
    });
    ["batches", "sheet", "record", "correct", "audit", "about"].forEach(function (p) {
      $("panel-" + p).hidden = p !== name;
    });
    if (name === "record") $("h-date").value = today();      // take today at the moment of entry
    if (name === "sheet") refreshSheet();
    if (name === "audit") refreshAudit();
  }
  tabs.forEach(function (b) { b.addEventListener("click", function () { showTab(b.getAttribute("data-tab")); }); });

  function today() {
    var d = new Date();
    return d.getFullYear() + "-" + String(d.getMonth() + 1).padStart(2, "0") + "-" + String(d.getDate()).padStart(2, "0");
  }

  // ---------- state ----------

  function loadState() {
    return api("GET", "api/state").then(function (s) {
      state = s;
      $("data-file").textContent = s.dataFile;
      $("data-file-full").textContent = s.dataFile;
      $("org-name").value = s.org || "";
      renderBatchList();
      fillBatchSelects();
      fillStageSelects();
      fillUnitSelects();
    });
  }

  function batchItems() {
    return (state.batches || []).map(function (b) {
      return { value: b.id, label: b.id + " (" + b.fiberType + ")" };
    });
  }
  function fillBatchSelects() {
    ["sheet-batch", "h-batch", "c-batch", "audit-batch"].forEach(function (id) {
      var sel = $(id), prev = sel.value;
      fillSelect(sel, batchItems(), state.batches.length ? "" : "— open a batch first —");
      if (prev) sel.value = prev;
    });
  }
  function fillStageSelects() {
    var items = state.stages.map(function (s) { return { value: s.code, label: s.label }; });
    fillSelect($("h-stage"), items);
    fillSelect($("c-stage"), items);
  }
  function fillUnitSelects() {
    var items = state.units.map(function (u) { return { value: u, label: u }; });
    ["h-qtyin-unit", "h-qtyout-unit", "c-qtyin-unit", "c-qtyout-unit"].forEach(function (id) {
      fillSelect($(id), items);
      $(id).value = "g";
    });
  }

  function renderBatchList() {
    var host = $("batch-list"), empty = $("batch-empty");
    host.innerHTML = "";
    if (!state.batches.length) { empty.hidden = false; return; }
    empty.hidden = true;
    var grid = document.createElement("div");
    grid.className = "batchgrid";
    state.batches.forEach(function (b) {
      var card = document.createElement("div");
      card.className = "batchcard" + (b.complete ? " ok" : "");
      card.innerHTML =
        "<h3>" + esc(b.id) + "</h3>" +
        "<p class='meta'><span class='fiber'>" + esc(b.fiberType) + "</span>" +
        (b.title ? " · " + esc(b.title) : "") + "</p>" +
        "<p class='meta'>" + b.hops + " hop" + (b.hops === 1 ? "" : "s") +
        (b.sealed ? " · sealed" : "") +
        " · " + (b.complete ? "all four RA 9242 steps recorded in PH" : "RA 9242 steps not all recorded") + "</p>";
      var btn = document.createElement("button");
      btn.className = "btn ghost";
      btn.type = "button";
      btn.textContent = "Open provenance sheet";
      btn.addEventListener("click", function () {
        $("sheet-batch").value = b.id;
        showTab("sheet");
      });
      card.appendChild(btn);
      grid.appendChild(card);
    });
    host.appendChild(grid);
  }

  // ---------- open a batch ----------

  $("open-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var body = { batchId: $("o-id").value, fiberType: $("o-fiber").value, title: $("o-title").value };
    api("POST", "api/open", body).then(function (res) {
      if (res.warnings && res.warnings.length) flashList("Batch opened, but note:", res.warnings, "bad");
      else flash("Batch " + res.entry.batchId + " opened.", "ok");
      $("o-id").value = ""; $("o-fiber").value = ""; $("o-title").value = "";
      return loadState();
    }).catch(function (err) { flash(err.message, "bad"); });
  });

  // ---------- record a hop ----------

  function gatherHop(prefix) {
    return {
      batchId: $(prefix + "batch").value,
      stage: $(prefix + "stage").value,
      eventDate: $(prefix + "date").value,
      place: {
        barangay: $(prefix + "barangay").value,
        municipality: $(prefix + "muni").value,
        province: $(prefix + "province").value,
        inPhilippines: $(prefix + "inph").checked
      },
      actor: $(prefix + "actor").value,
      actorRole: $(prefix + "role").value,
      qtyIn: $(prefix + "qtyin").value,
      qtyInUnit: $(prefix + "qtyin-unit").value,
      qtyOut: $(prefix + "qtyout").value,
      qtyOutUnit: $(prefix + "qtyout-unit").value,
      notes: $(prefix + "notes").value
    };
  }

  $("hop-form").addEventListener("submit", function (e) {
    e.preventDefault();
    if (!$("h-batch").value) { flash("Open a batch first.", "bad"); return; }
    api("POST", "api/hop", gatherHop("h-")).then(function (en) {
      flash("Hop recorded as entry " + en.seq + ".", "ok");
      ["h-barangay", "h-muni", "h-province", "h-actor", "h-role", "h-qtyin", "h-qtyout", "h-notes"].forEach(function (id) { $(id).value = ""; });
      $("h-inph").checked = false;
      return loadState();
    }).catch(function (err) { flash(err.message, "bad"); });
  });

  // ---------- correct an entry ----------

  function loadCorrectEntries() {
    var id = $("c-batch").value;
    var sel = $("c-entry");
    sel.innerHTML = "";
    if (!id) { sel.appendChild(opt("", "— pick a batch —")); return; }
    api("GET", "api/batch?id=" + encodeURIComponent(id)).then(function (v) {
      sheetCache[id] = v;
      var hops = v.hops || [];
      if (!hops.length) { sel.appendChild(opt("", "— no hops to correct —")); return; }
      sel.appendChild(opt("", "— pick a hop —"));
      hops.forEach(function (h) {
        sel.appendChild(opt(String(h.seq), "entry " + h.seq + ": " + h.stageLabel + " · " + (h.eventDate || "no date") + " · " + (h.placeText || "no place")));
      });
    }).catch(function (err) { flash(err.message, "bad"); });
  }

  $("c-batch").addEventListener("change", loadCorrectEntries);

  $("c-entry").addEventListener("change", function () {
    var id = $("c-batch").value, seq = parseInt($("c-entry").value, 10);
    var v = sheetCache[id];
    if (!v || !seq) return;
    var h = (v.hops || []).filter(function (x) { return x.seq === seq; })[0];
    if (!h) return;
    // Pre-fill in the stored base unit so every value reads back through the
    // same parser unchanged (base amounts are whole numbers).
    $("c-stage").value = h.stage;
    $("c-date").value = h.eventDate || "";
    $("c-barangay").value = h.place.barangay || "";
    $("c-muni").value = h.place.municipality || "";
    $("c-province").value = h.place.province || "";
    $("c-inph").checked = !!h.place.inPhilippines;
    $("c-actor").value = h.actor || "";
    $("c-role").value = h.actorRole || "";
    prefillQty("c-qtyin", h.qtyIn);
    prefillQty("c-qtyout", h.qtyOut);
    $("c-notes").value = h.notes || "";
  });

  function prefillQty(prefix, q) {
    if (q && q.base) { $(prefix).value = String(q.amount); $(prefix + "-unit").value = q.base; }
    else { $(prefix).value = ""; $(prefix + "-unit").value = "g"; }
  }

  $("correct-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var seq = parseInt($("c-entry").value, 10);
    if (!seq) { flash("Pick the hop to correct.", "bad"); return; }
    var body = gatherHop("c-");
    body.supersedes = seq;
    body.reason = $("c-reason").value;
    api("POST", "api/correct", body).then(function (en) {
      flash("Correction recorded as entry " + en.seq + ", superseding entry " + seq + ".", "ok");
      $("c-reason").value = "";
      return loadState();
    }).then(loadCorrectEntries).catch(function (err) { flash(err.message, "bad"); });
  });

  // ---------- provenance sheet ----------

  $("sheet-batch").addEventListener("change", refreshSheet);
  $("sheet-print").addEventListener("click", function () { window.print(); });
  $("sheet-export").addEventListener("click", function (e) {
    var id = $("sheet-batch").value;
    if (!id) { e.preventDefault(); flash("Choose a batch first.", "bad"); }
  });
  $("sheet-seal").addEventListener("click", function () {
    var id = $("sheet-batch").value;
    if (!id) { flash("Choose a batch first.", "bad"); return; }
    if (!window.confirm("Seal batch " + id + "? No more hops can be added to it; a correction still can.")) return;
    api("POST", "api/seal", { batchId: id }).then(function () {
      flash("Batch " + id + " sealed.", "ok");
      return loadState();
    }).then(refreshSheet).catch(function (err) { flash(err.message, "bad"); });
  });

  function refreshSheet() {
    var id = $("sheet-batch").value;
    $("sheet-export").setAttribute("href", id ? "api/batch.csv?id=" + encodeURIComponent(id) : "#");
    var host = $("sheet-body");
    if (!id) { host.innerHTML = "<p class='empty'>Choose a batch to see its provenance.</p>"; return; }
    api("GET", "api/batch?id=" + encodeURIComponent(id)).then(function (v) {
      sheetCache[id] = v;
      host.innerHTML = renderSheet(v);
    }).catch(function (err) { host.innerHTML = "<p class='notice warn'>" + esc(err.message) + "</p>"; });
  }

  function renderSheet(v) {
    var h = "";
    h += "<div class='sheethead'>";
    if (state.org) h += "<p class='org'>" + esc(state.org) + "</p>";
    h += "<h2>" + esc(v.id) + (v.sealed ? " · sealed" : "") + "</h2>";
    h += "<p class='sub2'><strong>" + esc(v.fiberType) + "</strong>" + (v.title ? " · " + esc(v.title) : "") +
      " · " + (v.hops.length) + " hop" + (v.hops.length === 1 ? "" : "s") + " on the record</p>";
    h += "</div>";

    // integrity first — a broken chain is the loudest thing on the page
    h += "<div class='notice " + (v.chainIntact ? "good" : "warn") + "'>" +
      (v.chainIntact ? "Record verified: " : "RECORD BROKEN: ") + esc(v.integrityNote) + "</div>";

    // RA 9242 facts
    h += "<h3 class='sub'>RA 9242 place-facts <span class='basis unverified'>facts, not a pass mark</span></h3>";
    h += "<div class='facts'>";
    v.anchors.forEach(function (a) {
      h += "<div class='fact " + (a.satisfied ? "yes" : "no") + "'>" +
        "<p class='lab'>" + esc(a.label) + "</p>" +
        "<p class='place'>" + (a.placeText ? esc(a.placeText) : "—") + "</p>" +
        "<p class='state'>" + esc(a.note) + "</p></div>";
    });
    h += "</div>";
    if (v.complete) {
      h += "<div class='notice good'>All four RA 9242 steps have a recorded place in the Philippines. This is a record of facts, not a determination that the batch is compliant or certified.</div>";
    } else {
      h += "<div class='notice info'>Not all four RA 9242 steps have a recorded place in the Philippines. Missing: " +
        esc(v.missing.join(", ")) + ". A reader must not take this batch as qualifying.</div>";
    }

    // reconciliation
    if (v.recon && v.recon.length) {
      h += "<h3 class='sub'>Quantity reconciliation</h3>";
      v.recon.forEach(function (f) { h += "<div class='notice " + (f.level === "warn" ? "warn" : "info") + "'>" + esc(f.message) + "</div>"; });
    }
    // look-alikes
    if (v.lookAlikes && v.lookAlikes.length) {
      h += "<h3 class='sub'>Look-alike names</h3>";
      v.lookAlikes.forEach(function (m) { h += "<div class='notice info'>" + esc(m) + "</div>"; });
    }

    // the chain
    h += "<h3 class='sub'>The chain, in the order it happened</h3>";
    if (!v.hops.length) {
      h += "<p class='empty'>No hops recorded yet.</p>";
    } else {
      h += "<div class='chain'>";
      v.hops.forEach(function (hop) { h += renderStep(hop); });
      h += "</div>";
      h += "<p class='hint'>Superseded entries and the corrections that replaced them are in the Audit log.</p>";
    }
    return h;
  }

  function renderStep(hop) {
    var isCorrection = hop.kind === "correct";
    var s = "<div class='step" + (isCorrection ? " correction" : "") + "'>";
    s += "<div class='head'><span class='stage'>" + esc(hop.stageLabel) + "</span>" +
      "<span class='seq'>entry " + hop.seq + (isCorrection ? " (correction)" : "") + "</span>" +
      "<span class='when'>" + esc(hop.eventDate || "no date") + "</span></div>";
    s += "<dl>";
    s += field("Place", hop.placeText || "—");
    s += field("In the Philippines", hop.place.inPhilippines ? "yes" : "not marked");
    if (hop.actor) s += field("Hands", hop.actor + (hop.actorRole ? " (" + hop.actorRole + ")" : ""));
    s += field("Quantity in", qtyText(hop.qtyIn));
    s += field("Quantity out", qtyText(hop.qtyOut));
    s += "</dl>";
    if (hop.notes) s += "<p class='tagline'>" + esc(hop.notes) + "</p>";
    if (isCorrection && hop.reason) s += "<p class='correctnote'>Corrects entry " + hop.corrects + ": " + esc(hop.reason) + "</p>";
    s += "</div>";
    return s;
  }

  function field(label, value) {
    return "<div><dt>" + esc(label) + "</dt><dd>" + esc(value) + "</dd></div>";
  }
  function qtyText(q) {
    if (!q || !q.base) return "not recorded";
    return q.amount + " " + q.base;
  }

  // ---------- audit log ----------

  $("audit-batch").addEventListener("change", refreshAudit);
  function refreshAudit() {
    var id = $("audit-batch").value;
    var host = $("audit-body");
    if (!id) { host.innerHTML = "<p class='empty'>Choose a batch.</p>"; return; }
    api("GET", "api/batch?id=" + encodeURIComponent(id)).then(function (v) {
      var hist = v.history || [];
      if (!hist.length) { host.innerHTML = "<p class='empty'>No entries yet.</p>"; return; }
      var h = "";
      hist.forEach(function (e) {
        var kindClass = e.kind === "correct" ? "correct" : (e.kind === "seal" ? "seal" : "");
        h += "<div class='logrow'>";
        h += "<div class='top'><span class='kind " + kindClass + "'>" + esc(e.kind) + " " + e.seq + "</span>" +
          "<span>" + esc(e.stageLabel) + "</span>" +
          "<span>" + esc(e.eventDate || "") + "</span>" +
          (e.superseded ? "<span class='kind'>superseded by " + e.supersededBy + "</span>" : "") +
          "</div>";
        var detail = (e.placeText || "no place") + (e.actor ? " · " + e.actor : "");
        if (e.kind === "correct") detail += " · corrects " + e.corrects + (e.reason ? " (" + e.reason + ")" : "");
        h += "<p class='detail'>" + esc(detail) + "</p></div>";
      });
      host.innerHTML = h;
    }).catch(function (err) { host.innerHTML = "<p class='notice warn'>" + esc(err.message) + "</p>"; });
  }

  $("verify-run").addEventListener("click", function () {
    api("GET", "api/verify").then(function (rep) {
      var host = $("verify-result");
      if (rep.ok) host.innerHTML = "<div class='notice good'>The whole record verifies: " + rep.entries + " entries, chain intact.</div>";
      else host.innerHTML = "<div class='notice warn'>RECORD BROKEN at entry " + rep.breakAt + ": " + esc(rep.reason) + "</div>";
    }).catch(function (err) { flash(err.message, "bad"); });
  });

  // ---------- org ----------

  $("org-save").addEventListener("click", function () {
    api("PUT", "api/org", { org: $("org-name").value }).then(function () {
      flash("Saved.", "ok");
      return loadState();
    }).catch(function (err) { flash(err.message, "bad"); });
  });

  // ---------- go ----------

  loadState().catch(function (err) { flash("Could not load: " + err.message, "bad"); });
})();
