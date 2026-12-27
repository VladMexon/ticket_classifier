// Панель загрузки и классификации файлов.
import { Events } from "@wailsio/runtime";
import {
  classifyFiles,
  inspectFiles,
  pickInputFiles,
  pickSavePath,
  saveReportFile,
  type DatasetResponse,
  type FileInspection,
  type FileSummary,
} from "./api";
import {
  getDatasetSnapshot,
  getPeriod,
  refreshDataset,
  setBounds,
  setFileOptions,
} from "./filters";
import { refreshDataViewer } from "./dataViewer";
import {
  getSettingsSnapshot,
  onSettingsChanged,
  setAvailableHeaders,
} from "./settings";

export interface FileChosen {
  path: string;
  name: string;
}

export interface UploadController {
  /** Повторить классификацию; false — если классификация завершилась ошибкой. */
  reclassify: () => Promise<boolean>;
  /** Пути выбранных файлов (для обучения модели). */
  getPaths: () => string[];
  /** Выбраны ли файлы. */
  hasFiles: () => boolean;
}

interface ProgressEvent {
  processed: number;
  total: number;
  current_file: string;
}

interface FilesDroppedEvent {
  files: string[] | null;
}

let files: FileChosen[] = [];
let lastSummaries: FileSummary[] = [];
const inspections = new Map<string, FileInspection>();
let inspectionSequence = 0;
let classifySequence = 0;
let busy = false;
let renderChartsCallback: (dataset: DatasetResponse | null) => void = () => {};

const listEl = () => document.getElementById("file-list") as HTMLUListElement;
const statusEl = () => document.getElementById("upload-status") as HTMLDivElement;

export function initUploadPanel(
  renderCharts: (dataset: DatasetResponse | null) => void,
): UploadController {
  renderChartsCallback = renderCharts;

  const pickBtn = document.getElementById("pick-files") as HTMLButtonElement;
  const classifyBtn = document.getElementById("classify-btn") as HTMLButtonElement;
  const saveBtn = document.getElementById("save-report-btn") as HTMLButtonElement;
  const dropzone = document.getElementById("dropzone") as HTMLDivElement;

  const openDialog = async () => {
    try {
      const paths = await pickInputFiles();
      if (paths.length === 0) return;
      await addFiles(paths);
    } catch (e) {
      setUploadStatus(String(e), "error");
    }
  };

  pickBtn.addEventListener("click", openDialog);
  // Клик по всей зоне тоже открывает выбор файлов (кроме клика по кнопке)
  dropzone.addEventListener("click", (e) => {
    if ((e.target as HTMLElement).closest("button")) return;
    openDialog();
  });

  dropzone.addEventListener("dragover", (e) => {
    e.preventDefault();
    dropzone.classList.add("dragover");
  });
  dropzone.addEventListener("dragleave", () => dropzone.classList.remove("dragover"));

  // Wails перехватывает drag-and-drop нативно и присылает пути из Go-события
  // files-dropped. Сам обработчик зарегистрирован в gui/main.go.
  Events.On("files-dropped", (event) => {
    const payload = event.data as FilesDroppedEvent;
    dropzone.classList.remove("dragover");
    void addFiles(payload.files ?? []);
  });

  classifyBtn.addEventListener("click", () => {
    void runClassification();
  });

  saveBtn.addEventListener("click", async () => {
    if (files.length === 0 || busy) return;
    for (const f of files) {
      const base = f.name.replace(/\.(xlsx|xlsm|xls)$/i, "");
      const target = await pickSavePath(`${base}_classified.xlsx`);
      if (!target) continue;
      const period = getPeriod();
      try {
        await saveReportFile(f.path, target, period.from, period.to, period.groupBy);
        setUploadStatus(`Отчёт сохранён: ${target}`, "ok");
      } catch (e) {
        setUploadStatus(String(e), "error");
        return;
      }
    }
  });

  // Прогресс из backend'а
  Events.On("classify-progress", (event) => {
    const payload = event.data as ProgressEvent;
    const bar = document.getElementById("progress-fill") as HTMLDivElement;
    const label = document.getElementById("progress-label") as HTMLSpanElement;
    bar.style.width = payload.total
      ? `${(payload.processed / payload.total) * 100}%`
      : "0%";
    label.textContent = `(${payload.processed}/${payload.total}) ${payload.current_file}`;
  });

  document.getElementById("open-settings-btn")?.addEventListener("click", () => {
    (document.querySelector('button[data-tab="settings"]') as HTMLButtonElement | null)?.click();
  });
  document.getElementById("open-settings-from-upload")?.addEventListener("click", () => {
    (document.querySelector('button[data-tab="settings"]') as HTMLButtonElement | null)?.click();
  });

  onSettingsChanged(() => {
    renderModeInfo();
    renderColumnHint();
  });

  updateButtons();
  renderModeInfo();
  renderColumnHint();

  return {
    reclassify: runClassification,
    getPaths: () => files.map((f) => f.path),
    hasFiles: () => files.length > 0,
  };
}

