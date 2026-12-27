// Команда ticket_classifier — консольный интерфейс приложения «Классификатор заявок».
//
// Основной режим классифицирует xlsx правилами categories.toml. Если рядом
// есть обученная модель (по умолчанию classifier.model), включается гибридная
// схема «правила + модель». Обучение модели — подкоманда train.
package main

import (
	"fmt"
	"os"

	"ticket_classifier"
	"ticket_classifier/categories"
)

const defaultModelFile = "classifier.model"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 {
		switch args[0] {
		case "train":
			return runTrain(args[1:])
		case "classify":
			return runClassify(args[1:])
		}
	}
	return runClassify(args)
}

func loadConfig(configPath string) (*categories.Config, error) {
	if configPath != "" {
		return categories.FromFile(configPath)
	}
	path := ticketclassifier.DefaultConfigPath()
	if _, err := os.Stat(path); err != nil {
		fmt.Fprintf(os.Stderr, "Конфиг %s не найден, используются встроенные правила\n", path)
		return ticketclassifier.DefaultConfig(), nil
	}
	return categories.FromFile(path)
}
