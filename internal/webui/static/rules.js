// Editor for the rule file. Uses the helpers of app.js.
"use strict";

const CUSTOM = "\u0000custom";
let editor = null; // answer of the "rules" action, null = closed
let savedRows = ""; // to notice unsaved changes

const changed = () => editor !== null && JSON.stringify(editor.rows) !== savedRows;

// leaveRules closes the editor; false when the user keeps unsaved changes.
function leaveRules() {
  if (changed() && !confirm("Die Änderungen an den Regeln sind nicht gespeichert. Verwerfen?")) return false;
  editor = null;
  show("ruleEditor", false);
  show("openRules", true);
  return true;
}

async function loadRules() {
  editor = await api("rules", { campusId: state.campusId });
  for (const key of ["rows", "recent", "common", "templates", "contents"]) editor[key] = editor[key] || [];
  savedRows = JSON.stringify(editor.rows);
  show("ruleEditor", true);
  show("openRules", false);
  show("ruleError", false);
  show("ruleNote", setText("ruleNote", editor.note));
  setText("ruleFile", "Datei: " + editor.file + ". Beim Speichern bleibt die vorige Fassung als .bak erhalten.");
  renderRules();
}

const isOutside = (position) => ["VOR", "NACH"].includes(position.trim().toUpperCase());

function option(value, text, disabled = false) {
  const o = new Option(text, value);
  o.disabled = disabled;
  return o;
}

function optionGroup(label, options) {
  const group = document.createElement("optgroup");
  group.label = label;
  group.append(...options);
  return group;
}

function labelled(text, ...controls) {
  const box = document.createElement("div");
  const label = document.createElement("label");
  label.append(text, controls[0]);
  box.append(label, ...controls.slice(1));
  return box;
}

function positionControl(row) {
  const select = document.createElement("select");
  const lower = new Set();
  const names = (list) => list.filter((name) => !lower.has(name.toLowerCase()) && lower.add(name.toLowerCase())).map((name) => option(name, name));
  select.append(option("", "Bitte wählen"));
  select.append(optionGroup("Außerhalb des Ablaufs", [option("VOR", "VOR – vor dem ersten Ablaufpunkt"), option("NACH", "NACH – nach dem letzten Ablaufpunkt")]));
  if (editor.recent.length) select.append(optionGroup("Aus euren Abläufen", names(editor.recent)));
  select.append(optionGroup("Übliche Ablaufpositionen", names(editor.common)));
  select.append(optionGroup("Muster", [
    option("*lied", "*lied – jedes Wort, das auf „lied“ endet"),
    option("*lesung", "*lesung – jedes Wort, das auf „lesung“ endet"),
  ]));
  select.append(option(CUSTOM, "Eigene Angabe …"));

  const input = document.createElement("input");
  input.value = row.position;
  input.placeholder = "Wort aus dem Titel oder Nummer";
  input.setAttribute("aria-label", "Eigene Ablaufposition");
  const known = [...select.options].find((o) => o.value.toLowerCase() === row.position.toLowerCase());
  select.value = known ? known.value : CUSTOM;
  input.hidden = Boolean(known);
  select.addEventListener("change", () => {
    input.hidden = select.value !== CUSTOM;
    if (select.value === CUSTOM) {
      input.value = row.position;
      input.focus();
      return;
    }
    const before = isOutside(row.position);
    row.position = select.value;
    if (before !== isOutside(row.position)) renderRules(row, "position");
  });
  input.addEventListener("input", () => { row.position = input.value; });
  return labelled("Ablaufposition", mark(select, "position"), input);
}

function templateControl(row) {
  const select = mark(document.createElement("select"), "template");
  select.append(option("", "Bitte wählen"));
  for (const t of editor.templates) {
    select.append(option(t.name, t.name + (t.boxes ? " (" + t.boxes + (t.boxes === 1 ? " Textfeld)" : " Textfelder)") : "")));
  }
  if (row.template && !editor.templates.some((t) => t.name === row.template)) {
    select.append(option(row.template, row.template + " – fehlt in der Vorlage"));
  }
  select.value = row.template;
  select.addEventListener("change", () => { row.template = select.value; });
  return labelled("Folientemplate", select);
}

