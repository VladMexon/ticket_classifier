# Классификатор заявок · `ticket_classifier`

[![CI](https://github.com/VladMexon/ticket_classifier/actions/workflows/ci.yml/badge.svg)](https://github.com/VladMexon/ticket_classifier/actions/workflows/ci.yml)

Настольное приложение на **Go + Wails v3** и консольная утилита для автоматического распределения заявок service desk по категориям.

Читает выгрузки Excel (`.xlsx`, `.xlsm`), классифицирует каждую заявку по правилам из `categories.toml` и — при наличии обученной модели — применяет гибридный режим **«правила + статистическая модель»**. Всё работает локально, без внешних API и сервисов.

## Возможности

- **Правила категорий** — взвешенные ключевые слова, приоритеты, исключения и объединение повторов.
- **Гибридный режим на чистом Go** — TF-IDF по словам, биграммам и символьным n-граммам + разреженная линейная модель, обученная AdaGrad.
- **Настраиваемые колонки** — колонка описания, колонка очереди (`Рабочая группа исполнителя` по умолчанию) и дополнительные колонки-контекст.
- **Настольный интерфейс** — загрузка файлов drag-and-drop, таблица с поиском и фильтрами, пагинация, графики, отчёт по периодам дат.
- **Редактор категорий** — изменение правил, весов, приоритетов и исключений прямо в приложении.
- **Обучение модели из GUI или CLI** — порог уверенности по умолчанию `0.60`, margin `0.10`.
- **Excel-отчёт** — листы «Данные» и «Статистика», сводные таблицы и диаграммы.
- **Кроссплатформенность** — сборки для Linux, Windows и macOS в GitHub Actions.

## Быстрый старт

### Готовые сборки

Скачайте архив для своей ОС со вкладки [Releases](https://github.com/VladMexon/ticket_classifier/releases).

В архиве:

- `ticket_classifier` / `ticket_classifier.exe` — настольное приложение;
- `ticket_classifier-cli` / `ticket_classifier-cli.exe` — консольная версия;
- `categories.toml` — правила классификации;
- `docs/user-guide.md`, `docs/user-guide.docx` — руководство пользователя.

Требования:

- **Windows 10/11** — Microsoft Edge WebView2 Runtime;
- **Linux** — WebKitGTK 6.0: `sudo dnf install webkitgtk6.0` (Fedora) или соответствующий пакет вашего дистрибутива;
- **macOS** — встроенный WebKit (сборка под Intel, на Apple Silicon запускается через Rosetta 2).

### CLI

```bash
# классифицировать файл; при наличии classifier.model включится гибрид
go run ./cmd/ticket_classifier tickets.xlsx classified_tickets.xlsx
```

Без аргументов используются `tickets.xlsx` и `classified_tickets.xlsx`. Полезные флаги:

```text
-rules-only                 только правила, без модели
-model classifier.model     путь к модели
-threshold 0.6              порог уверенности модели
-margin 0.1                 минимальный отрыв от второго класса
-description-column Описание
-context-columns "Рабочая группа исполнителя,Услуга"
-config categories.toml
```

Обучение модели:

```bash
go run ./cmd/ticket_classifier train tickets.xlsx
```

Основные флаги `train`: `-output classifier.model`, `-epochs 10`, `-holdout 0.2`, `-description-column`, `-context-columns`, `-category-column`, `-config`. Полная справка — `go run ./cmd/ticket_classifier -h` и `go run ./cmd/ticket_classifier train -h`.

### Настольное приложение из исходников

Нужны Go 1.26+, Node.js 22+ и Wails CLI v3:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0

cd gui/frontend
npm ci
npm run build
cd ../..

WAILS_EXP_USE_WAKE=1 CGO_ENABLED=0 wails3 build -tags purego
```

На Linux без GTK/WebKit dev-пакетов можно собрать напрямую:

```bash
CGO_ENABLED=0 go build -tags production,purego -o ticket_classifier ./gui
```

## Как это работает

1. **Правила.** Описание заявки нормализуется и сопоставляется с `categories.toml`. Побеждает категория с большим весом; при равенстве — с меньшим числом `priority`. Колонка очереди и дополнительные контекстные колонки подключаются, если описание не дало совпадения. Срабатывание исключения категории запрещает ей победить.
2. **Модель.** Если описание не дало совпадений правил, либо у правил ничья, модель может принять решение при уверенности не ниже `threshold` и отрыве от второго класса не ниже `margin`. Категория должна существовать в текущем `categories.toml` и не нарушать её исключения.
3. **Ручной разбор.** Если ни правила, ни модель не приняли уверенного решения, заявка получает категорию «Не классифицировано».

Модель обучается на заявках, размеченных правилами (или на готовых метках из `-category-column`), включая описание и контекстные колонки. После существенных изменений `categories.toml` модель желательно переобучить.

Подробное описание интерфейса, настроек, форматов отчёта и решения проблем — в [руководстве пользователя](docs/user-guide.md) (DOCX-версия: [docs/user-guide.docx](docs/user-guide.docx)).

## Файлы и настройки

Приложение ищет `categories.toml` в порядке:

1. рядом с исполняемым файлом (portable-режим);
2. в текущей папке;
3. в папке исполняемого файла, если она доступна для записи;
4. в пользовательской папке конфигурации:
   - Windows: `%APPDATA%\ticket_classifier`;
   - Linux и macOS: `$XDG_CONFIG_HOME/ticket_classifier` или `~/.config/ticket_classifier`.

Основные файлы:

| Файл | Назначение |
| --- | --- |
| `categories.toml` | правила категорий и ключевых слов |
| `classifier.model` | обученная модель (необязательно) |
| `settings.json` | настройки GUI: колонки, очередь, гибридный режим, обучение |
| `categories.default.toml` | эталон для сброса правил |

Если `categories.toml` не найден, используются встроенные в бинарник правила.

## Структура проекта

```text
.
├── cmd/ticket_classifier/   CLI: классификация и обучение
├── categories/              разбор правил, нормализация, автомат Ахо–Корасик
├── classifier/              модель, обучение, оценка, гибридная логика
├── dates/                   разбор дат и группировка периодов
├── gui/                     Wails v3-приложение и Go-сервис
│   └── frontend/            TypeScript/Vite-интерфейс
├── docs/                    руководство пользователя (MD и DOCX)
├── .github/workflows/       CI и сборка GitHub Releases
├── categories.toml          стандартные правила (встраиваются в бинарник)
├── classify.go, report.go   классификация и Excel-отчёт
└── xlsx_reader.go           быстрый OOXML-читатель с резервом на Excelize
```

## Разработка и проверки

```bash
# форматирование и статические проверки
gofmt -l .
CGO_ENABLED=0 go vet -tags purego ./...
CGO_ENABLED=0 go test -tags purego -count=1 ./...

# фронтенд
cd gui/frontend
npm ci
npm run build
```

Если меняются методы `AppService` в `gui/`, обновите TypeScript-биндинги:

```bash
CGO_ENABLED=0 wails3 generate bindings -dir . -d gui/frontend/bindings -ts -i -f "-tags purego" ./gui
```

CI проверяет форматирование, тесты, сборку фронтенда и собирает приложение под Linux, Windows и macOS. Пуш тега вида `v*` запускает сборку и публикацию GitHub Release.
