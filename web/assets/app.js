/* Legal Metrology Verification & Stamping Tracker — the local interface.
 *
 * Every rule lives in the Go package behind /api: the reverification intervals,
 * the due-date arithmetic and the reminder tiers. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy of
 * any rule to drift out of step with the one that is tested.
 *
 * Everything is built with createElement and textContent, never innerHTML: a
 * client name or a serial is whatever the owner typed, and it goes into the page
 * as text and never as markup. */
(function () {
  "use strict";

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (key) {
      var value = params[key];
      if (value === undefined || value === null || value === "") return;
      parts.push(encodeURIComponent(key) + "=" + encodeURIComponent(value));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  var state = null;

  function currentClient() {
    var select = byId("client");
    return select ? select.value : "";
  }
  function asOf() { return byId("asof").value || undefined; }
  function scope(extra) {
    var params = { client: currentClient(), asOf: asOf() };
    if (extra) Object.keys(extra).forEach(function (k) { params[k] = extra[k]; });
    return params;
  }

  function typeLabel(code) {
    if (state) for (var i = 0; i < state.types.length; i++) if (state.types[i].code === code) return state.types[i].label;
    return code;
  }
  function typeFor(code) {
    if (state) for (var i = 0; i < state.types.length; i++) if (state.types[i].code === code) return state.types[i];
    return null;
  }
  function verifierLabel(code) {
    if (!code) return "not recorded";
    if (state) for (var i = 0; i < state.verifiers.length; i++) if (state.verifiers[i].code === code) return state.verifiers[i].label;
    return code;
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));
  function show(name) {
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
  }
  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- verdict ---------- */

  function basisBadge(basis) {
    var label = basis === "settled" ? "set by the rule" : basis === "unsettled" ? "reading — confirm" : "you set this";
    return el("span", "basis " + basis, label);
  }

  function drawVerdict(v) {
    var host = byId("verdict");
    clear(host);
    var tone = v.total === 0 ? "unknown" : v.lapsed > 0 ? "no" : v.noDate > 0 ? "unknown" : "yes";
    var box = el("div", "verdict " + tone);
    box.appendChild(el("p", "k", "As of " + v.asOf));
    box.appendChild(el("p", "v", v.headline));
    if (v.dueSoon > 0) {
      box.appendChild(el("p", "who", v.dueSoon + " more " + (v.dueSoon === 1 ? "instrument is" : "instruments are") + " inside a reminder tier — see the worklist below."));
    }
    if (v.items && v.items.length) {
      var list = el("ul", "reasons");
      v.items.forEach(function (item) {
        var li = el("li");
        li.appendChild(el("span", "what", item.label));
        li.appendChild(document.createTextNode(" — " + item.says));
        li.appendChild(el("span", "where", "Client: " + item.client));
        list.appendChild(li);
      });
      box.appendChild(list);
    }
    host.appendChild(box);
  }

  /* ---------- counts ---------- */

  function drawCounts(counts) {
    var host = byId("board-counts");
    clear(host);
    [
      ["Overdue", counts.overdue, "red"],
      ["Reverify", counts.reverify, "red"],
      ["Final", counts.urgent, "red"],
      ["Second", counts.warn, "amber"],
      ["First", counts.notice, "amber"],
      ["No date", counts.noDate, "amber"],
      ["In order", counts.ok, "green"]
    ].forEach(function (row) {
      var card = el("div", "c " + row[2]);
      card.appendChild(el("div", "n", row[1]));
      card.appendChild(el("div", "l", row[0]));
      host.appendChild(card);
    });
  }

  /* ---------- board ---------- */

  function drawBoard(board) {
    drawCounts(board.counts);
    var body = byId("board-table").querySelector("tbody");
    clear(body);
    byId("board-empty").hidden = board.rows.length > 0;

    board.rows.forEach(function (row) {
      var inst = row.instrument;
      var tr = el("tr", (row.status.level === "overdue" || row.status.level === "reverify") ? "gone" : null);

      tr.appendChild(el("td")).appendChild(el("span", "chip " + row.status.colour, row.status.label));

      tr.appendChild(el("td", null, inst.client || "—"));

      var name = el("td");
      name.appendChild(el("strong", null, typeLabel(inst.type)));
      if (inst.serial) name.appendChild(el("span", "sub2", "serial " + inst.serial));
      if (inst.capacity && inst.capacity.value) name.appendChild(el("span", "sub2", "capacity " + inst.capacity.value + " " + inst.capacity.unit));
      if (inst.make) name.appendChild(el("span", "sub2", inst.make));
      tr.appendChild(name);

      tr.appendChild(el("td", "mono", inst.lastVerifiedOn || "not recorded"));

      var dueCell = el("td", "mono", row.dueOn || "—");
      if (row.provisional) dueCell.appendChild(el("span", "prov", "interval not settled"));
      tr.appendChild(dueCell);

      var days = el("td", "num");
      days.textContent = row.status.hasDue ? String(row.status.daysLeft) : "—";
      tr.appendChild(days);

      var interval = el("td");
      interval.appendChild(document.createTextNode(row.intervalMonths ? row.intervalMonths + " mo " : "— "));
      interval.appendChild(basisBadge(row.intervalBasis));
      tr.appendChild(interval);

      tr.appendChild(el("td", "auth", verifierLabel(inst.verifier)));

      var acts = el("td", "acts");
      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { loadIntoForm(inst); });
      acts.appendChild(edit);
      var remove = el("button", "danger", "Remove");
      remove.type = "button";
      remove.addEventListener("click", function () { removeInstrument(inst); });
      acts.appendChild(remove);
      tr.appendChild(acts);

      // Phone layout stacks each row and shows its column heading beside the
      // value (brief trap 19); the actions cell is left unlabelled.
      ["Status", "Client", "Instrument", "Last verified", "Due", "Days", "Interval", "Verified by"].forEach(function (lbl, i) {
        if (tr.children[i]) tr.children[i].setAttribute("data-label", lbl);
      });
      body.appendChild(tr);
    });
  }

  function loadVerdict() { return api("GET", "api/verdict" + query(scope())).then(drawVerdict); }
  function loadBoard() {
    var q = query(scope());
    byId("export-link").setAttribute("href", "api/register.csv");
    return api("GET", "api/board" + q).then(drawBoard);
  }

  function removeInstrument(inst) {
    api("DELETE", "api/instrument" + query({ id: inst.id }))
      .then(function () { flash("Removed " + typeLabel(inst.type) + (inst.serial ? " " + inst.serial : "") + ".", "ok"); return refresh(); })
      .catch(fail);
  }

  /* ---------- clients ---------- */

  function drawClients(clients) {
    var host = byId("clients-body");
    clear(host);
    if (!clients.length) {
      host.appendChild(el("p", "empty", "No clients yet. Add an instrument and its client under “Add or edit an instrument”."));
      return;
    }
    var grid = el("div", "clientgrid");
    clients.forEach(function (c) {
      var card = el("div", "clientcard");
      card.appendChild(el("h3", null, c.name));
      var tally = el("div", "tally");
      tally.appendChild(el("span", null, c.counts.total + " total"));
      if (c.counts.overdue + c.counts.reverify > 0) tally.appendChild(el("span", "bad", (c.counts.overdue + c.counts.reverify) + " overdue"));
      if (c.counts.urgent + c.counts.warn + c.counts.notice > 0) tally.appendChild(el("span", "warn", (c.counts.urgent + c.counts.warn + c.counts.notice) + " due soon"));
      if (c.counts.noDate > 0) tally.appendChild(el("span", "warn", c.counts.noDate + " no date"));
      card.appendChild(tally);
      if (c.aliases && c.aliases.length) {
        card.appendChild(el("p", "alias", "Also spelled: " + c.aliases.join(", ") + " — fix the typo so it is one client."));
      }
      var btn = el("button", null, "Show in the worklist");
      btn.type = "button";
      btn.addEventListener("click", function () {
        byId("client").value = c.name;
        show("worklist");
        Promise.all([loadVerdict(), loadBoard()]).catch(fail);
      });
      card.appendChild(btn);
      grid.appendChild(card);
    });
    host.appendChild(grid);
  }

  /* ---------- the instrument form ---------- */

  function showTypeNote() {
    var t = typeFor(byId("i-type").value);
    var note = byId("type-note");
    if (!t) { note.textContent = ""; note.className = "note"; return; }
    note.textContent = "Default interval " + t.months + " months — " + t.note;
    note.className = t.basis === "unsettled" ? "note unsettled" : "note";
  }

  function loadIntoForm(inst) {
    byId("i-id").value = inst.id || "";
    byId("i-client").value = inst.client || "";
    byId("i-type").value = inst.type || "weighbridge";
    byId("i-make").value = inst.make || "";
    byId("i-serial").value = inst.serial || "";
    byId("i-cap-value").value = inst.capacity ? (inst.capacity.value || "") : "";
    byId("i-cap-unit").value = inst.capacity ? (inst.capacity.unit || "") : "";
    byId("i-class").value = inst.accuracyClass || "";
    byId("i-state").value = inst.state || "";
    byId("i-location").value = inst.location || "";
    byId("i-lastverified").value = inst.lastVerifiedOn || "";
    byId("i-cert").value = inst.certNumber || "";
    byId("i-verifier").value = inst.verifier || "";
    byId("i-verifiername").value = inst.verifierName || "";
    byId("i-interval").value = inst.intervalMonths || 0;
    byId("i-due").value = inst.dueOverride || "";
    byId("i-reverify").checked = !!inst.reverifyNow;
    byId("i-reverifyreason").value = inst.reverifyReason || "";
    byId("i-docref").value = inst.docRef || "";
    byId("i-notes").value = inst.notes || "";
    showTypeNote();
    byId("suggest-note").textContent = "";
    show("instrument");
    window.scrollTo(0, 0);
  }

  byId("i-type").addEventListener("change", function () {
    showTypeNote();
    // A due date worked out for the old type no longer applies to the new one.
    byId("suggest-note").textContent = "";
  });
  byId("i-lastverified").addEventListener("change", function () { byId("suggest-note").textContent = ""; });

  byId("i-suggest").addEventListener("click", function () {
    var typeCode = byId("i-type").value;
    var lastVerified = byId("i-lastverified").value;
    if (!lastVerified) { flash("Enter the last verification date first.", "bad"); return; }
    api("GET", "api/suggest-due" + query({ type: typeCode, interval: byId("i-interval").value, lastVerified: lastVerified }))
      .then(function (a) {
        var note = byId("suggest-note");
        // Deliberately does NOT fill the certificate-due-date field: the
        // worked-out date is this tool's own, and writing it into the override
        // would hide that — and, for an unsettled type, wrongly clear the
        // "not settled" mark. The board already shows this derived date; the
        // override is only for a date actually printed on a certificate.
        if (!a.found) { note.className = "note"; note.textContent = a.note; return; }
        if (a.provisional) {
          note.className = "note unsettled";
          note.textContent = "Based on the interval, the next verification falls due " + a.suggested + " — but this instrument type is not named in the rule, so that is this tool's reading, shown on the board as “interval not settled”. Confirm it, or enter the date printed on the certificate below to use that instead.";
        } else {
          note.className = "note";
          note.textContent = "Based on the interval, the next verification falls due " + a.suggested + ". It shows on the worklist automatically. If the certificate states a different next-verification date, enter it below to use that instead.";
        }
        flash("");
      })
      .catch(fail);
  });

  byId("instrument-form").addEventListener("submit", function (event) {
    event.preventDefault();
    var instrument = {
      id: byId("i-id").value || "",
      client: byId("i-client").value,
      type: byId("i-type").value,
      make: byId("i-make").value,
      serial: byId("i-serial").value,
      capacity: { value: byId("i-cap-value").value.trim(), unit: byId("i-cap-unit").value },
      accuracyClass: byId("i-class").value,
      state: byId("i-state").value,
      location: byId("i-location").value,
      lastVerifiedOn: byId("i-lastverified").value,
      certNumber: byId("i-cert").value,
      verifier: byId("i-verifier").value,
      verifierName: byId("i-verifiername").value,
      intervalMonths: Number(byId("i-interval").value) || 0,
      dueOverride: byId("i-due").value,
      reverifyNow: byId("i-reverify").checked,
      reverifyReason: byId("i-reverifyreason").value,
      docRef: byId("i-docref").value,
      notes: byId("i-notes").value
    };
    api("PUT", "api/instrument", instrument)
      .then(function (saved) {
        flash("Saved " + typeLabel(saved.type) + (saved.serial ? " " + saved.serial : "") + " for " + saved.client + ".", "ok");
        byId("instrument-form").reset();
        byId("i-id").value = "";
        showTypeNote();
        return refresh();
      })
      .catch(fail);
  });

  byId("instrument-form").addEventListener("reset", function () {
    byId("i-id").value = "";
    window.setTimeout(function () { showTypeNote(); byId("suggest-note").textContent = ""; }, 0);
  });

  /* ---------- settings ---------- */

  function drawSettings() {
    byId("b-name").value = state.business.name || "";
    byId("b-state").value = state.business.state || "";
    byId("t-notice").value = state.tiers.noticeDays;
    byId("t-warn").value = state.tiers.warnDays;
    byId("t-urgent").value = state.tiers.urgentDays;
    byId("data-file").textContent = state.dataFile;
    byId("data-file").setAttribute("title", state.dataFile);
    byId("data-file-full").textContent = state.dataFile;
    drawIntervals();
  }

  function drawIntervals() {
    var body = byId("intervals-table").querySelector("tbody");
    clear(body);
    state.types.forEach(function (t) {
      var tr = el("tr");
      tr.appendChild(el("td", null, t.label));
      tr.appendChild(el("td", "num", t.months));
      tr.appendChild(el("td")).appendChild(basisBadge(t.basis));
      var src = el("td", "auth");
      src.appendChild(el("span", null, t.source || "—"));
      tr.appendChild(src);
      ["Instrument type", "Months", "Basis", "Source"].forEach(function (lbl, i) {
        if (tr.children[i]) tr.children[i].setAttribute("data-label", lbl);
      });
      body.appendChild(tr);
    });
  }

  function saveSettings(payload) {
    return api("PUT", "api/settings", payload)
      .then(function (fresh) { state = fresh; drawSettings(); flash("Settings saved.", "ok"); return refresh(); })
      .catch(fail);
  }

  byId("settings-save").addEventListener("click", function () {
    saveSettings({
      business: { name: byId("b-name").value, state: byId("b-state").value, note: state.business.note || "" },
      tiers: {
        noticeDays: Number(byId("t-notice").value) || 0,
        warnDays: Number(byId("t-warn").value) || 0,
        urgentDays: Number(byId("t-urgent").value) || 0
      }
    });
  });
  byId("settings-reset").addEventListener("click", function () {
    var d = state.defaults.tiers;
    saveSettings({ tiers: { noticeDays: d[0], warnDays: d[1], urgentDays: d[2] } });
  });

  /* ---------- import ---------- */

  byId("import-run").addEventListener("click", function () {
    var input = byId("import-file");
    if (!input.files || !input.files.length) { flash("Choose a CSV file first.", "bad"); return; }
    var reader = new FileReader();
    reader.onload = function () {
      fetch("api/register.csv" + query({ mode: byId("import-mode").value }), {
        method: "POST", headers: { "Content-Type": "text/csv" }, body: reader.result
      })
        .then(function (response) {
          return response.json().then(function (payload) {
            if (!response.ok) throw new Error(payload.error || ("the tool returned " + response.status));
            return payload;
          });
        })
        .then(function (report) {
          var host = byId("import-report");
          clear(host);
          host.appendChild(el("p", "note", "Imported. The register now holds " + report.instruments + " instruments."));
          if (report.warnings.length) {
            var list = el("ul", "warn-list");
            report.warnings.forEach(function (wmsg) { list.appendChild(el("li", null, wmsg)); });
            host.appendChild(list);
          }
          flash("Import finished.", "ok");
          return refresh();
        })
        .catch(fail);
    };
    reader.onerror = function () { flash("That file could not be read.", "bad"); };
    reader.readAsText(input.files[0]);
  });

  /* ---------- wiring ---------- */

  function fillSelect(select, options, keep) {
    var previous = keep ? select.value : null;
    clear(select);
    options.forEach(function (option) {
      var node = document.createElement("option");
      node.value = option[0];
      node.textContent = option[1];
      select.appendChild(node);
    });
    if (previous !== null) {
      for (var i = 0; i < select.options.length; i++) {
        if (select.options[i].value === previous) { select.value = previous; return; }
      }
    }
  }

  function drawClientSelect() {
    var options = [["", "All clients"]];
    state.clients.forEach(function (c) { options.push([c.name, c.name]); });
    fillSelect(byId("client"), options, true);
  }

  function drawFormSelects() {
    fillSelect(byId("i-type"), state.types.map(function (t) { return [t.code, t.label]; }), true);
    fillSelect(byId("i-cap-unit"), [["", "— unit —"]].concat(state.units.map(function (u) { return [u, u]; })), true);
    fillSelect(byId("i-verifier"), [["", "— not recorded —"]].concat(state.verifiers.map(function (v) { return [v.code, v.label]; })), true);
  }

  function refresh(stateOnly) {
    return api("GET", "api/state").then(function (fresh) {
      state = fresh;
      drawClientSelect();
      drawFormSelects();
      drawSettings();
      drawClients(state.clients);
      showTypeNote();
      if (stateOnly) return null;
      return Promise.all([loadVerdict(), loadBoard()]);
    });
  }

  byId("client").addEventListener("change", function () {
    Promise.all([loadVerdict(), loadBoard()]).catch(fail);
  });
  byId("asof").addEventListener("change", function () {
    Promise.all([loadVerdict(), loadBoard()]).catch(fail);
  });
  byId("worklist-print").addEventListener("click", function () { window.print(); });

  api("GET", "api/state")
    .then(function (fresh) {
      state = fresh;
      byId("asof").value = fresh.today;
      drawFormSelects();
      return refresh();
    })
    .catch(function (err) {
      flash("The tool could not be reached: " + (err.message || err), "bad");
    });
})();
