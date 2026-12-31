// Debug view of the rules: the running plan of the chosen service with the
// rules that apply to each position, editable in place. Uses app.js and
// rules.js; only on wide screens.
"use strict";

const wideScreen = matchMedia("(min-width: 64rem)");
let debugJob = null; // service of the view (jobInput), null = closed
let debugResult = null; // answer of the "debug" action
let debugTimer = 0;
let debugDue = 0; // when the scheduled evaluation runs
let debugFocus = null; // {row, control} to focus after drawing
let debugNote = ""; // shown after the next evaluation, e.g. "saved"

// scheduleDebug evaluates the rules after delay ms; an earlier time wins.
// The view is locked at once, so no control acts on rows drawn before.
function scheduleDebug(delay) {
  const due = Date.now() + delay;
  if (debugTimer && debugDue <= due) return;
  clearTimeout(debugTimer);
  debugDue = due;
  if (delay === 0) $("debugView").inert = true;
  debugTimer = setTimeout(() => { debugTimer = 0; evaluateDebug(false); }, delay);
}

function debugStatus(text, kind) {
  $("debugStatus").className = "message " + kind;
  show("debugStatus", setText("debugStatus", text));
}

async function evaluateDebug(reload) {
  const view = $("debugView");
  if (!debugFocus) {
    const active = document.activeElement;
    const li = active?.closest?.("[data-row]");
    if (li && view.contains(li)) debugFocus = { row: editor.rows[Number(li.dataset.row)], control: active.dataset.control, place: li.dataset.place };
  }
  view.inert = true;
  debugStatus("Regeln werden ausgewertet …", "busy");
  try {
    debugResult = await api("debug", { ...debugJob, rows: editor.rows, reload });
    debugStatus(debugResult.error || debugNote, debugResult.error ? "error" : "success");
  } catch (error) {
    debugResult = null;
    debugStatus("Auswertung nicht möglich: " + error.message, "error");
  } finally {
    view.inert = false;
    debugNote = "";
  }
  drawDebug();
}

// The renderer of rules.js: changed rules are evaluated again.
function renderDebug(row, control) {
  if (row) debugFocus = { row, control };
  scheduleDebug(0);
}

function textBlock(tag, className, text) {
  const el = document.createElement(tag);
  if (className) el.className = className;
  el.textContent = text;
  return el;
}

function slideList(steps) {
  if (!steps?.length) return textBlock("p", "hint", "Keine Folie");
  const ol = document.createElement("ol");
  ol.className = "debug-slides";
  ol.append(...steps.map((s) => textBlock("li", "", s)));
  return ol;
}

// ruleList draws the rules with the given indexes; place tells where.
function ruleList(indexes, place) {
  const ol = document.createElement("ol");
  ol.className = "rule-list";
  for (const i of indexes) {
    const li = ruleItem(editor.rows[i], i);
    li.dataset.row = i;
    li.dataset.place = place;
    ol.append(li);
  }
  return ol;
}

function debugRow(left, right, className = "") {
  const a = document.createElement("div");
  a.className = "debug-item " + className;
  a.append(...left);
  const b = document.createElement("div");
  b.className = "debug-rules " + className;
  b.append(...right);
  return [a, b];
}

function newRuleButton(item) {
  if (!item.suggestion) return textBlock("p", "hint", "Keine Regel passt. Bitte eine Regel mit der Nummer oder einem Wort aus dem Titel anlegen.");
  const button = document.createElement("button");
  button.type = "button";
  button.textContent = "Neue Regel";
  button.setAttribute("aria-label", "Neue Regel für " + item.label);
  button.title = "Legt eine Regel mit der Ablaufposition „" + item.suggestion + "“ an.";
  button.addEventListener("click", () => {
    const row = { line: 0, position: item.suggestion, template: "", contents: [] };
    editor.rows.push(row);
    renderRules(row, "template");
  });
  return button;
}

