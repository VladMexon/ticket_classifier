// Package ticketclassifier — ядро приложения «Классификатор заявок»:
// чтение Excel-выгрузок, классификация по правилам и модели, отбор по
// периоду и запись отчётов.
//
// Пакет не зависит от интерфейса: его напрямую используют CLI и будущий
// Wails-бэкенд. Основные точки входа:
//
//   - ClassifyFile и ClassifyFileHybrid — разбор xlsx;
//   - FilterRows и SaveReportFiltered — отбор по датам и сохранение отчёта;
//   - DefaultConfig и LoadTrainingExamples — правила и обучающие примеры.
package ticketclassifier
