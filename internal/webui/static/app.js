// Page logic of the local web interface. All texts from the server are set as
// text, never as HTML.
"use strict";

const $ = (id) => document.getElementById(id);
let state = {};
let songs = {}; // song name -> file chosen by the user
let shownEvent = 0; // service whose result is shown
let setupTemplate = "";

// The key is valid until the program ends. It belongs to this address and
// port, other local servers do not see it.
const KEY = "key";

async function request(path, options) {
  try {
    return await fetch(path, { ...options, headers: { "X-Slides-Key": localStorage.getItem(KEY) || "" } });
  } catch {
    throw new Error("Das Programm antwortet nicht. Läuft churchtools-slides noch? Sonst neu starten.");
  }
}

// openAccess exchanges the token of the link (after #) for the key.
async function openAccess() {
  const token = location.hash.slice(1);
  if (!token) return;
  history.replaceState(null, "", "/");
  const response = await request("/zugang", { method: "POST", body: token });
  if (response.ok) localStorage.setItem(KEY, await response.text());
  else if (!localStorage.getItem(KEY)) throw new Error(await response.text());
}

async function download(name) {
  const response = await request("/foliensatz/" + encodeURIComponent(name));
  if (!response.ok) throw new Error(await response.text());
  const link = document.createElement("a");
  link.href = URL.createObjectURL(await response.blob());
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 60000);
}

async function api(action, body = {}) {
  const response = await request("/api/" + action, { method: "POST", body: JSON.stringify(body) });
  const text = await response.text();
  if (response.status === 403) throw Object.assign(new Error(text.trim()), { noAccess: true });
  let data;
  try {
    data = JSON.parse(text);
  } catch {
    throw new Error(text.trim() || "Unerwartete Antwort des Programms");
  }
  if (!response.ok) throw new Error(data.error || "Unbekannter Fehler");
  return data;
}

function show(id, visible) {
  $(id).hidden = !visible;
}

function setText(id, text) {
  $(id).textContent = text || "";
  return Boolean(text);
}

function message(text, kind = "success") {
  $("message").className = "message " + kind;
  show("message", setText("message", text));
  if (text) $("message").scrollIntoView({ block: "nearest" });
}

// run executes a task with all buttons locked and shows its error.
async function run(note, task) {
  const controls = [...document.querySelectorAll("main button, main select, main input, #campus")].filter((c) => !c.disabled);
  const focused = document.activeElement;
  controls.forEach((c) => { c.disabled = true; });
  message(note, "busy");
  let done = "";
  try {
    done = await task();
    message(done);
  } catch (error) {
    message(error.message, "error");
  } finally {
    controls.forEach((c) => { c.disabled = false; });
    if (document.activeElement === document.body && focused?.isConnected) focused.focus();
  }
}

function fillSelect(select, options, value) {
  select.replaceChildren(...options.map((o) => new Option(o.name, o.id)));
  if (options.some((o) => String(o.id) === String(value))) select.value = value;
}

async function load(campusId = state.campusId) {
  state = await api("state", { campusId: campusId || 0, from: $("from").value });
  render();
}

function render() {
  const campuses = state.campuses || [];
  const ready = state.loggedIn && state.campusId && !state.needsSetup && !state.campusError;
  show("loginCard", !state.loggedIn);
  show("loginCancel", false);
  show("campusBox", campuses.length > 1);
  fillSelect($("campus"), state.campusId ? campuses : [{ id: 0, name: "Bitte wählen" }, ...campuses], state.campusId);
  show("setupCard", Boolean(state.needsSetup));
  show("jobCard", ready);
  show("pathCard", ready);
  show("rulesCard", ready);
  show("deckCard", ready);
  show("programCard", Boolean(state.loggedIn));

  const form = $("loginForm");
  form.instance.value = state.instance || "";
  form.mainUrl.value = state.mainUrl || "";
  $("port").value = state.savedPort;
  setText("instance", state.instance);
  setText("workDir", state.workDir);
  setText("version", state.version);
  if (state.needsSetup) {
    $("setupForm").group.value = state.group;
    setupTemplate = state.template;
    setText("setupTemplate", setupTemplate || "Noch keine ausgewählt");
  }
  if (!ready) return;

  const services = state.services || [];
  const selected = $("service").value;
  fillSelect($("service"), services, selected);
  show("servicesError", setText("servicesError", state.servicesError));
  show("noServices", !services.length && !state.servicesError);
  setText("noServices", "In den nächsten " + state.servicesDays + " Tagen gibt es keinen Gottesdienst dieser Gemeinde.");
  setText("template", state.template);
  show("templateError", setText("templateError", state.templateError));
  show("templatePrivate", state.templatePrivate);
  show("trustBox", Boolean(state.trustHost));
  setText("trustHost", state.trustHost);
  setText("outputDir", state.outputDir || "Keiner");
  show("clearOutput", Boolean(state.outputDir));
  setText("deckHint", "Ablage: " + state.decksDir + ". Foliensätze werden " + state.keepMonths + " Monate aufbewahrt.");
  const decks = state.decks || [];
  $("decks").replaceChildren(...decks.map((deck) => {
    const button = document.createElement("button");
    button.textContent = "Herunterladen";
    button.setAttribute("aria-label", deck.name + " herunterladen");
    button.addEventListener("click", () => run("Wird heruntergeladen …", async () => { await download(deck.name); return ""; }));
    const li = item(deck.name, "bis " + deck.keep);
    li.append(button);
    return li;
  }));
  if (!decks.length) $("decks").replaceChildren(item("Noch keine Foliensätze gespeichert."));
  if (Number($("service").value) !== shownEvent) clearResult();
}

