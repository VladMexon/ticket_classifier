// Обёртки над методами AppService, сгенерированными Wails v3.
import {
  AppService,
  type AppSettings as GeneratedAppSettings,
  type DataPageResponse as GeneratedDataPageResponse,
  type DatasetResponse as GeneratedDatasetResponse,
  type FileInspection as GeneratedFileInspection,
  type FileSummary as GeneratedFileSummary,
  type ModelInfo as GeneratedModelInfo,
  type ResetOutcome as GeneratedResetOutcome,
  type RowMeta as GeneratedRowMeta,
  type SettingsState as GeneratedSettingsState,
  type TrainReport as GeneratedTrainReport,
} from "../bindings/ticket_classifier/gui";

export interface FileSummary {
  source_name: string;
  total: number;
  category_count: Record<string, number>;
  /** Колонка, из которой взяты даты заявок. */
  date_column: string | null;
  /** Границы периода в формате 2026-07-01. */
  date_from: string | null;
  date_to: string | null;
  /** Сколько заявок имеют распознанную дату. */
  dated_rows: number;
  /** "hybrid" или "rules". */
  mode: string;
  /** Распределение решений по source. */
  sources: Record<string, number>;
  warnings: string[];
}

export interface CategoryRule {
  name: string;
  include: string[];
  exclude: string[];
  weight: number;
  priority: number;
}

export interface CategoriesConfig {
  version: number;
  categories: CategoryRule[];
}

export interface ResetOutcome {
  config: CategoriesConfig;
  /** "user" — пользовательский стандарт, "factory" — встроенный в программу */
  source: string;
}

export interface RowMeta {
  source: string;
  confidence: number;
}

export interface DataPageResponse {
  file_name: string;
  headers: string[];
  rows: [string[], string][];
  row_meta: RowMeta[];
  total_filtered: number;
  total_file: number;
  page: number;
  page_size: number;
  total_pages: number;
  categories: string[];
  files: string[];
  /** Сколько строк отсеяно из-за отсутствия даты при заданном периоде. */
  rows_without_date: number;
  date_column: string | null;
}

export interface TimelinePoint {
  key: string;
  label: string;
  count: number;
}

export interface DatasetResponse {
  file_name: string;
  total_file: number;
  total_filtered: number;
  dated_rows: number;
  date_column: string | null;
  date_from: string | null;
  date_to: string | null;
  group_by: string;
  category_count: Record<string, number>;
  timeline: TimelinePoint[];
}

export interface AppSettings {
  description_column: string;
  use_queue: boolean;
  queue_column: string;
  context_columns: string[];
  hybrid_enabled: boolean;
  model_path: string;
  threshold: number;
  margin: number;
  train_epochs: number;
  train_holdout: number;
}

export interface ModelInfo {
  path: string;
  resolved_path: string;
  exists: boolean;
  loaded: boolean;
  classes: string[];
  size_bytes: number;
  modified_at: string | null;
  error?: string;
}

export interface SettingsState {
  settings: AppSettings;
  defaults: AppSettings;
  model: ModelInfo;
  settings_path: string;
  config_path: string;
  load_error?: string;
}

export interface FileInspection {
  path: string;
  name: string;
  headers: string[];
  date_column: string | null;
  error?: string;
}

export interface HoldoutMetrics {
  train: number;
  validation: number;
  accuracy: number;
  macro_f1: number;
}

export interface TrainReport {
  model_path: string;
  examples: number;
  classes: number;
  duration_sec: number;
  holdout?: HoldoutMetrics | null;
  hybrid_enabled: boolean;
  model_size_bytes: number;
}

export const pickInputFiles = async (): Promise<string[]> =>
  (await AppService.PickInputFiles()) ?? [];

export const pickSavePath = (defaultName: string): Promise<string> =>
  AppService.PickSavePath(defaultName);

export const pickModelFile = (): Promise<string> => AppService.PickModelFile();

export const inspectFiles = async (paths: string[]): Promise<FileInspection[]> => {
  const inspections = (await AppService.InspectFiles(paths)) ?? [];
  return inspections.map((item: GeneratedFileInspection) => ({
    ...item,
    headers: item.headers ?? [],
  }));
};

export const classifyFiles = async (paths: string[]): Promise<FileSummary[]> => {
  const summaries = (await AppService.ClassifyFiles(paths)) ?? [];
  return summaries.map(normalizeFileSummary);
};

export const saveReportFile = (
  inputPath: string,
  outputPath: string,
  dateFrom: string,
  dateTo: string,
  groupBy: string,
): Promise<string> =>
  AppService.SaveReportFile(inputPath, outputPath, dateFrom, dateTo, groupBy);

export const getCategories = async (): Promise<CategoriesConfig> => {
  const config = await AppService.GetCategories();
  if (!config) {
    throw new Error("backend вернул пустой конфиг категорий");
  }
  return normalizeCategoriesConfig(config);
};

