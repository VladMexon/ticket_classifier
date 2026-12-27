// Вкладка настроек: колонки входного файла, гибридный режим и обучение модели.
import {
  getSettings,
  pickModelFile,
  resetSettings,
  setSettings,
  trainModel,
  type AppSettings,
  type ModelInfo,
  type SettingsState,
  type TrainReport,
} from "./api";

export interface SettingsCallbacks {
  /** Пути файлов, выбранных на вкладке загрузки (для обучения модели). */
  getPaths: () => string[];
  /** Вызывается после сохранения настроек, сброса или обучения модели.
   *  false означает, что применить настройки к загруженным файлам не удалось. */
  onApplied: (state: SettingsState) => Promise<boolean | void> | boolean | void;
}

let currentState: SettingsState | null = null;
let callbacks: SettingsCallbacks = { getPaths: () => [], onApplied: () => {} };
const listeners: Array<(state: SettingsState) => void> = [];

export function getSettingsSnapshot(): SettingsState | null {
  return currentState;
}

export function onSettingsChanged(listener: (state: SettingsState) => void) {
  listeners.push(listener);
}

/** Обновляет datalist доступных колонок (заголовки последнего входного файла). */
export function setAvailableHeaders(headers: string[]) {
  const datalist = document.getElementById("column-options") as HTMLDataListElement | null;
  if (datalist) {
    datalist.innerHTML = "";
    const unique = Array.from(new Set(headers.map((h) => h.trim()).filter(Boolean)));
    for (const header of unique) {
      const option = document.createElement("option");
      option.value = header;
      datalist.appendChild(option);
    }
  }
  const info = document.getElementById("settings-available-headers");
  if (!info) return;
  const unique = Array.from(new Set(headers.map((h) => h.trim()).filter(Boolean)));
  if (unique.length === 0) {
    info.textContent = "Файлы ещё не выбраны — доступные колонки появятся после загрузки xlsx.";
  } else {
    info.textContent = `Доступные колонки: ${unique.join(", ")}`;
  }
}

export async function initSettings(settingsCallbacks: SettingsCallbacks) {
  callbacks = settingsCallbacks;

  const saveBtn = document.getElementById("save-settings") as HTMLButtonElement;
  const resetBtn = document.getElementById("reset-settings") as HTMLButtonElement;
  const pickModelBtn = document.getElementById("pick-model-file") as HTMLButtonElement;
  const trainBtn = document.getElementById("train-model") as HTMLButtonElement;

  saveBtn.addEventListener("click", async () => {
    saveBtn.disabled = true;
    setStatus("settings-status", "Сохранение...", "");
    try {
      const state = await setSettings(readForm());
      applyState(state);
      setStatus("settings-status", "Настройки сохранены", "ok");
      if (callbacks.getPaths().length > 0) {
        setStatus("settings-status", "Настройки сохранены. Применяю к загруженным файлам...", "");
        const applied = await callbacks.onApplied(state);
        if (applied === false) {
          setStatus(
            "settings-status",
            "Настройки сохранены, но классификация не удалась — подробности на вкладке «Файлы и отчёт»",
            "error",
          );
        } else {
          setStatus("settings-status", "Настройки сохранены и применены", "ok");
        }
      }
    } catch (error) {
      setStatus("settings-status", String(error), "error");
    } finally {
      saveBtn.disabled = false;
    }
  });

  resetBtn.addEventListener("click", async () => {
    if (!confirm("Сбросить настройки классификации к стандартным?")) return;
    resetBtn.disabled = true;
    try {
      const state = await resetSettings();
      applyState(state);
      const applied =
        callbacks.getPaths().length === 0 ? true : await callbacks.onApplied(state);
      if (applied === false) {
        setStatus(
          "settings-status",
          "Настройки восстановлены, но классификация не удалась — проверьте вкладку «Файлы и отчёт»",
          "error",
        );
      } else {
        setStatus("settings-status", "Восстановлены настройки по умолчанию", "ok");
      }
    } catch (error) {
      setStatus("settings-status", String(error), "error");
    } finally {
      resetBtn.disabled = false;
    }
  });

  pickModelBtn.addEventListener("click", async () => {
    try {
      const path = await pickModelFile();
      if (!path) return;
      const input = document.getElementById("set-model-path") as HTMLInputElement;
      input.value = path;
      setStatus("settings-status", "Путь к модели выбран. Нажмите «Сохранить настройки».", "");
    } catch (error) {
      setStatus("settings-status", String(error), "error");
    }
  });

  trainBtn.addEventListener("click", async () => {
    const paths = callbacks.getPaths();
    if (paths.length === 0) {
      setStatus("train-status", "Сначала добавьте xlsx-файлы на вкладке «Файлы и отчёт».", "error");
      return;
    }
    trainBtn.disabled = true;
    saveBtn.disabled = true;
    try {
      // Сохраняем текущие параметры обучения, но не переклассифицируем:
      // результаты будут обновлены один раз после обучения.
      const saved = await setSettings(readForm());
      applyState(saved);
      setStatus("train-status", "Обучение модели... Это может занять несколько секунд", "");
      const report = await trainModel(paths);
      const fresh = await getSettings();
      applyState(fresh);
      renderTrainReport(report);
      const applied = await callbacks.onApplied(fresh);
      if (applied === false) {
        setStatus(
          "train-status",
          "Модель обучена, но применена к файлам с ошибкой — проверьте вкладку «Файлы и отчёт»",
          "error",
        );
      } else {
        setStatus("train-status", "Модель обучена и подключена", "ok");
      }
    } catch (error) {
      setStatus("train-status", String(error), "error");
    } finally {
      trainBtn.disabled = false;
      saveBtn.disabled = false;
    }
  });

  await refreshSettings();
}

