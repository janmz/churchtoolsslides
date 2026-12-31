// Editor for the rule file. Uses the helpers of app.js.
"use strict";

const CUSTOM = "\u0000custom";
let editor = null; // answer of the "rules" action, null = closed
let savedRows = ""; // to notice unsaved changes
let customRender = null; // draws the rules instead of the list (debug view)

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
    option("Kollektelied", "Kollektelied – Lied mit „Kollekte“ in Bemerkung, vor dem „:“ oder in Klammern am Ende (vor allen anderen Regeln)"),
    option("*", "* – jeder übrige Ablaufpunkt (Catch-All, als letzte Regel)"),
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

// templateSelect lists the templates of the presentation template.
function templateSelect(name, value, empty, onChange) {
  const select = mark(document.createElement("select"), name);
  select.append(option("", empty));
  for (const t of editor.templates) {
    select.append(option(t.name, t.name + (t.boxes ? " (" + t.boxes + (t.boxes === 1 ? " Textfeld)" : " Textfelder)") : "")));
  }
  if (value && !editor.templates.some((t) => t.name === value)) {
    select.append(option(value, value + " – fehlt in der Vorlage"));
  }
  select.value = value;
  select.addEventListener("change", () => onChange(select.value));
  return select;
}

// contentOption finds the description of a content; "Vorziehen-Hören" is
// "Vorziehen" with its own template.
function contentOption(content) {
  return editor.contents.find((c) => c.name === content)
    || editor.contents.find((c) => c.ownTemplate && content.toLowerCase().startsWith(c.name.toLowerCase() + "-"));
}

const ownTemplate = (content) => {
  const c = contentOption(content);
  return c?.ownTemplate && content.length > c.name.length ? content.slice(c.name.length + 1) : "";
};
const aloneContent = (row) => row.contents.some((content) => contentOption(content)?.alone);
const ownTemplatesOnly = (row) => row.contents.length > 0 && row.contents.every((content) => contentOption(content)?.ownTemplate || contentOption(content)?.alone);

function templateControl(row) {
  if (aloneContent(row)) {
    const select = templateSelect("template", "", "– keine Folie –", () => {});
    select.disabled = true;
    return labelled("Folientemplate", select);
  }
  const empty = ownTemplatesOnly(row) ? "Nicht nötig" : "Bitte wählen";
  return labelled("Folientemplate", templateSelect("template", row.template, empty, (value) => { row.template = value; }));
}

function contentControls(row) {
  // "Keine Folie" stands alone: no further content.
  const list = aloneContent(row) ? row.contents : [...row.contents, ""];
  const controls = list.flatMap((content, index) => {
    const select = mark(document.createElement("select"), "content" + index);
    const last = index === row.contents.length;
    const current = contentOption(content);
    select.append(option("", !last ? "Entfernen" : index ? "Weiterer Inhalt …" : "Bitte wählen"));
    for (const c of editor.contents) {
      const impossible = (c.needsItem && isOutside(row.position)) || (c.alone && row.contents.length > (last ? 0 : 1));
      select.append(option(c.name, c.name + " – " + c.description, impossible && c !== current));
    }
    select.value = current ? current.name : content;
    if (index) select.setAttribute("aria-label", "Weiterer Inhalt");
    select.addEventListener("change", () => {
      const chosen = contentOption(select.value);
      if (select.value) row.contents[index] = select.value;
      else row.contents.splice(index, 1);
      if (chosen?.alone) {
        row.template = "";
      } else if (!row.template && !chosen?.ownTemplate && editor.templates.some((t) => t.name === chosen?.template)) {
        row.template = chosen.template;
      }
      renderRules(row, chosen?.ownTemplate ? "own" + index : "content" + index);
    });
    if (!current?.ownTemplate) return [select];
    // The template that is pulled to the front, e.g. "Hören".
    const own = templateSelect("own" + index, ownTemplate(content), "Welche Folie vorziehen?", (value) => {
      row.contents[index] = value ? current.name + "-" + value : current.name;
    });
    own.setAttribute("aria-label", "Folientemplate zum Vorziehen");
    own.title = "Diese Folie kommt vor den Ablaufpunkt, wenn es sie bisher nicht gab.";
    own.className = "own-template";
    own.options[0].textContent = "Welche Folie vorziehen? Bitte wählen";
    for (const o of [...own.options].slice(1)) o.textContent = "↳ vorziehen: " + o.textContent;
    return [select, own];
  });
  return labelled("Inhalt", ...controls);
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
  if (customRender) {
    customRender(row, control);
    return;
  }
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
$("saveRules").addEventListener("click", async () => {
  let saved = false;
  await run("Regeln werden gespeichert …", async () => {
    show("ruleError", false);
    try {
      await api("saveRules", { campusId: state.campusId, version: editor.version, rows: editor.rows });
    } catch (error) {
      show("ruleError", setText("ruleError", error.message));
      throw error;
    }
    saved = true;
    await loadRules();
    await load();
    return "Regeln gespeichert.";
  });
  // Then to the preview made with them.
  if (saved) await showPreview();
});
addEventListener("beforeunload", (event) => { if (changed()) event.preventDefault(); });
