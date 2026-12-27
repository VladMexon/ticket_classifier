package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"ticket_classifier"
	"ticket_classifier/classifier"
)

func runTrain(args []string) error {
	fs := flag.NewFlagSet("ticket_classifier train", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Использование: ticket_classifier train [флаги] [input.xlsx]")
		fs.PrintDefaults()
	}

	defaults := classifier.DefaultTrainOptions()
	configPath := fs.String("config", "", "путь к categories.toml (по умолчанию — автопоиск или встроенные правила)")
	outputPath := fs.String("output", defaultModelFile, "путь для сохранения модели")
	epochs := fs.Int("epochs", defaults.Epochs, "число эпох обучения")
	hashBits := fs.Int("hash-bits", int(defaults.HashBits), "log2 размера хеш-пространства признаков")
	learningRate := fs.Float64("learning-rate", defaults.LearningRate, "шаг обучения AdaGrad")
	classAlpha := fs.Float64("class-weight-alpha", defaults.ClassWeightAlpha, "сглаживание весов классов (0 — без балансировки)")
	categoryColumn := fs.String("category-column", "", "колонка с готовыми метками; пусто — разметка правилами (в отчёте берётся последняя одноимённая)")
	descriptionColumn := fs.String("description-column", "Описание", "имя колонки с описанием заявки")
	contextColumns := fs.String("context-columns", "", "дополнительные колонки-контекст через запятую (например, очередь)")
	holdout := fs.Float64("holdout", 0.2, "доля validation для group split; 0 — без проверки")

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	inputPath, err := trainInputPath(fs.Args())
	if err != nil {
		return err
	}
	if *holdout < 0 || *holdout >= 1 {
		return fmt.Errorf("holdout должен быть в [0, 1), получено %v", *holdout)
	}
	if *hashBits < 0 || *hashBits > 255 {
		return fmt.Errorf("hash-bits вне диапазона: %d", *hashBits)
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		return err
	}
	examples, err := ticketclassifier.LoadTrainingExamplesWithOptions(
		inputPath,
		cfg,
		ticketclassifier.ExampleOptions{
			CategoryColumn:    *categoryColumn,
			DescriptionColumn: *descriptionColumn,
			ContextColumns:    splitColumns(*contextColumns),
		},
	)
	if err != nil {
		return err
	}
	fmt.Printf(
		"Загружено размеченных заявок: %d, категорий: %d\n",
		len(examples), uniqueLabelCount(examples),
	)

	opts := defaults
	opts.Epochs = *epochs
	opts.HashBits = uint8(*hashBits)
	opts.LearningRate = *learningRate
	opts.ClassWeightAlpha = *classAlpha

	if *holdout > 0 {
		if err := evaluateHoldout(examples, *holdout, opts); err != nil {
			return err
		}
	}

	fmt.Printf("\nОбучение итоговой модели на %d заявках (эпох=%d)...\n", len(examples), opts.Epochs)
	start := time.Now()
	model, err := classifier.Train(examples, opts)
	if err != nil {
		return err
	}
	if err := model.Save(*outputPath); err != nil {
		return err
	}

	sizeMB := 0.0
	if info, statErr := os.Stat(*outputPath); statErr == nil {
		sizeMB = float64(info.Size()) / (1024 * 1024)
	}
	fmt.Printf(
		"\nИтоговая модель обучена на %d заявках за %s\nСохранено: %s (категорий: %d, размер: %.2f МБ)\n",
		len(examples),
		time.Since(start).Round(time.Millisecond),
		*outputPath,
		len(model.Classes()),
		sizeMB,
	)
	return nil
}

func trainInputPath(args []string) (string, error) {
	if len(args) > 1 {
		return "", fmt.Errorf("слишком много аргументов: ожидается [input.xlsx]")
	}
	if len(args) == 0 {
		return "tickets.xlsx", nil
	}
	return args[0], nil
}

func uniqueLabelCount(examples []classifier.Example) int {
	labels := make(map[string]struct{})
	for _, example := range examples {
		labels[example.Label] = struct{}{}
	}
	return len(labels)
}

func evaluateHoldout(
	examples []classifier.Example,
	holdout float64,
	opts classifier.TrainOptions,
) error {
	trainExamples, validationExamples := classifier.GroupSplit(examples, holdout)
	if len(validationExamples) == 0 || len(trainExamples) == 0 {
		fmt.Println("Проверочная выборка пуста — оценка пропущена")
		return nil
	}

	fmt.Printf(
		"Обучение проверочной модели: train=%d, validation=%d, эпох=%d...\n",
		len(trainExamples), len(validationExamples), opts.Epochs,
	)
	start := time.Now()
	evalModel, err := classifier.Train(trainExamples, opts)
	if err != nil {
		return err
	}
	fmt.Printf(
		"Проверка по group split: train=%d, validation=%d, обучение %s\n",
		len(trainExamples), len(validationExamples), time.Since(start).Round(time.Millisecond),
	)
	printEvaluation(classifier.Evaluate(evalModel, validationExamples))
	return nil
}

func printEvaluation(ev classifier.Evaluation) {
	if ev.Total == 0 {
		fmt.Println("Проверочная выборка пуста")
		return
	}
	fmt.Printf(
		"Точность: %.4f (%d/%d), macro precision: %.4f, macro recall: %.4f, macro F1: %.4f\n",
		ev.Accuracy, ev.Correct, ev.Total, ev.MacroPrecision, ev.MacroRecall, ev.MacroF1,
	)
	if ev.NoFeatures > 0 {
		fmt.Printf("Без известных модели признаков: %d\n", ev.NoFeatures)
	}
	fmt.Println("Точность по уверенности модели:")
	for _, bucket := range ev.Confidence {
		if bucket.Count == 0 {
			continue
		}
		fmt.Printf(
			"  %.2f–%.2f: заявок=%5d, точность=%.4f\n",
			bucket.Lower, bucket.Upper, bucket.Count, bucket.Accuracy,
		)
	}
	fmt.Println("Метрики по категориям:")
	for _, class := range ev.Classes {
		if class.Support == 0 && class.Predicted == 0 {
			continue
		}
		fmt.Printf(
			"  %-32s support=%5d predicted=%5d correct=%5d P=%.3f R=%.3f F1=%.3f\n",
			class.Category, class.Support, class.Predicted, class.Correct,
			class.Precision, class.Recall, class.F1,
		)
	}
}