function contentControls(row) {
  const selects = [...row.contents, ""].map((content, index) => {
    const select = mark(document.createElement("select"), "content" + index);
    const last = index === row.contents.length;
    select.append(option("", !last ? "Entfernen" : index ? "Weiterer Inhalt …" : "Bitte wählen"));
    for (const c of editor.contents) {
      select.append(option(c.name, c.name + " – " + c.description, c.needsItem && isOutside(row.position) && c.name !== content));
    }
    select.value = content;
    if (index) select.setAttribute("aria-label", "Weiterer Inhalt");
    select.addEventListener("change", () => {
      if (select.value) row.contents[index] = select.value;
      else row.contents.splice(index, 1);
      const suggested = editor.contents.find((c) => c.name === select.value)?.template;
      if (!row.template && editor.templates.some((t) => t.name === suggested)) row.template = suggested;
      renderRules(row, "content" + index);
    });
    return select;
  });
  return labelled("Inhalt", ...selects);
}

// mark names a control, so it can be focused again after rendering.
function mark(control, name) {
  control.dataset.control = name;
  return control;
}

function ruleItem(row, index) {
  const li = document.createElement("li");
  const heading = document.createElement("span");
  heading.className = "heading";
  heading.textContent = "Regel " + (index + 1);
  li.append(heading);
  if (row.error) {
    const note = document.createElement("p");
    note.className = "message error wide";
    note.textContent = "Fehlerhafte Zeile " + row.line + ": " + row.raw + String.fromCharCode(10) + row.error;
    li.append(note);
  } else {
    li.append(positionControl(row), templateControl(row), contentControls(row));
  }
  const buttons = document.createElement("div");
  buttons.className = "buttons";
  const add = (name, text, disabled, action) => {
    const button = mark(document.createElement("button"), name);
    button.type = "button";
    button.textContent = text;
    button.setAttribute("aria-label", "Regel " + (index + 1) + ": " + text);
    button.disabled = disabled;
    button.addEventListener("click", action);
    buttons.append(button);
  };
  const move = (by, name) => () => {
    editor.rows.splice(index, 1);
    editor.rows.splice(index + by, 0, row);
    renderRules(row, name);
  };
  add("up", "Nach oben", index === 0, move(-1, "up"));
  add("down", "Nach unten", index === editor.rows.length - 1, move(1, "down"));
  add("delete", "Löschen", false, () => {
    editor.rows.splice(index, 1);
    renderRules(editor.rows[Math.min(index, editor.rows.length - 1)], "delete");
  });
  li.append(buttons);
  return li;
}

// renderRules draws the list and focuses a control of one rule again.
function renderRules(row, control) {
  $("rules").replaceChildren(...editor.rows.map(ruleItem));
  if (!control) return;
  const li = $("rules").children[editor.rows.indexOf(row)];
  const wanted = li?.querySelector(`[data-control="${control}"]:not(:disabled)`) || li?.querySelector("button:not(:disabled)");
  (wanted || $("addRule")).focus();
}

$("openRules").addEventListener("click", () => run("Regeln und Abläufe werden gelesen …", async () => { await loadRules(); return ""; }));
$("closeRules").addEventListener("click", () => { if (leaveRules()) $("openRules").focus(); });
$("addRule").addEventListener("click", () => {
  const row = { line: 0, position: "", template: "", contents: [] };
  editor.rows.push(row);
  renderRules(row, "position");
});
$("saveRules").addEventListener("click", () => run("Regeln werden gespeichert …", async () => {
  show("ruleError", false);
  try {
    await api("saveRules", { campusId: state.campusId, version: editor.version, rows: editor.rows });
  } catch (error) {
    show("ruleError", setText("ruleError", error.message));
    throw error;
  }
  await loadRules();
  await load();
  return "Regeln gespeichert.";
}));
addEventListener("beforeunload", (event) => { if (changed()) event.preventDefault(); });