async function refreshSettings() {
  try {
    const state = await getSettings();
    applyState(state);
  } catch (error) {
    setStatus("settings-status", `Не удалось загрузить настройки: ${error}`, "error");
  }
}

function applyState(state: SettingsState) {
  currentState = state;
  const s = state.settings;
  setValue("set-description-column", s.description_column);
  setChecked("set-use-queue", s.use_queue);
  setValue("set-queue-column", s.queue_column);
  setValue("set-context-columns", s.context_columns.join(", "));
  setChecked("set-hybrid-enabled", s.hybrid_enabled);
  setValue("set-model-path", s.model_path);
  setValue("set-threshold", String(s.threshold));
  setValue("set-margin", String(s.margin));
  setValue("set-train-epochs", String(s.train_epochs));
  setValue("set-train-holdout", String(s.train_holdout));

  renderModelInfo(s.hybrid_enabled, state.model);
  const loadError = document.getElementById("settings-load-error");
  if (loadError) {
    loadError.textContent = state.load_error
      ? `Файл настроек не прочитан, используются значения по умолчанию: ${state.load_error}`
      : "";
    loadError.style.display = state.load_error ? "" : "none";
  }
  const pathsInfo = document.getElementById("settings-paths");
  if (pathsInfo) {
    pathsInfo.textContent = `Настройки: ${state.settings_path} · правила: ${state.config_path}`;
  }
  for (const listener of listeners) listener(state);
}

function renderModelInfo(hybridEnabled: boolean, model: ModelInfo) {
  const badge = document.getElementById("settings-model-status");
  const summary = document.getElementById("settings-model-summary");
  if (!badge || !summary) return;

  if (!hybridEnabled) {
    badge.textContent = "Гибридный режим выключен";
    badge.className = "badge model-badge model-off";
    summary.textContent = "Классификация выполняется только по правилам categories.toml.";
    return;
  }
  if (model.loaded) {
    badge.textContent = "Модель загружена";
    badge.className = "badge model-badge model-ok";
    const size = formatBytes(model.size_bytes);
    summary.textContent =
      `Категорий в модели: ${model.classes.length} · размер: ${size}` +
      (model.modified_at ? ` · изменена ${new Date(model.modified_at).toLocaleString()}` : "") +
      `\nФайл: ${model.resolved_path}`;
    summary.title = model.classes.join(", ");
    return;
  }
  badge.textContent = model.exists ? "Модель не загружена" : "Файл модели не найден";
  badge.className = "badge model-badge model-error";
  summary.textContent =
    `${model.error || "Модель недоступна"}\nПуть: ${model.resolved_path || model.path}`;
}

function renderTrainReport(report: TrainReport) {
  const parts = [
    `Примеров: ${report.examples.toLocaleString("ru-RU")}`,
    `категорий: ${report.classes}`,
    `время: ${report.duration_sec.toFixed(1)} с`,
    `размер: ${formatBytes(report.model_size_bytes)}`,
  ];
  if (report.holdout) {
    parts.push(
      `holdout: точность ${(report.holdout.accuracy * 100).toFixed(1)}%, macro F1 ${report.holdout.macro_f1.toFixed(3)} (${report.holdout.validation} заявок)`,
    );
  }
  const el = document.getElementById("train-result");
  if (el) {
    el.textContent = `${parts.join(" · ")}\nМодель сохранена: ${report.model_path}`;
    el.style.display = "";
  }
}

function readForm(): AppSettings {
  const descriptionColumn = valueOf("set-description-column").trim();
  const queueColumn = valueOf("set-queue-column").trim();
  const contextRaw = valueOf("set-context-columns");
  const contextColumns = contextRaw
    .split(",")
    .map((part) => part.trim())
    .filter(Boolean);
  const threshold = Number(valueOf("set-threshold"));
  const margin = Number(valueOf("set-margin"));
  const epochs = Number(valueOf("set-train-epochs"));
  const holdout = Number(valueOf("set-train-holdout"));
  return {
    description_column: descriptionColumn,
    use_queue: checkedOf("set-use-queue"),
    queue_column: queueColumn,
    context_columns: contextColumns,
    hybrid_enabled: checkedOf("set-hybrid-enabled"),
    model_path: valueOf("set-model-path").trim(),
    threshold: Number.isFinite(threshold) ? threshold : 0.6,
    margin: Number.isFinite(margin) ? margin : 0.1,
    train_epochs: Number.isFinite(epochs) ? epochs : 10,
    train_holdout: Number.isFinite(holdout) ? holdout : 0.2,
  };
}

function valueOf(id: string): string {
  return (document.getElementById(id) as HTMLInputElement | null)?.value ?? "";
}

function setValue(id: string, value: string) {
  const input = document.getElementById(id) as HTMLInputElement | null;
  if (input) input.value = value;
}

function checkedOf(id: string): boolean {
  return Boolean((document.getElementById(id) as HTMLInputElement | null)?.checked);
}

function setChecked(id: string, checked: boolean) {
  const input = document.getElementById(id) as HTMLInputElement | null;
  if (input) input.checked = checked;
}

function setStatus(id: string, text: string, cls: string) {
  const el = document.getElementById(id);
  if (!el) return;
  el.textContent = text;
  el.className = `status-line ${cls}`;
}

function formatBytes(bytes: number): string {
  if (bytes <= 0) return "0 Б";
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} КБ`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} МБ`;
}