function item(...parts) {
  const li = document.createElement("li");
  for (const part of parts) {
    const span = document.createElement("span");
    span.append(part);
    li.append(span);
  }
  return li;
}

function clearResult() {
  shownEvent = 0;
  songs = {};
  show("result", false);
}

function jobInput() {
  const eventId = Number($("service").value);
  if (!eventId) throw new Error("Bitte zuerst einen Gottesdienst auswählen.");
  return {
    campusId: state.campusId, from: $("from").value, eventId, songs,
    day: shownEvent === eventId ? $("day").value : "",
  };
}

function renderResult(job, eventId) {
  shownEvent = eventId;
  show("result", true);
  show("saved", Boolean(job.path));
  if (job.path) {
    const places = [job.copied, job.path].filter(Boolean);
    $("saved").textContent = job.slides + " Folien gespeichert:" + places.map((p) => String.fromCharCode(10) + p).join("");
  }
  const warnings = job.warnings || [];
  show("warningBox", warnings.length > 0);
  $("warnings").replaceChildren(...warnings.map((w) => item(w)));
  const days = job.days || [];
  show("dayBox", days.length > 1);
  fillSelect($("day"), days.map((d) => ({ id: d, name: d })), job.day);
  const unique = [...new Map((job.songs || []).map((s) => [s.name, s])).values()];
  show("songBox", unique.length > 0);
  $("songs").replaceChildren(...unique.map((song) => {
    const button = document.createElement("button");
    button.textContent = song.path ? "Andere Datei …" : "Liedfolien auswählen …";
    button.addEventListener("click", () => chooseSong(song));
    const li = item((song.name || "(ohne Namen)") + ": " + (song.path || "keine Liedfolien"));
    li.append(button);
    return li;
  }));
  $("steps").replaceChildren(...(job.steps || []).map((step) => {
    const li = document.createElement("li");
    const source = document.createElement("small");
    source.textContent = step.source;
    li.append(source, step.text);
    return li;
  }));
}

const preview = () => run("Ablauf wird gelesen …", async () => {
  const input = jobInput();
  renderResult(await api("preview", input), input.eventId);
  return "";
});

async function chooseSong(song) {
  const path = await pick("song", "Liedfolien für „" + song.name + "“", song.path || state.songsDir);
  if (!path) return;
  const before = songs[song.name];
  songs[song.name] = path;
  await preview();
  if ($("message").classList.contains("error")) songs[song.name] = before || "";
}

// --- Path chooser -------------------------------------------------------

let pickerKind = "";
let pickerDir = "";
let pickerDone = () => {};

// pick resolves to the chosen path or "".
function pick(kind, title, start) {
  pickerKind = kind;
  setText("pickerTitle", title);
  show("pickerUse", kind === "dir");
  $("picker").showModal();
  // A start path that no longer exists must not block the dialog.
  browse(start || "").then((ok) => { if (!ok) browse("", true); });
  return new Promise((resolve) => { pickerDone = resolve; });
}

function closePicker(path) {
  pickerDone(path);
  pickerDone = () => {};
  $("picker").close();
}

async function browse(path, keepError = false) {
  let list;
  try {
    list = await api("browse", { path, kind: pickerKind });
  } catch (error) {
    show("pickerError", setText("pickerError", error.message));
    return false;
  }
  if (!keepError) show("pickerError", false);
  pickerDir = list.path;
  $("pickerPath").value = list.path;
  $("pickerUse").disabled = !list.path;
  const rows = [];
  const add = (name, className, action) => {
    const li = document.createElement("li");
    const button = document.createElement("button");
    button.type = "button";
    button.className = className;
    button.textContent = name;
    button.addEventListener("click", action);
    li.append(button);
    rows.push(li);
  };
  if (list.path) add(".. (eine Ebene höher)", "dir", () => browse(list.parent));
  for (const entry of list.entries) {
    if (entry.dir) add(list.path ? entry.name + "/" : entry.name, "dir", () => browse(entry.path));
    else add(entry.name, "file", () => closePicker(entry.path));
  }
  if (list.path && pickerKind !== "dir" && !list.entries.some((e) => !e.dir)) {
    const li = document.createElement("li");
    const hint = document.createElement("p");
    hint.className = "hint";
    hint.textContent = "Keine passende PowerPoint-Datei in diesem Ordner.";
    li.append(hint);
    rows.push(li);
  }
  $("pickerList").replaceChildren(...rows);
  $("pickerList").scrollTop = 0;
  $("pickerList").querySelector("button")?.focus();
  return true;
}