function drawDebug() {
  const result = debugResult || { items: [], before: [], after: [], warnings: [] };
  const rows = editor.rows;
  const outside = (keyword) => rows.map((r, i) => i).filter((i) => !rows[i].error && rows[i].position.trim().toUpperCase() === keyword);
  const used = new Set([...outside("VOR"), ...outside("NACH")]);
  const cells = [];
  const section = (title, steps, keyword) => debugRow(
    [textBlock("strong", "", title), slideList(steps)],
    [ruleList(outside(keyword), keyword)], "outside");

  cells.push(...section("Vor dem Ablauf", result.before, "VOR"));
  (result.items || []).forEach((item, n) => {
    const indexes = (item.rows || []).filter((i) => i < rows.length);
    indexes.forEach((i) => used.add(i));
    const left = [textBlock("strong", "", item.label)];
    if (item.agenda && item.agenda !== item.label) left.push(textBlock("span", "agenda", item.agenda));
    left.push(slideList(item.steps));
    cells.push(...debugRow(left, [indexes.length ? ruleList(indexes, "item" + n) : newRuleButton(item)], item.header ? "header" : ""));
  });
  cells.push(...section("Nach dem Ablauf", result.after, "NACH"));
  $("debugGrid").replaceChildren(...cells);

  const unused = rows.map((r, i) => i).filter((i) => !used.has(i));
  show("debugUnusedNone", unused.length === 0);
  $("debugUnused").replaceChildren(...ruleList(unused, "unused").children);
  $("debugWarnings").replaceChildren(...(result.warnings || []).map((w) => textBlock("li", "", w)));
  show("debugWarningBox", (result.warnings || []).length > 0);
  restoreDebugFocus();
}

function restoreDebugFocus() {
  const wanted = debugFocus;
  debugFocus = null;
  if (!wanted) return;
  const index = editor.rows.indexOf(wanted.row);
  const items = [...$("debugView").querySelectorAll(`[data-row="${index}"]`)];
  const li = items.find((el) => el.dataset.place === wanted.place) || items[0];
  const target = li?.querySelector(`[data-control="${wanted.control}"]:not(:disabled)`) || li?.querySelector("select, button:not(:disabled)");
  if (target) {
    target.focus();
    target.scrollIntoView({ block: "nearest" });
  }
}

async function openDebug() {
  let job;
  try {
    job = jobInput();
  } catch (error) {
    message(error.message, "error");
    return;
  }
  await run("Regeln und Ablauf werden gelesen …", async () => {
    if (!editor) await loadRules();
    debugJob = job;
    const service = $("service");
    setText("debugService", service.options[service.selectedIndex]?.text || "");
    customRender = renderDebug;
    document.body.classList.add("debugging");
    await evaluateDebug(true);
    $("debugClose").focus();
    return "";
  });
}

function closeDebug() {
  if (!debugJob) return;
  clearTimeout(debugTimer);
  debugTimer = 0;
  debugJob = null;
  customRender = null;
  document.body.classList.remove("debugging");
  renderRules();
  $("openDebug").focus();
}

$("openDebug").addEventListener("click", openDebug);
$("debugClose").addEventListener("click", closeDebug);
$("debugReload").addEventListener("click", () => evaluateDebug(true));
$("debugAdd").addEventListener("click", () => {
  const row = { line: 0, position: "", template: "", contents: [] };
  editor.rows.push(row);
  renderRules(row, "position");
});
$("debugSave").addEventListener("click", async () => {
  $("debugView").inert = true;
  debugStatus("Regeln werden gespeichert …", "busy");
  try {
    await api("saveRules", { campusId: state.campusId, version: editor.version, rows: editor.rows });
  } catch (error) {
    $("debugView").inert = false;
    debugStatus(error.message, "error");
    return;
  }
  debugNote = "Regeln gespeichert.";
  try {
    await loadRules(); // draws through renderDebug
  } catch (error) {
    $("debugView").inert = false;
    debugStatus("Gespeichert, aber nicht neu gelesen: " + error.message, "error");
  }
  rulesSaved(); // the preview behind the view
});
// Changes of positions and templates do not redraw: evaluate shortly after.
$("debugView").addEventListener("change", () => { if (debugJob) scheduleDebug(300); });
addEventListener("keydown", (event) => { if (event.key === "Escape" && debugJob && !$("picker").open) closeDebug(); });
wideScreen.addEventListener("change", () => { if (!wideScreen.matches) closeDebug(); });
