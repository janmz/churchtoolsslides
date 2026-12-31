// Page logic of the local web interface. All texts from the server are set as
// text, never as HTML.
"use strict";

const $ = (id) => document.getElementById(id);
let state = {};
let songs = {}; // song name -> file chosen by the user
let lists = {}; // entry of a merged list (key) -> checked by the user
let sermon = null; // choice for the sermon slides, null = the stored one
let shownPicture = ""; // version of the picture of the sermon on the page
let shownEvent = 0; // service whose result is shown
let setupTemplate = "";
let view = "job"; // what the page shows: job, rules or settings
// phase of the work on the chosen service: idle, preview (shown), creating,
// created
let phase = "idle";
let previewStatus = ""; // "Vorschau erstellt" or "Vorschau aktualisiert"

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

// apiStream runs an action that reports its progress: onProgress gets each
// line of text, the result is returned.
async function apiStream(action, body, onProgress) {
  const response = await request("/stream/" + action, { method: "POST", body: JSON.stringify(body) });
  if (!response.ok) {
    const text = (await response.text()).trim();
    throw Object.assign(new Error(text || "Unerwartete Antwort des Programms"), { noAccess: response.status === 403 });
  }
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  for (;;) {
    let chunk;
    try {
      chunk = await reader.read();
    } catch {
      throw new Error("Die Verbindung zum Programm ist abgebrochen.");
    }
    buffer += decoder.decode(chunk.value || new Uint8Array(), { stream: !chunk.done });
    for (let end = buffer.indexOf("\n"); end >= 0; end = buffer.indexOf("\n")) {
      const line = buffer.slice(0, end).trim();
      buffer = buffer.slice(end + 1);
      if (!line) continue;
      const data = JSON.parse(line);
      if ("progress" in data) onProgress(data.progress);
      else if ("error" in data) throw new Error(data.error);
      else if ("result" in data) return data.result;
    }
    if (chunk.done) throw new Error("Das Programm hat die Antwort abgebrochen.");
  }
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");

// progress shows what is being done above the result; "" hides the line.
function progress(text) {
  show("progress", setText("progressText", text));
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

// run executes a task with all buttons locked and shows its error. With note
// null the message above stays until there is a result or an error.
async function run(note, task) {
  const controls = [...document.querySelectorAll("main button, main select, main input, main textarea, #campus")].filter((c) => !c.disabled);
  const focused = document.activeElement;
  controls.forEach((c) => { c.disabled = true; });
  document.body.classList.add("busy");
  if (note !== null) message(note, "busy");
  let done = "";
  try {
    done = await task();
    if (note !== null || done) message(done);
  } catch (error) {
    message(error.message, "error");
  } finally {
    controls.forEach((c) => { c.disabled = false; });
    document.body.classList.remove("busy");
    if (document.activeElement === document.body && focused?.isConnected) focused.focus();
  }
}

function fillSelect(select, options, value) {
  select.replaceChildren(...options.map((o) => new Option(o.name, o.id)));
  if (options.some((o) => String(o.id) === String(value))) select.value = value;
}

async function load(campusId = state.campusId) {
  state = await api("state", { campusId: campusId || 0 });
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
  show("jobCard", ready && view === "job");
  show("deckCard", ready && view === "job");
  show("rulesCard", ready && view === "rules");
  show("sourcesCard", ready && view === "settings");
  show("pathCard", ready && view === "settings");
  show("imageCard", ready && view === "settings");
  show("programCard", Boolean(state.loggedIn) && (view === "settings" || !ready));
  show("backBar", ready && view !== "job");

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

  renderServices();
  show("servicesError", setText("servicesError", state.servicesError));
  setText("template", state.template);
  show("templateError", setText("templateError", state.templateError));
  show("templatePrivate", state.templatePrivate);
  show("trustBox", Boolean(state.trustHost));
  setText("trustHost", state.trustHost);
  const sources = $("sourcesForm");
  fillGroups();
  sources.withoutConsent.checked = Boolean(state.withoutConsent);
  sources.withoutConsent.disabled = Boolean(state.birthdayGroup);
  sources.groupCalendars.value = (state.groupCalendars || []).join("\n");
  sources.newsTitle.value = state.newsTitle || "";
  sources.birthdayPostTitle.value = state.birthdayPostTitle || "";
  const image = $("imageForm");
  image.comfyUrl.value = state.comfyUrl || "";
  image.model.value = state.imageModel || "";
  image.prompt.value = state.imagePrompt || "";
  setText("songsDir", state.songsDir);
  show("resetSongsDir", !state.songsDirDefault);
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
  renderFlow();
}

// SHOWN_SERVICES is how many of the next services the page offers.
const SHOWN_SERVICES = 3;

// shownServices are the next services from today on (one that is still
// running included).
function shownServices() {
  return (state.services || []).slice(0, SHOWN_SERVICES);
}

// renderServices offers the next services; the first is preselected.
function renderServices() {
  const services = shownServices();
  fillSelect($("service"), services, $("service").value);
  show("serviceBox", services.length > 0);
  show("noServices", !services.length && !state.servicesError);
  setText("noServices", "In den nächsten " + state.servicesDays + " Tagen gibt es keinen Gottesdienst dieser Gemeinde.");
}

// currentService is the chosen service with its stored presentation.
function currentService() {
  const id = Number($("service").value);
  return shownServices().find((s) => s.id === id);
}

// renderFlow shows the state of the work and the buttons of the next steps.
function renderFlow() {
  const service = currentService();
  const previewing = phase === "preview";
  let status = "";
  if (previewing) status = previewStatus;
  else if (phase === "creating") status = "Folien werden erzeugt …";
  else if (service?.deck) status = "Folien sind erstellt!";
  show("flowStatus", setText("flowStatus", status));
  $("flowStatus").classList.toggle("done", status === "Folien sind erstellt!");
  $("preview").textContent = service?.deck || phase === "created" ? "Vorschau neu erstellen" : "Vorschau erstellen";
  show("preview", Boolean(service) && !previewing && phase !== "creating");
  show("create", Boolean(service) && previewing);
  show("openDebug", Boolean(service) && previewing);
}

// showView switches between the work on the slides, the rules and the
// settings.
function showView(name) {
  view = name;
  render();
  window.scrollTo({ top: 0 });
  if (name === "settings") loadModels();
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
  lists = {};
  sermon = null;
  shownPicture = "";
  phase = "idle";
  show("result", false);
}

function jobInput() {
  const eventId = Number($("service").value);
  if (!eventId) throw new Error("Bitte zuerst einen Gottesdienst auswählen.");
  return {
    campusId: state.campusId, eventId, songs, lists,
    day: shownEvent === eventId ? $("day").value : "",
    ...(sermon ? { sermon } : {}),
  };
}

function renderWarnings(job) {
  const warnings = job.warnings || [];
  show("warningBox", warnings.length > 0);
  $("warnings").replaceChildren(...warnings.map((w) => item(w)));
}

// renderResult shows the preview; animate builds the list of slides step by
// step.
async function renderResult(job, eventId, animate) {
  shownEvent = eventId;
  show("result", true);
  show("saved", false);
  show("createLog", false);
  show("previewBody", true);
  renderWarnings(job);
  const days = job.days || [];
  show("dayBox", days.length > 1);
  fillSelect($("day"), days.map((d) => ({ id: d, name: d })), job.day);
  const unique = [...new Map((job.songs || []).map((s) => [s.name, s])).values()];
  show("songBox", unique.length > 0);
  $("songs").replaceChildren(...unique.map(songItem));
  const merged = job.lists || [];
  show("listBox", merged.length > 0);
  $("lists").replaceChildren(...merged.map(mergedList));
  renderSermon(job.sermon);
  const items = (job.steps || []).map((step, i, steps) => {
    const li = document.createElement("li");
    const source = document.createElement("small");
    source.textContent = step.source;
    li.append(source);
    // The texts of a position only once, at its first slide.
    if (step.agenda && (i === 0 || steps[i - 1].source !== step.source)) {
      const agenda = document.createElement("span");
      agenda.className = "agenda";
      agenda.textContent = step.agenda;
      li.append(agenda);
    }
    li.append(step.text);
    return li;
  });
  if (!animate || reducedMotion.matches) {
    $("steps").replaceChildren(...items);
    return;
  }
  // The slides appear one after another, in at most about 1.5 seconds.
  $("steps").replaceChildren();
  const delay = Math.min(40, 1500 / Math.max(items.length, 1));
  for (const li of items) {
    $("steps").append(li);
    await sleep(delay);
  }
}

// preview plans the slides. reload reads everything from ChurchTools again;
// otherwise what was loaded for this service shortly before is used, e.g.
// after choosing a song. quiet keeps the message above (after saving rules).
function preview(reload = false, quiet = false) {
  return run(quiet ? null : "", async () => {
    const input = { ...jobInput(), reload };
    const updating = phase === "preview" && shownEvent === input.eventId;
    show("result", true);
    show("saved", false);
    show("createLog", false);
    show("previewBody", updating);
    if (!updating) show("warningBox", false);
    $("result").classList.toggle("updating", updating);
    progress(updating ? "Vorschau wird aktualisiert …" : "Vorschau wird erstellt …");
    try {
      const job = await apiStream("preview", input, progress);
      phase = "preview";
      previewStatus = updating ? "Vorschau aktualisiert" : "Vorschau erstellt";
      renderFlow();
      await renderResult(job, input.eventId, !updating);
    } finally {
      progress("");
      $("result").classList.remove("updating");
      renderFlow();
    }
    return "";
  });
}

// rulesSaved updates an open preview with the saved rules.
function rulesSaved() {
  if (phase === "preview") return preview(false, true);
}

// showPreview goes from the rule editor to the preview of the chosen service
// and makes it with the saved rules (keeping the message about saving).
function showPreview() {
  if (!currentService()) return rulesSaved();
  showView("job");
  return preview(false, true);
}

// createSlides builds the presentation shown in the preview. The page shows
// only what happens meanwhile and the result.
function createSlides() {
  return run("", async () => {
    const input = jobInput();
    phase = "creating";
    renderFlow();
    show("previewBody", false);
    show("warningBox", false);
    show("saved", false);
    const log = $("createLog");
    log.replaceChildren();
    show("createLog", true);
    const counted = /^\d+ Folien erzeugt/;
    const note = (text) => {
      const last = log.lastElementChild;
      if (last && counted.test(text) && counted.test(last.textContent)) last.textContent = text;
      else log.append(item(text));
      progress(text);
    };
    note("Foliensatz wird erstellt …");
    let job;
    try {
      job = await apiStream("create", input, note);
    } catch (error) {
      phase = "idle";
      throw error;
    } finally {
      progress("");
    }
    phase = "created";
    log.append(item("Fertig."));
    const places = [job.copied, job.path].filter(Boolean);
    show("saved", true);
    $("saved").textContent = job.slides + " Folien gespeichert:" + places.map((p) => String.fromCharCode(10) + p).join("");
    renderWarnings(job);
    await load();
    $("result").focus();
    return "";
  });
}

// mergedList shows a list from several sources with a check box per entry.
function mergedList(list) {
  const box = document.createElement("div");
  box.className = "mergedList";
  const heading = document.createElement("h4");
  heading.textContent = list.content + " (" + list.source + ")";
  box.append(heading);
  const sources = list.sources || [];
  let summary = "Keine Einträge gefunden.";
  if (sources.length === 1) summary = "Quelle: " + sources[0] + ".";
  if (sources.length > 1) {
    summary = (list.same ? "Alle Quellen stimmen überein: " : "Die Quellen unterscheiden sich: ") + sources.join(", ") + ".";
  }
  const hint = document.createElement("p");
  hint.className = "hint";
  hint.textContent = [summary, ...(list.notes || [])].join(" ");
  box.append(hint);
  const ul = document.createElement("ul");
  ul.className = "list";
  for (const entry of list.items || []) {
    const li = document.createElement("li");
    if (entry.differs) li.classList.add("differs");
    const label = document.createElement("label");
    label.className = "choice";
    const check = document.createElement("input");
    check.type = "checkbox";
    check.checked = Boolean(entry.checked);
    check.dataset.key = entry.key;
    check.addEventListener("change", () => chooseEntry(entry.key, check));
    const note = document.createElement("small");
    let text = "aus " + (entry.sources || []).join(", ");
    if (entry.differs) text = "nur " + text;
    if ((entry.variants || []).length) text += " – auch: " + entry.variants.join(" / ");
    note.textContent = text;
    label.append(check, " " + entry.text, note);
    li.append(label);
    ul.append(li);
  }
  box.append(ul);
  return box;
}

async function chooseEntry(key, check) {
  const before = lists[key];
  lists[key] = check.checked;
  await preview(false);
  if ($("message").classList.contains("error")) {
    if (before === undefined) delete lists[key]; else lists[key] = before;
    check.checked = !check.checked;
  }
  // The list was drawn again: keep the place.
  [...document.querySelectorAll("#lists input[type=checkbox]")].find((c) => c.dataset.key === key)?.focus({ preventScroll: true });
}

// --- Sermon -------------------------------------------------------------

// SERMON_MODES names the choices for the sermon slides (deck.SermonModes).
const SERMON_MODES = {
  fest: () => "Fester Text „Predigt“ (steht in der Vorlage, sonst kein Text)",
  titel: (info) => "Titel aus dem Ablauf: „" + info.title + "“",
  text: (info) => "Deutscher Predigttext (" + info.germanName + ")",
  zweisprachig: (info) => "Zweisprachig: " + info.germanName + " und " + info.englishName + " nebeneinander",
  bild: () => "Bild und Titel (Bild von ComfyUI)",
};
const NEEDS_PASSAGE = ["text", "zweisprachig", "bild"];

// renderSermon shows the choice for the sermon slides with the fields the
// chosen mode needs.
function renderSermon(info) {
  show("sermonBox", Boolean(info));
  if (!info) return;
  setText("sermonInfo", info.passage
    ? "Bibelstelle im Ablauf: " + info.passage
    : "Im Ablauf steht bei der Predigt keine vollständige Bibelstelle (z. B. „Jeremia 41,10“), darum gibt es keinen Predigttext und kein Bild.");
  const legend = document.createElement("legend");
  legend.textContent = "Folien zur Predigt (mehrere wählbar, sie kommen nacheinander in den Foliensatz)";
  const selected = info.selected || [];
  const choices = (info.modes || []).map((mode) => {
    const label = document.createElement("label");
    label.className = "choice";
    const check = document.createElement("input");
    check.type = "checkbox";
    check.name = "sermonMode";
    check.value = mode;
    check.checked = selected.includes(mode);
    check.disabled = NEEDS_PASSAGE.includes(mode) && !info.passage;
    check.addEventListener("change", () => chooseSermon(mode));
    label.append(check, " " + (SERMON_MODES[mode] || (() => mode))(info));
    if (mode === "bild" && info.passage && info.comfyError) {
      const note = document.createElement("small");
      note.textContent = " – ComfyUI ist nicht erreichbar";
      label.append(note);
    }
    return label;
  });
  $("sermonModes").replaceChildren(legend, ...choices);
  const texts = info.passage && (selected.includes("text") || selected.includes("zweisprachig"));
  show("sermonTexts", texts);
  if (texts) {
    $("germanText").value = info.german || "";
    $("englishText").value = info.english || "";
    $("germanLink").href = info.germanLink;
    $("englishLink").href = info.englishLink;
    setText("germanName", "(" + info.germanName + ")");
    setText("englishName", "(" + info.englishName + ")");
    show("englishBox", selected.includes("zweisprachig"));
  }
  const picture = Boolean(info.passage) && selected.includes("bild");
  show("sermonPicture", picture);
  if (!picture) return;
  show("comfyError", setText("comfyError", info.comfyError));
  setText("promptText", "Prompt: " + info.prompt);
  $("paint").textContent = info.picture ? "Neues Bild erzeugen" : "Bild erzeugen";
  $("paint").disabled = Boolean(info.comfyError);
  if (!info.picture) {
    shownPicture = "";
    show("pictureImg", false);
  } else if (info.picture !== shownPicture) {
    loadPicture(info.picture);
  }
}

// currentSermon is the choice shown on the page.
function currentSermon() {
  const modes = [...document.querySelectorAll("input[name=sermonMode]:checked")].map((c) => c.value);
  return { modes, german: $("germanText").value, english: $("englishText").value };
}

// chooseSermon updates the preview after a change of the options; mode is the
// option changed, to keep the place.
async function chooseSermon(mode) {
  const before = sermon;
  sermon = currentSermon();
  await preview(false);
  if ($("message").classList.contains("error")) sermon = before;
  [...document.querySelectorAll("input[name=sermonMode]")].find((c) => c.value === mode)?.focus({ preventScroll: true });
}

// loadPicture shows the stored picture of the sermon.
async function loadPicture(version) {
  shownPicture = version;
  try {
    const result = await api("picture", jobInput());
    $("pictureImg").src = result.data || "";
    show("pictureImg", Boolean(result.data));
  } catch (error) {
    shownPicture = "";
    message(error.message, "error");
  }
}

$("useTexts").addEventListener("click", async () => {
  sermon = currentSermon();
  await preview(false);
});
$("paint").addEventListener("click", async () => {
  let painted = false;
  await run("", async () => {
    sermon = currentSermon();
    const input = jobInput();
    progress("Bild wird erzeugt …");
    try {
      await apiStream("paint", input, progress);
    } finally {
      progress("");
    }
    painted = true;
    return "";
  });
  if (painted) await preview(false);
});

// loadModels offers the models of ComfyUI in the settings.
async function loadModels() {
  try {
    const result = await api("models", { campusId: state.campusId });
    $("models").replaceChildren(...(result.models || []).map((m) => new Option(m)));
    show("modelsError", setText("modelsError", result.error ? "Die Modelle von ComfyUI sind nicht abrufbar: " + result.error : ""));
  } catch (error) {
    show("modelsError", setText("modelsError", error.message));
  }
}

$("imageForm").addEventListener("submit", (event) => {
  event.preventDefault();
  const form = event.target;
  const input = { campusId: state.campusId, comfyUrl: form.comfyUrl.value, model: form.model.value, prompt: form.prompt.value };
  run("Wird gespeichert …", async () => {
    await api("image", input);
    await load();
    loadModels();
    return "Gespeichert.";
  });
});

// NO_SONG_FILE is the answer "without song slides" (noSongFile in Go).
const NO_SONG_FILE = "-";

// songItem shows a song without number: the file in use, the versions found
// in the song directory and another file.
function songItem(song) {
  const name = song.name || "(ohne Namen)";
  const choices = song.choices || [];
  let text = name + ": " + (song.path || "keine Liedfolien");
  if (song.pending) text = name + ": Bitte die Fassung wählen";
  const li = item(text);
  if (song.pending) li.classList.add("pending");
  if (choices.length) {
    const select = document.createElement("select");
    select.setAttribute("aria-label", "Liedfolien für " + name);
    const options = [];
    if (song.pending) options.push({ id: "", name: "– bitte wählen –" });
    for (const path of choices) options.push({ id: path, name: songLabel(path) });
    options.push({ id: NO_SONG_FILE, name: "Ohne Liedfolien" });
    fillSelect(select, options, song.pending ? "" : (song.path || NO_SONG_FILE));
    select.addEventListener("change", () => { if (select.value) useSong(song, select.value); });
    li.append(select);
  }
  const button = document.createElement("button");
  button.textContent = song.path || choices.length ? "Andere Datei …" : "Liedfolien auswählen …";
  button.addEventListener("click", () => chooseSong(song));
  li.append(button);
  return li;
}

// songLabel shows a file below the song directory relative to it.
function songLabel(path) {
  const dir = (state.songsDir || "").replace(/[\\/]+$/, "") + "\\";
  return path.toLowerCase().startsWith(dir.toLowerCase()) ? path.slice(dir.length) : path;
}

async function chooseSong(song) {
  const path = await pick("song", "Liedfolien für „" + song.name + "“", song.path || state.songsDir);
  if (path) await useSong(song, path);
}

async function useSong(song, path) {
  const before = songs[song.name];
  songs[song.name] = path;
  await preview(false);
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
  const isFile = /[.](potx|potm|pptx)$/i.test(typed);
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
    view = "job";
    await load(Number($("campus").value));
    if (state.campusError) throw new Error(state.campusError);
    return "";
  });
});
$("service").addEventListener("change", () => { clearResult(); renderFlow(); });
$("day").addEventListener("change", () => preview(false));
$("preview").addEventListener("click", () => preview(true));
$("create").addEventListener("click", createSlides);
$("editRules").addEventListener("click", () => {
  showView("rules");
  if (!editor) $("openRules").click();
});
$("openSettings").addEventListener("click", () => showView("settings"));
$("back").addEventListener("click", () => showView("job"));
// The buttons at the end of the preview act like those above.
for (const button of document.querySelectorAll("[data-click]")) {
  button.addEventListener("click", () => $(button.dataset.click).click());
}
// Showing the texts of the running plan is a setting of this browser.
const AGENDA = "slides-show-agenda";
const showAgenda = () => $("steps").classList.toggle("agenda-on", $("showAgenda").checked);
$("showAgenda").checked = localStorage.getItem(AGENDA) === "1";
showAgenda();
$("showAgenda").addEventListener("change", () => {
  localStorage.setItem(AGENDA, $("showAgenda").checked ? "1" : "0");
  showAgenda();
});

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
$("chooseSongsDir").addEventListener("click", async () => {
  const path = await pick("dir", "Ordner mit Liedfolien auswählen", state.songsDir);
  if (path) saveSongsDir(path, "Liedordner gespeichert.");
});
$("resetSongsDir").addEventListener("click", () => saveSongsDir("", "Es gilt wieder der Liedordner der Gemeinde."));