async function addFiles(paths: string[]) {
  const added: string[] = [];
  for (const path of paths) {
    if (files.some((f) => f.path === path)) continue;
    files.push({ path, name: path.split(/[\\/]/).pop() || path });
    added.push(path);
  }
  if (paths.length === 0) return;
  render();
  if (added.length > 0) {
    await inspectAddedFiles(added);
  }
}

async function inspectAddedFiles(paths: string[]) {
  const sequence = ++inspectionSequence;
  try {
    const result = await inspectFiles(paths);
    if (sequence !== inspectionSequence) return;
    for (const inspection of result) {
      inspections.set(inspection.path, inspection);
    }
    updateAvailableHeaders();
    renderColumnHint();
  } catch (error) {
    // Ошибка чтения заголовков не мешает классификации: backend сообщит о ней
    // при нажатии «Классифицировать».
    const hint = document.getElementById("column-hint");
    if (hint) hint.textContent = `Не удалось прочитать заголовки: ${error}`;
  }
}

function updateAvailableHeaders() {
  const seen = new Set<string>();
  for (const file of files) {
    const inspection = inspections.get(file.path);
    if (!inspection) continue;
    for (const header of inspection.headers) {
      const name = header.trim();
      if (name) seen.add(name);
    }
  }
  setAvailableHeaders(Array.from(seen));
}

async function runClassification(): Promise<boolean> {
  if (files.length === 0) return true;
  if (busy) return false;
  const sequence = ++classifySequence;
  busy = true;
  updateButtons();
  setWarnings([]);
  setUploadStatus("Обработка...", "");
  try {
    lastSummaries = await classifyFiles(files.map((f) => f.path));
    if (sequence !== classifySequence) return false;
    setUploadStatus(summarizeMode(lastSummaries), "ok");
    setWarnings(
      lastSummaries.flatMap((s) => s.warnings.map((w) => `${s.source_name}: ${w}`)),
    );

    // Границы периода берём из данных: по ним работают пресеты и поля ввода
    setBounds(lastSummaries);
    setFileOptions(lastSummaries.map((s) => s.source_name));
    await refreshDataset();
    renderChartsCallback(getDatasetSnapshot());
    if (document.querySelector('button[data-tab="data"].active')) {
      await refreshDataViewer();
    }
    return true;
  } catch (e) {
    if (sequence !== classifySequence) return false;
    setUploadStatus(String(e), "error");
    // Backend сбрасывает кэш при смене настроек; не показываем устаревшие
    // таблицы и графики, если переклассификация не удалась.
    setBounds([]);
    try {
      await refreshDataset();
    } catch {
      // Основная ошибка уже показана в статусе.
    }
    renderChartsCallback(getDatasetSnapshot());
    return false;
  } finally {
    if (sequence === classifySequence) {
      busy = false;
      updateButtons();
    }
  }
}

function render() {
  const list = listEl();
  list.innerHTML = "";
  for (const f of files) {
    const li = document.createElement("li");
    const name = document.createElement("span");
    name.textContent = f.name;
    const remove = document.createElement("button");
    remove.className = "remove";
    remove.textContent = "✕";
    remove.title = "Убрать файл";
    remove.addEventListener("click", () => {
      files = files.filter((x) => x.path !== f.path);
      render();
      updateAvailableHeaders();
      renderColumnHint();
    });
    li.append(name, remove);
    list.appendChild(li);
  }
  updateButtons();
  renderColumnHint();
}

function updateButtons() {
  const classifyBtn = document.getElementById("classify-btn") as HTMLButtonElement | null;
  const saveBtn = document.getElementById("save-report-btn") as HTMLButtonElement | null;
  const pickBtn = document.getElementById("pick-files") as HTMLButtonElement | null;
  if (classifyBtn) classifyBtn.disabled = files.length === 0 || busy;
  if (saveBtn) saveBtn.disabled = files.length === 0 || busy;
  if (pickBtn) pickBtn.disabled = busy;
}

