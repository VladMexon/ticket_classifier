// Пакет gui — настольный интерфейс классификатора заявок на Wails v3.
// Ядро классификации живёт в корневом пакете ticketclassifier; этот пакет
// отвечает только за окно, диалоги и состояние GUI.
package main

import (
	"embed"
	"log"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"ticket_classifier"
	"ticket_classifier/categories"
)

const (
	appName  = "ticket_classifier"
	appTitle = "Классификатор заявок"
)

// Ассеты фронтенда собираются Vite в frontend/dist и вшиваются в бинарь.
//
//go:embed all:frontend/dist
var assets embed.FS

func init() {
	// Регистрируем события, чтобы генератор биндингов создал для них типы,
	// а Wails не предупреждал о неизвестных событиях.
	application.RegisterEvent[ProgressEvent]("classify-progress")
	application.RegisterEvent[FilesDroppedEvent]("files-dropped")
}

func main() {
	configPath := ticketclassifier.DefaultConfigPath()
	defaultConfigPath := userDefaultConfigPath(configPath)
	service := newAppService(configPath, defaultConfigPath, loadInitialConfig(configPath))

	app := application.New(application.Options{
		Name:        appName,
		Description: "Классификация заявок service desk по ключевым словам",
		// В production-сборке Wails по умолчанию отправляет логи в io.Discard,
		// из-за чего фатальная ошибка запуска (например, отсутствие WebKitGTK)
		// выглядит как молчаливый выход. Выводим ошибки в stderr.
		Logger: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
			Level: slog.LevelWarn,
		})),
		Services: []application.Service{
			application.NewService(service),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	service.setApp(app)

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            appTitle,
		Width:            1280,
		Height:           820,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: application.NewRGB(245, 247, 250),
		URL:              "/",
		EnableFileDrop:   true,
	})

	// Wails перехватывает drag-and-drop нативно и не отдаёт пути в HTML5
	// события. Ловим WindowFilesDropped в Go и пересылаем пути фронтенду.
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		files := event.Context().DroppedFiles()
		if len(files) == 0 {
			return
		}
		app.Event.Emit("files-dropped", FilesDroppedEvent{Files: files})
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func loadInitialConfig(path string) *categories.Config {
	if cfg, err := categories.FromFile(path); err == nil {
		return cfg
	}
	return ticketclassifier.DefaultConfig()
}

// userDefaultConfigPath — файл пользовательского эталона рядом с рабочим
// конфигом. Если он существует, «Сбросить к стандартным» восстановит его.
func userDefaultConfigPath(configPath string) string {
	dir := filepath.Dir(configPath)
	if dir == "" {
		return "categories.default.toml"
	}
	return filepath.Join(dir, "categories.default.toml")
}