function saveSongsDir(path, done) {
  run("Liedordner wird gespeichert …", async () => {
    await api("songsDir", { campusId: state.campusId, path });
    await load();
    clearResult();
    return done;
  });
}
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

// Groups of the campus for the birthday and pastor groups; loaded once per
// campus. null = not loaded yet.
let campusGroups = { campusId: 0, names: null };

// groupSelect offers "--nicht zugeordnet--", the groups and a stored group
// that is not among them, so that saving keeps it.
function groupSelect(select, names, current) {
  const options = [new Option("--nicht zugeordnet--", "")];
  for (const name of names || []) options.push(new Option(name, name));
  if (current && !(names || []).some((name) => name.toLowerCase() === current.toLowerCase())) {
    options.push(new Option(current + (names ? " (nicht in diesem Standort)" : ""), current));
  }
  select.replaceChildren(...options);
  select.value = [...select.options].find((o) => o.value.toLowerCase() === (current || "").toLowerCase())?.value ?? "";
}

function fillGroups() {
  const form = $("sourcesForm");
  // After loading keep what was chosen meanwhile.
  const draw = (loaded = false) => {
    groupSelect(form.birthdayGroup, campusGroups.names, loaded ? form.birthdayGroup.value : state.birthdayGroup);
    groupSelect(form.pastorGroup, campusGroups.names, loaded ? form.pastorGroup.value : state.pastorGroup);
  };
  draw();
  if (campusGroups.campusId === state.campusId) return;
  const campusId = state.campusId;
  campusGroups = { campusId, names: null };
  show("groupsError", false);
  api("groups", { campusId }).then((out) => {
    if (campusGroups.campusId !== campusId) return;
    campusGroups.names = out.groups || [];
    draw(true);
  }).catch((error) => {
    campusGroups.campusId = 0; // try again with the next update
    show("groupsError", setText("groupsError", "Gruppen nicht lesbar: " + error.message));
  });
}

// The check box counts only without a consent group.
$("sourcesForm").birthdayGroup.addEventListener("change", (event) => {
  event.target.form.withoutConsent.disabled = event.target.value !== "";
});

$("sourcesForm").addEventListener("submit", (event) => {
  event.preventDefault();
  const form = event.target;
  const input = {
    campusId: state.campusId, birthdayGroup: form.birthdayGroup.value, pastorGroup: form.pastorGroup.value,
    withoutConsent: form.withoutConsent.checked,
    groupCalendars: form.groupCalendars.value.split("\n"),
    newsTitle: form.newsTitle.value, birthdayPostTitle: form.birthdayPostTitle.value,
  };
  run("Gruppen werden geprüft …", async () => {
    await api("sources", input);
    await load();
    return "Gespeichert.";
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
