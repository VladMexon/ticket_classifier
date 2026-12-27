package ticketclassifier

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"ticket_classifier/categories"
)

// defaultCategoriesTOML — стандартный набор правил из корня репозитория,
// вшивается в бинарь при компиляции.
//
//go:embed categories.toml
var defaultCategoriesTOML string

// DefaultCategoriesTOML возвращает текст встроенных стандартных правил.
func DefaultCategoriesTOML() string {
	return defaultCategoriesTOML
}

// DefaultConfig возвращает встроенные правила по умолчанию.
func DefaultConfig() *categories.Config {
	cfg, err := categories.ParseTOML(defaultCategoriesTOML)
	if err != nil {
		panic("встроенный конфиг categories.toml невалиден: " + err.Error())
	}
	return cfg
}

// DefaultConfigPath возвращает путь к рабочему конфигу категорий.
//
// Порядок поиска:
//  1. categories.toml рядом с исполняемым файлом — портативная версия;
//  2. categories.toml в текущей папке — удобно при запуске из репозитория;
//  3. рядом с исполняемым файлом, если папка доступна для записи — так
//     portable-версия остаётся самодостаточной, даже если файл удалили;
//  4. пользовательская папка настроек — для установленных сборок, где
//     каталог программы защищён от записи (Program Files, /usr/bin).
func DefaultConfigPath() string {
	var exeDir string
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}

	if exeDir != "" {
		candidate := filepath.Join(exeDir, "categories.toml")
		if fileExists(candidate) {
			return candidate
		}
	}

	if fileExists("categories.toml") {
		return "categories.toml"
	}

	if exeDir != "" && isWritableDir(exeDir) {
		return filepath.Join(exeDir, "categories.toml")
	}

	return filepath.Join(UserConfigDir(), "categories.toml")
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// isWritableDir проверяет, можно ли создавать файлы в папке: проба создаётся
// и удаляется. Имя пробы уникально для каждого вызова, чтобы параллельные
// проверки не мешали друг другу.
func isWritableDir(dir string) bool {
	seq := probeSeq.Add(1) - 1
	probe := filepath.Join(dir, fmt.Sprintf(".ticket_classifier-probe-%d-%d", os.Getpid(), seq))
	file, err := os.OpenFile(probe, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	_ = file.Close()
	_ = os.Remove(probe)
	return true
}

var probeSeq atomic.Uint64

// UserConfigDir возвращает пользовательскую папку настроек приложения.
//
// Windows: %APPDATA%\ticket_classifier, Linux/macOS: $XDG_CONFIG_HOME или
// ~/.config/ticket_classifier.
func UserConfigDir() string {
	if runtime.GOOS == "windows" {
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			return filepath.Join(appdata, "ticket_classifier")
		}
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "ticket_classifier")
	}
	if home := os.Getenv("HOME"); home != "" {
		return filepath.Join(home, ".config", "ticket_classifier")
	}
	return "."
}

// WriteConfig записывает конфиг, создавая при необходимости родительские папки.
func WriteConfig(path, contents string) error {
	parent := filepath.Dir(path)
	if parent != "" && parent != "." {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return &AppError{Kind: ErrorIO, Err: err}
		}
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		return &AppError{Kind: ErrorIO, Err: err}
	}
	return nil
}