function renderModeInfo() {
  const el = document.getElementById("mode-info");
  if (!el) return;
  const state = getSettingsSnapshot();
  if (!state) {
    el.textContent = "Настройки загружаются...";
    el.className = "mode-line";
    return;
  }
  const s = state.settings;
  const parts: string[] = [];
  let cls = "mode-line";
  if (s.hybrid_enabled) {
    if (state.model.loaded) {
      parts.push(
        `Гибридный режим: порог ${s.threshold.toFixed(2)}, отрыв ${s.margin.toFixed(2)}`,
      );
      parts.push(
        `модель «${s.model_path}» (${state.model.classes.length} категорий)`,
      );
    } else {
      cls = "mode-line error";
      parts.push(
        `Гибридный режим включён, но модель недоступна: ${state.model.error || "файл не найден"}`,
      );
    }
  } else {
    parts.push("Режим: только правила categories.toml");
  }
  if (s.use_queue && s.queue_column.trim()) {
    parts.push(`очередь: «${s.queue_column.trim()}»`);
  }
  if (s.context_columns.length > 0) {
    parts.push(`доп. контекст: ${s.context_columns.join(", ")}`);
  }
  el.textContent = parts.join(" · ");
  el.className = cls;
}

function renderColumnHint() {
  const hint = document.getElementById("column-hint");
  const button = document.getElementById("open-settings-from-upload");
  if (!hint) return;
  const state = getSettingsSnapshot();
  if (!state || files.length === 0) {
    hint.textContent = "";
    if (button) button.style.display = "none";
    return;
  }
  const settings = state.settings;
  const problems: string[] = [];
  const inspectedFiles = files
    .map((f) => inspections.get(f.path))
    .filter((x): x is FileInspection => Boolean(x));
  if (inspectedFiles.length === 0) {
    hint.textContent = "Чтение заголовков файла...";
    if (button) button.style.display = "none";
    return;
  }
  for (const inspection of inspectedFiles) {
    if (inspection.error) {
      problems.push(`${inspection.name}: ${inspection.error}`);
      continue;
    }
    const headers = inspection.headers.map((h) => h.trim().toLowerCase());
    const description = settings.description_column.trim().toLowerCase();
    if (!headers.includes(description)) {
      problems.push(`${inspection.name}: нет колонки «${settings.description_column}»`);
    }
    if (settings.use_queue && settings.queue_column.trim()) {
      const queue = settings.queue_column.trim().toLowerCase();
      if (!headers.includes(queue)) {
        problems.push(`${inspection.name}: нет колонки очереди «${settings.queue_column}»`);
      }
    }
  }
  if (problems.length > 0) {
    hint.textContent = `Проверьте настройки колонок — ${problems.join("; ")}`;
    hint.className = "column-hint warning";
    if (button) button.style.display = "";
    return;
  }
  const parts = [`Описание: «${settings.description_column}»`];
  if (settings.use_queue && settings.queue_column.trim()) {
    parts.push(`очередь: «${settings.queue_column}»`);
  }
  hint.textContent = `${parts.join(" · ")} — колонки найдены`;
  hint.className = "column-hint ok";
  if (button) button.style.display = "none";
}

function summarizeMode(summaries: FileSummary[]): string {
  const hybrid = summaries.some((s) => s.mode === "hybrid");
  let rule = 0;
  let model = 0;
  let unclassified = 0;
  for (const summary of summaries) {
    rule += summary.sources.rule ?? 0;
    model += summary.sources.model ?? 0;
    unclassified += summary.sources.unclassified ?? 0;
  }
  if (hybrid) {
    return `Обработано файлов: ${summaries.length} · гибрид: правила ${rule}, модель ${model}, не классифицировано ${unclassified}`;
  }
  const total = summaries.reduce((sum, s) => sum + s.total, 0);
  return `Обработано файлов: ${summaries.length} (${total} заявок) · только правила · не классифицировано ${unclassified}`;
}

function setWarnings(warnings: string[]) {
  const el = document.getElementById("upload-warnings");
  if (!el) return;
  el.innerHTML = "";
  if (warnings.length === 0) {
    el.style.display = "none";
    return;
  }
  el.style.display = "";
  for (const warning of warnings) {
    const li = document.createElement("li");
    li.textContent = warning;
    el.appendChild(li);
  }
}

function setUploadStatus(text: string, cls: string) {
  const el = statusEl();
  el.textContent = text;
  el.className = `status-line ${cls}`;
}

export function getLastSummaries(): FileSummary[] {
  return lastSummaries;
}