export const reloadCategories = async (): Promise<CategoriesConfig> => {
  const config = await AppService.ReloadCategories();
  if (!config) {
    throw new Error("backend вернул пустой конфиг категорий");
  }
  return normalizeCategoriesConfig(config);
};

export const setCategories = (configToml: string): Promise<void> =>
  AppService.SetCategories(configToml);

export const resetCategories = async (): Promise<ResetOutcome> => {
  const outcome = (await AppService.ResetCategories()) as GeneratedResetOutcome;
  return {
    config: normalizeCategoriesConfig(outcome.config),
    source: outcome.source,
  };
};

export const setDefaultCategories = (configToml: string): Promise<void> =>
  AppService.SetDefaultCategories(configToml);

export const getClassifiedPage = async (
  fileIndex: number,
  page: number,
  pageSize: number,
  search: string,
  categoryFilter: string,
  dateFrom: string,
  dateTo: string,
): Promise<DataPageResponse> => {
  const response = (await AppService.GetClassifiedPage(
    fileIndex,
    page,
    pageSize,
    search,
    categoryFilter,
    dateFrom,
    dateTo,
  )) as GeneratedDataPageResponse;
  return {
    ...response,
    headers: response.headers ?? [],
    rows: (response.rows ?? []) as [string[], string][],
    row_meta: (response.row_meta ?? []).map((meta: GeneratedRowMeta) => ({
      source: meta.source,
      confidence: meta.confidence ?? 0,
    })),
    categories: response.categories ?? [],
    files: response.files ?? [],
  };
};

export const getDataset = async (
  fileIndex: number,
  dateFrom: string,
  dateTo: string,
  groupBy: string,
): Promise<DatasetResponse> => {
  const dataset = (await AppService.GetDataset(
    fileIndex,
    dateFrom,
    dateTo,
    groupBy,
  )) as GeneratedDatasetResponse;
  return {
    ...dataset,
    category_count: normalizeCounts(dataset.category_count),
    timeline: dataset.timeline ?? [],
  };
};

export const getSettings = async (): Promise<SettingsState> => {
  const state = (await AppService.GetSettings()) as GeneratedSettingsState;
  return normalizeSettingsState(state);
};

export const setSettings = async (settings: AppSettings): Promise<SettingsState> => {
  const state = (await AppService.SetSettings(settings)) as GeneratedSettingsState;
  return normalizeSettingsState(state);
};

export const resetSettings = async (): Promise<SettingsState> => {
  const state = (await AppService.ResetSettings()) as GeneratedSettingsState;
  return normalizeSettingsState(state);
};

export const trainModel = async (paths: string[]): Promise<TrainReport> => {
  const report = (await AppService.TrainModel(paths)) as GeneratedTrainReport;
  return {
    ...report,
    holdout: report.holdout ?? null,
  };
};

function normalizeFileSummary(summary: GeneratedFileSummary): FileSummary {
  return {
    ...summary,
    category_count: normalizeCounts(summary.category_count),
    sources: normalizeCounts(summary.sources),
    warnings: summary.warnings ?? [],
  };
}

function normalizeSettingsState(state: GeneratedSettingsState): SettingsState {
  return {
    ...state,
    settings: normalizeAppSettings(state.settings),
    defaults: normalizeAppSettings(state.defaults),
    model: normalizeModelInfo(state.model),
  };
}

function normalizeAppSettings(settings: GeneratedAppSettings): AppSettings {
  return {
    description_column: settings.description_column ?? "",
    use_queue: Boolean(settings.use_queue),
    queue_column: settings.queue_column ?? "",
    context_columns: settings.context_columns ?? [],
    hybrid_enabled: Boolean(settings.hybrid_enabled),
    model_path: settings.model_path ?? "",
    threshold: settings.threshold ?? 0,
    margin: settings.margin ?? 0,
    train_epochs: settings.train_epochs ?? 10,
    train_holdout: settings.train_holdout ?? 0,
  };
}

function normalizeModelInfo(info: GeneratedModelInfo): ModelInfo {
  return {
    ...info,
    classes: info.classes ?? [],
  };
}

function normalizeCounts(
  counts: { [key: string]: number | undefined } | null | undefined,
): Record<string, number> {
  const result: Record<string, number> = {};
  for (const [key, value] of Object.entries(counts ?? {})) {
    if (value !== undefined) {
      result[key] = value;
    }
  }
  return result;
}

function normalizeCategoriesConfig(config: {
  version: number;
  categories: {
    name: string;
    include: string[] | null;
    exclude: string[] | null;
    weight: number;
    priority: number;
  }[] | null;
}): CategoriesConfig {
  return {
    version: config.version,
    categories: (config.categories ?? []).map((rule) => ({
      name: rule.name,
      include: rule.include ?? [],
      exclude: rule.exclude ?? [],
      weight: rule.weight,
      priority: rule.priority,
    })),
  };
}
