// Точка входа GUI: вкладки, инициализация панелей.
import { initUploadPanel } from "./upload";
import { initEditor } from "./editor";
import { initDataViewer, refreshDataViewer } from "./dataViewer";
import {
  getDatasetSnapshot,
  initFilters,
  onPeriodChange,
} from "./filters";
import { initSettings } from "./settings";
import { renderCharts } from "./charts";

import "./style.css";

const app = document.getElementById("app")!;
app.innerHTML = `
  <h1>Классификатор заявок</h1>
  <p class="subtitle">Классификация заявок service desk по правилам и модели</p>

  <div class="tabs">
    <button class="tab active" data-tab="upload">Файлы и отчёт</button>
    <button class="tab" data-tab="data">Данные</button>
    <button class="tab" data-tab="charts">Графики</button>
    <button class="tab" data-tab="editor">Категории</button>
    <button class="tab" data-tab="settings">Настройки</button>
  </div>

  <div class="filter-bar card" id="filter-bar" style="display:none">
    <span class="filter-label">Период по дате заявки:</span>
    <input type="date" id="date-from" title="Начало периода" />
    <span class="filter-sep">—</span>
    <input type="date" id="date-to" title="Конец периода" />
    <div class="filter-presets">
      <button data-preset="all">Весь период</button>
      <button data-preset="last-month">Последний месяц</button>
      <button data-preset="prev-month">Предыдущий месяц</button>
      <button data-preset="last-7">7 дней</button>
      <button data-preset="last-30">30 дней</button>
    </div>
    <label class="filter-group">Группировка
      <select id="group-by">
        <option value="month">по месяцам</option>
        <option value="week">по неделям</option>
      </select>
    </label>
    <select id="filter-file" title="Файл" style="display:none"></select>
    <span class="filter-info" id="filter-info"></span>
  </div>

  <div class="panel active" id="panel-upload">
    <div class="card">
      <h2>Загрузка файлов</h2>
      <div class="mode-line" id="mode-info"></div>
      <div class="dropzone" id="dropzone" data-file-drop-target>
        Перетащите xlsx-файлы сюда или
        <button class="primary" id="pick-files">Выберите файлы</button>
      </div>
      <ul class="file-list" id="file-list"></ul>
      <div class="column-hint" id="column-hint"></div>
      <button class="link-button" id="open-settings-from-upload" style="display:none">Открыть настройки колонок</button>
      <ul class="warning-list" id="upload-warnings" style="display:none"></ul>
      <div class="progress-wrap">
        <div class="progress-bar"><div id="progress-fill" style="width:0%"></div></div>
        <span class="progress-label" id="progress-label"></span>
      </div>
      <div style="margin-top:12px; display:flex; gap:10px; flex-wrap:wrap;">
        <button class="primary" id="classify-btn" disabled>Классифицировать</button>
        <button id="save-report-btn" disabled>Сохранить отчёт (Excel)</button>
        <button id="open-settings-btn">Настройки классификации</button>
      </div>
      <div class="status-line" id="upload-status"></div>
    </div>
  </div>

  <div class="panel" id="panel-data">
    <div class="card">
      <h2>Классифицированные данные</h2>
      <div class="data-toolbar">
        <input class="search-box inline" id="data-search" placeholder="Поиск по тексту заявки..." />
        <select id="data-cat-filter">
          <option value="">Все категории</option>
        </select>
        <div class="col-filter-wrap">
          <button id="data-col-filter-btn" title="Показать/скрыть столбцы">Столбцы ▾</button>
          <div class="col-filter-panel" id="data-col-filter-panel" style="display:none"></div>
        </div>
        <select id="data-page-size" title="Строк на странице">
          <option value="20">20 строк</option>
          <option value="50" selected>50 строк</option>
          <option value="100">100 строк</option>
          <option value="200">200 строк</option>
        </select>
      </div>
      <div class="data-meta">
        <span id="data-count-info"></span>
        <span class="data-pagination">
          <button id="data-first-page" title="Первая страница" disabled>&laquo;</button>
          <button id="data-prev-page" title="Предыдущая" disabled>&lsaquo;</button>
          <span id="data-page-indicator">Стр. 0 из 0</span>
          <button id="data-next-page" title="Следующая" disabled>&rsaquo;</button>
          <button id="data-last-page" title="Последняя" disabled>&raquo;</button>
        </span>
      </div>
      <div class="data-table-container" id="data-table-container">
        <div class="empty-placeholder">Файлы ещё не классифицированы. Перейдите на вкладку «Файлы и отчёт» и нажмите «Классифицировать».</div>
      </div>
    </div>
  </div>

  <div class="panel" id="panel-charts">
    <div class="card">
      <h2>Графики за выбранный период</h2>
      <div class="empty-placeholder" id="charts-empty">
        Файлы ещё не классифицированы. Перейдите на вкладку «Файлы и отчёт» и нажмите «Классифицировать».
      </div>
      <div class="charts-grid" id="charts-grid" style="display:none">
        <div class="chart-box"><canvas id="chart-doughnut"></canvas></div>
        <div class="chart-box"><canvas id="chart-bar"></canvas></div>
        <div class="chart-box wide"><canvas id="chart-timeline"></canvas></div>
        <div class="chart-box wide table-box" id="summary-table-wrap"></div>
      </div>
    </div>
  </div>

  <div class="panel" id="panel-editor">
    <div class="card">
      <h2>Списки ключевых слов</h2>
      <div class="editor-toolbar">
        <button class="primary" id="save-cats">Сохранить</button>
        <button id="make-default-cats" title="Запомнить текущие правила как эталон для сброса">Сделать стандартными</button>
        <button id="reset-cats">Сбросить к стандартным</button>
        <button id="reload-cats" title="Перечитать categories.toml с диска после ручного редактирования">Перечитать с диска</button>
        <button id="add-cat">+ Категория</button>
        <button id="cat-expand-all">Развернуть все</button>
        <button id="cat-collapse-all">Свернуть все</button>
        <span class="editor-hint" id="cat-count"></span>
      </div>
      <p class="editor-note">
        Заявка относится к категории с наибольшей <b>суммой весов</b> совпавших слов
        (вес по умолчанию — 1 за слово). При равенстве весов побеждает категория
        с меньшим <b>приоритетом</b>. Сопоставление — по подстроке; пишите корень
        слова без окончания («газоанализ» покроет «газоанализатор» и
        «газоанализаторы»). <b>Регистр и вид дефиса не важны</b>: слово «Wi-Fi»
        найдёт «wi-fi», «wi–fi» и «wi fi», а английские слова работают наравне с
        русскими. Слитное написание — отдельное слово: «wifi» не совпадёт с «wi-fi».
        Слова-исключения запрещают категорию для заявки.
        Кнопка <b>«Сделать стандартными»</b> запоминает текущий набор правил как
        эталон: именно его вернёт <b>«Сбросить к стандартным»</b>.
      </p>
      <input class="search-box" id="cat-search" placeholder="Поиск по категориям и словам..." />
      <div class="category-list" id="category-list"></div>
      <div class="status-line" id="editor-status"></div>
    </div>
  </div>

  <div class="panel" id="panel-settings">
    <div class="card">
      <h2>Настройки классификации</h2>
      <div class="warning-box" id="settings-load-error" style="display:none"></div>

      <section class="settings-section">
        <h3>Колонки входного файла</h3>
        <p class="settings-hint">
          Главным текстом всегда остаётся описание заявки. Если в выгрузке колонка
          называется иначе, укажите её имя ниже. Дополнительные колонки-контекст
          (например, очередь) используются как вспомогательный признак: правила
          сначала проверяют описание, а контекст — если описание не дало совпадения.
        </p>
        <div class="form-grid">
          <label class="form-field">Столбец с описанием
            <input id="set-description-column" list="column-options" placeholder="Описание" />
          </label>
          <label class="form-field">Столбец с очередью
            <input id="set-queue-column" list="column-options" placeholder="Рабочая группа исполнителя" />
          </label>
        </div>
        <label class="checkbox-field">
          <input type="checkbox" id="set-use-queue" />
          Учитывать очередь заявки как дополнительный признак
        </label>
        <label class="form-field">
          Дополнительные колонки-контекст (через запятую)
          <input id="set-context-columns" placeholder="например: Услуга, Тип события" />
        </label>
        <p class="settings-hint small" id="settings-available-headers">
          Файлы ещё не выбраны — доступные колонки появятся после загрузки xlsx.
        </p>
      </section>

      <section class="settings-section">
        <h3>Гибридный режим «правила + модель»</h3>
        <p class="settings-hint">
          Правила имеют приоритет. Модель подключается, когда описание не дало
          совпадений или два правила набрали одинаковый вес; её ответ принимается
          только при уверенности не ниже порога и достаточном отрыве от второго класса.
        </p>
        <label class="checkbox-field">
          <input type="checkbox" id="set-hybrid-enabled" />
          Использовать модель вместе с правилами
        </label>
        <div class="form-field">
          Файл модели
          <div class="input-with-button">
            <input id="set-model-path" list="column-options" placeholder="classifier.model" />
            <button id="pick-model-file" type="button">Выбрать файл...</button>
          </div>
        </div>
        <div class="model-status-row">
          <span id="settings-model-status" class="badge model-badge model-off">Гибридный режим выключен</span>
          <span id="settings-model-summary" class="settings-hint model-summary"></span>
        </div>
        <div class="form-grid">
          <label class="form-field">Порог уверенности модели (0–1)
            <input id="set-threshold" type="number" min="0.05" max="1" step="0.05" />
          </label>
          <label class="form-field">Минимальный отрыв от второго класса (0–1)
            <input id="set-margin" type="number" min="0" max="1" step="0.05" />
          </label>
        </div>
      </section>

      <section class="settings-section">
        <h3>Обучение модели</h3>
        <p class="settings-hint">
          Модель обучается на файлах, добавленных на вкладке «Файлы и отчёт»,
          с разметкой текущими правилами categories.toml. Если включены очередь
          или дополнительные колонки, они входят в признаки модели.
        </p>
        <div class="form-grid">
          <label class="form-field">Эпох обучения (1–100)
            <input id="set-train-epochs" type="number" min="1" max="100" step="1" />
          </label>
          <label class="form-field">Доля проверочной выборки (0–0.9)
            <input id="set-train-holdout" type="number" min="0" max="0.9" step="0.05" />
          </label>
        </div>
        <div class="settings-actions">
          <button id="train-model" type="button">Обучить модель по загруженным файлам</button>
        </div>
        <div class="train-result" id="train-result" style="display:none"></div>
        <div class="status-line" id="train-status"></div>
      </section>

      <div class="settings-footer">
        <button class="primary" id="save-settings" type="button">Сохранить настройки</button>
        <button id="reset-settings" type="button">Сбросить настройки</button>
        <span class="settings-paths" id="settings-paths"></span>
      </div>
      <div class="status-line" id="settings-status"></div>
    </div>
  </div>

  <datalist id="column-options"></datalist>
`;

// --- Вкладки ---
for (const tab of Array.from(document.querySelectorAll(".tab"))) {
  tab.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((t) => t.classList.remove("active"));
    document.querySelectorAll(".panel").forEach((p) => p.classList.remove("active"));
    tab.classList.add("active");
    const tabName = (tab as HTMLElement).dataset.tab;
    const panel = document.getElementById(`panel-${tabName}`);
    panel?.classList.add("active");
    // Таблица и графики используют свежие backend-данные и реальный размер canvas
    if (tabName === "data") {
      void refreshDataViewer();
    }
    if (tabName === "charts") {
      requestAnimationFrame(() => renderCharts(getDatasetSnapshot()));
    }
  });
}

const upload = initUploadPanel(renderCharts);
initSettings({
  getPaths: () => upload.getPaths(),
  onApplied: async () => (upload.hasFiles() ? upload.reclassify() : true),
});
initEditor({
  onChanged: async () => (upload.hasFiles() ? upload.reclassify() : true),
});
initDataViewer();
initFilters();
onPeriodChange(() => {
  renderCharts(getDatasetSnapshot());
});
