// Графики: распределение по категориям и динамика по месяцам или неделям.
import Chart from "chart.js/auto";
import type { DatasetResponse } from "./api";

const PALETTE = [
  "#2e69ff", "#1f9d55", "#d64545", "#e6a817", "#8a4fd3",
  "#17b2c3", "#e2703a", "#5a6b7b", "#c74f9a", "#67ab2f",
  "#3944bc", "#b5a615", "#6d3fb0", "#0f8a8a", "#a5361f",
];

const OTHER_COLOR = "#9aa5b1";
const MAX_DOUGHNUT_SLICES = 10;

let doughnutChart: Chart | null = null;
let barChart: Chart | null = null;
let timelineChart: Chart | null = null;

/** Перерисовывает вкладку «Графики» по текущему отбору. */
export function renderCharts(dataset: DatasetResponse | null) {
  const empty = document.getElementById("charts-empty") as HTMLDivElement | null;
  const grid = document.getElementById("charts-grid") as HTMLDivElement | null;
  if (!empty || !grid) return;

  if (!dataset || dataset.total_file === 0) {
    destroyCharts();
    empty.textContent =
      "Файлы ещё не классифицированы. Перейдите на вкладку «Файлы и отчёт» и нажмите «Классифицировать».";
    empty.style.display = "";
    grid.style.display = "none";
    return;
  }
  if (dataset.total_filtered === 0) {
    destroyCharts();
    empty.textContent = "За выбранный период заявок нет.";
    empty.style.display = "";
    grid.style.display = "none";
    return;
  }

  empty.style.display = "none";
  grid.style.display = "";

  // В скрытой вкладке canvas имеет нулевой размер, и Chart.js сохраняет
  // 0×0 до следующего неудачного resize. Поэтому графики строятся только
  // когда вкладка видима; при переключении на неё renderCharts вызывается снова.
  if (!chartsPanelActive()) return;

  drawCharts(dataset);
}

function chartsPanelActive(): boolean {
  return document.getElementById("panel-charts")?.classList.contains("active") ?? false;
}

function destroyCharts() {
  doughnutChart?.destroy();
  barChart?.destroy();
  timelineChart?.destroy();
  doughnutChart = null;
  barChart = null;
  timelineChart = null;
}