$("pickerForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const typed = $("pickerPath").value.trim().replaceAll('"', "");
  const isFile = /[.](potx|pptx)$/i.test(typed);
  if (pickerKind !== "dir" && isFile) closePicker(typed);
  else await browse(typed);
});
$("pickerUse").addEventListener("click", () => closePicker(pickerDir));
$("pickerCancel").addEventListener("click", () => closePicker(""));
$("picker").addEventListener("cancel", () => { pickerDone(""); pickerDone = () => {}; });

// --- Events -------------------------------------------------------------

$("campus").addEventListener("change", () => {
  if (!leaveRules()) {
    $("campus").value = state.campusId;
    return;
  }
  run("Gemeinde wird geladen …", async () => {
    clearResult();
    await load(Number($("campus").value));
    if (state.campusError) throw new Error(state.campusError);
    return "";
  });
});
$("service").addEventListener("change", clearResult);
$("from").addEventListener("change", () => run("Termine werden geladen …", async () => { await load(); return ""; }));
$("day").addEventListener("change", preview);
$("preview").addEventListener("click", preview);
$("create").addEventListener("click", () => run("Foliensatz wird erstellt …", async () => {
  const input = jobInput();
  renderResult(await api("create", input), input.eventId);
  await load();
  $("result").focus();
  return "";
}));

$("chooseTemplate").addEventListener("click", async () => {
  const path = await pick("template", "PowerPoint-Vorlage auswählen", state.template);
  if (path) run("Vorlage wird geprüft …", async () => {
    await api("template", { campusId: state.campusId, path });
    await load();
    return "Vorlage gespeichert.";
  });
});
$("trust").addEventListener("click", () => run("Vorlage wird geprüft …", async () => {
  await api("trust", { campusId: state.campusId, host: state.trustHost });
  await load();
  return "";
}));
$("chooseOutput").addEventListener("click", async () => {
  const path = await pick("dir", "Zielordner auswählen", state.outputDir);
  if (path) saveOutput(path, "Zielordner gespeichert.");
});
$("clearOutput").addEventListener("click", () => saveOutput("", "Neue Foliensätze werden nur noch in der Ablage der Gemeinde gespeichert."));

function saveOutput(path, done) {
  run("Zielordner wird geprüft …", async () => {
    await api("output", { campusId: state.campusId, path });
    await load();
    return done;
  });
}

$("setupChoose").addEventListener("click", async () => {
  const path = await pick("template", "PowerPoint-Vorlage auswählen", setupTemplate || state.workDir);
  if (path) {
    setupTemplate = path;
    setText("setupTemplate", path);
  }
});
$("setupForm").addEventListener("submit", (event) => {
  event.preventDefault();
  const group = event.target.group.value;
  run("Gemeinde wird eingerichtet …", async () => {
    await api("setup", { campusId: state.campusId, group, template: setupTemplate });
    await load();
    return "Gemeinde eingerichtet.";
  });
});

$("portForm").addEventListener("submit", (event) => {
  event.preventDefault();
  const port = Number($("port").value);
  run("Port wird gespeichert …", async () => {
    await api("port", { port });
    state.savedPort = port;
    return "Gespeichert. Der Port " + port + " gilt ab dem nächsten Programmstart.";
  });
});

$("changeLogin").addEventListener("click", () => {
  show("loginCard", true);
  show("loginCancel", true);
  $("loginForm").instance.focus();
});
$("loginCancel").addEventListener("click", () => show("loginCard", false));
$("loginForm").addEventListener("change", () => {
  const token = $("loginForm").method.value === "token";
  show("tokenFields", token);
  show("passwordFields", !token);
});
$("loginForm").addEventListener("submit", (event) => {
  event.preventDefault();
  const form = event.target;
  const input = { instance: form.instance.value, mainUrl: form.mainUrl.value };
  if (form.method.value === "token") input.token = form.token.value;
  else Object.assign(input, { username: form.username.value, password: form.password.value });
  run("Anmeldung wird geprüft …", async () => {
    const result = await api("login", input);
    if (result.suggestMain) {
      form.mainUrl.value = result.suggestMain;
      throw new Error("Diese Instanz nutzt für die Anmeldung die Zentralinstanz " + result.suggestMain + ". Wenn das stimmt, bitte erneut „Anmelden“ klicken.");
    }
    form.token.value = form.password.value = "";
    clearResult();
    await load(0);
    return "Anmeldung gespeichert.";
  });
});

run("Wird geladen …", async () => {
  await openAccess();
  try {
    await load(0);
  } catch (error) {
    if (error.noAccess) throw error;
    // E.g. an expired token: the login can be corrected here.
    show("loginCard", true);
    throw error;
  }
  if (state.campusError) throw new Error(state.campusError);
  return "";
});
