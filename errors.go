package ticketclassifier

// ErrorKind — вид ошибки ядра.
type ErrorKind int

const (
	// ErrorIO — ошибка чтения или записи файла настроек.
	ErrorIO ErrorKind = iota
	// ErrorXlsx — ошибка записи xlsx.
	ErrorXlsx
	// ErrorBadWorkbook — файл не читается как Excel или не содержит нужных колонок.
	ErrorBadWorkbook
	// ErrorConfig — ошибка конфигурации категорий.
	ErrorConfig
)

// AppError — ошибка ядра с понятным пользователю текстом и исходной причиной.
type AppError struct {
	Kind    ErrorKind
	Message string
	Err     error
}

// Error реализует error.
func (e *AppError) Error() string {
	switch e.Kind {
	case ErrorIO:
		return withPrefix("ошибка ввода-вывода", e.Message, e.Err)
	case ErrorXlsx:
		return withPrefix("ошибка записи xlsx", e.Message, e.Err)
	case ErrorConfig:
		return withPrefix("ошибка конфигурации", e.Message, e.Err)
	default:
		return e.Message
	}
}

// Unwrap возвращает исходную ошибку.
func (e *AppError) Unwrap() error {
	return e.Err
}

func withPrefix(prefix, message string, cause error) string {
	if cause != nil {
		return prefix + ": " + cause.Error()
	}
	return prefix + ": " + message
}

func badWorkbook(message string) *AppError {
	return &AppError{Kind: ErrorBadWorkbook, Message: message}
}

func badConfig(message string) *AppError {
	return &AppError{Kind: ErrorConfig, Message: message}
}

func xlsxError(err error) *AppError {
	return &AppError{Kind: ErrorXlsx, Err: err}
}