function drawCharts(dataset: DatasetResponse) {
  const sorted = Object.entries(dataset.category_count).sort((a, b) => b[1] - a[1]);
  const labels = sorted.map(([name]) => name);
  const values = sorted.map(([, count]) => count);
  const colors = labels.map((_, index) => PALETTE[index % PALETTE.length]);

  renderSummaryTable(sorted, dataset);

  // --- Кольцевая: топ категорий, мелкие объединяем в «Прочие» ---
  const doughnutEntries = buildDoughnutEntries(sorted);
  const doughnutCanvas = document.getElementById("chart-doughnut") as HTMLCanvasElement;
  doughnutChart?.destroy();
  doughnutChart = new Chart(doughnutCanvas.getContext("2d")!, {
    type: "doughnut",
    data: {
      labels: doughnutEntries.map(([name]) => name),
      datasets: [
        {
          data: doughnutEntries.map(([, count]) => count),
          backgroundColor: doughnutEntries.map((_, index) =>
            index === doughnutEntries.length - 1 && sorted.length > MAX_DOUGHNUT_SLICES
              ? OTHER_COLOR
              : PALETTE[index % PALETTE.length],
          ),
          borderColor: "#fff",
          borderWidth: 2,
        },
      ],
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      animation: false,
      cutout: "56%",
      layout: { padding: 6 },
      plugins: {
        title: {
          display: true,
          text: `Распределение заявок по категориям (${dataset.total_filtered.toLocaleString("ru-RU")})`,
          font: { size: 14 },
        },
        legend: {
          position: "bottom",
          labels: { boxWidth: 12, boxHeight: 12, padding: 10, font: { size: 11 } },
        },
        tooltip: {
          callbacks: {
            label(context) {
              const value = Number(context.raw) || 0;
              const total = doughnutEntries.reduce((sum, [, count]) => sum + count, 0) || 1;
              return `${context.label}: ${value.toLocaleString("ru-RU")} (${((value / total) * 100).toFixed(1)}%)`;
            },
          },
        },
      },
    },
  });

  // --- Гистограмма: топ-10 ---
  const top = sorted.slice(0, 10);
  const barCanvas = document.getElementById("chart-bar") as HTMLCanvasElement;
  barChart?.destroy();
  barChart = new Chart(barCanvas.getContext("2d")!, {
    type: "bar",
    data: {
      labels: top.map(([name]) => name),
      datasets: [
        {
          label: "Заявок",
          data: top.map(([, count]) => count),
          backgroundColor: colors.slice(0, top.length),
          borderRadius: 4,
        },
      ],
    },
    options: {
      indexAxis: "y",
      responsive: true,
      maintainAspectRatio: false,
      animation: false,
      plugins: {
        title: { display: true, text: "Топ-10 категорий", font: { size: 14 } },
        legend: { display: false },
      },
      scales: {
        x: {
          beginAtZero: true,
          ticks: { precision: 0 },
          grid: { color: "#e7ecf3" },
        },
        y: {
          ticks: { autoSkip: false, font: { size: 11 } },
          grid: { display: false },
        },
      },
    },
  });

  // --- Динамика по периодам ---
  const weekly = dataset.group_by === "week";
  // В линии из одной-двух точек почти нечего рисовать: столбец читается лучше.
  const useBars = weekly || dataset.timeline.length <= 2;
  const timelineCanvas = document.getElementById("chart-timeline") as HTMLCanvasElement;
  timelineChart?.destroy();
  timelineChart = new Chart(timelineCanvas.getContext("2d")!, {
    type: useBars ? "bar" : "line",
    data: {
      labels: dataset.timeline.map((point) => point.label),
      datasets: [
        {
          label: "Заявок за период",
          data: dataset.timeline.map((point) => point.count),
          backgroundColor: useBars ? "#2e69ff" : "rgba(46, 105, 255, 0.12)",
          borderColor: "#2e69ff",
          borderWidth: 2,
          pointRadius: useBars ? undefined : 3,
          pointBackgroundColor: "#2e69ff",
          fill: !useBars,
          tension: 0.25,
          borderRadius: useBars ? 4 : undefined,
        },
      ],
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      animation: false,
      plugins: {
        title: {
          display: true,
          text: weekly ? "Динамика заявок по неделям" : "Динамика заявок по месяцам",
          font: { size: 14 },
        },
        legend: { display: false },
      },
      scales: {
        x: { ticks: { autoSkip: true, maxRotation: 45, font: { size: 10 } }, grid: { display: false } },
        y: { beginAtZero: true, ticks: { precision: 0 }, grid: { color: "#e7ecf3" } },
      },
    },
  });
}

function buildDoughnutEntries(sorted: [string, number][]): [string, number][] {
  if (sorted.length <= MAX_DOUGHNUT_SLICES) return sorted;
  const top = sorted.slice(0, MAX_DOUGHNUT_SLICES - 1);
  const rest = sorted.slice(MAX_DOUGHNUT_SLICES - 1);
  const restCount = rest.reduce((sum, [, count]) => sum + count, 0);
  return [...top, [`Прочие (${rest.length})`, restCount]];
}

function renderSummaryTable(sorted: [string, number][], dataset: DatasetResponse) {
  const wrap = document.getElementById("summary-table-wrap");
  if (!wrap) return;
  wrap.innerHTML = "";

  const table = document.createElement("table");
  table.className = "summary-table";

  const header = table.insertRow();
  for (const [index, text] of ["Категория", "Количество", "Доля"].entries()) {
    const th = document.createElement("th");
    th.textContent = text;
    if (index > 0) th.className = "num";
    header.appendChild(th);
  }

  const total = dataset.total_filtered || 1;
  for (const [name, count] of sorted) {
    const row = table.insertRow();

    const nameCell = row.insertCell();
    nameCell.textContent = name;
    if (name === "Не классифицировано") nameCell.className = "unclassified-cell";

    const countCell = row.insertCell();
    countCell.className = "num font-semibold";
    countCell.textContent = count.toLocaleString("ru-RU");

    const pctCell = row.insertCell();
    pctCell.className = "num";
    pctCell.textContent = `${((count / total) * 100).toFixed(1)}%`;
  }

  const totalRow = table.insertRow();
  totalRow.className = "summary-total-row";
  const label = totalRow.insertCell();
  label.textContent = "Всего за период";
  const sum = totalRow.insertCell();
  sum.className = "num font-semibold";
  sum.textContent = dataset.total_filtered.toLocaleString("ru-RU");
  const pct = totalRow.insertCell();
  pct.className = "num font-semibold";
  pct.textContent = "100.0%";

  wrap.appendChild(table);
}
