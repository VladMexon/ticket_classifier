package classifier

import "sync"

// Model — обученный линейный классификатор. Поля намеренно скрыты:
// снаружи доступны Predict, Save и Classes.
type Model struct {
	formatVersion int
	spec          vectorizerSpec
	labels        []string
	idf           []float32
	weights       []float32 // feature-major: weights[feature*len(labels)+class]
	bias          []float32
	pool          sync.Pool // переиспользуемые буферы инференса
}

// Prediction — результат работы модели.
type Prediction struct {
	Category   string
	Confidence float32 // вероятность лучшего класса
	Margin     float32 // отрыв вероятности лучшего класса от второго
}

// Classes возвращает копию списка категорий модели.
func (m *Model) Classes() []string {
	if m == nil {
		return nil
	}
	return append([]string(nil), m.labels...)
}

// Predict возвращает наиболее вероятную категорию и уверенность модели.
// Пустая категория и нулевая уверенность означают, что в тексте не найдено
// ни одного известного модели признака.
func (m *Model) Predict(text string) Prediction {
	if m == nil || len(m.labels) == 0 {
		return Prediction{}
	}
	p := m.acquirePredictor()
	defer m.pool.Put(p)
	return p.predict(text)
}

func (m *Model) acquirePredictor() *predictor {
	if value, ok := m.pool.Get().(*predictor); ok && value != nil {
		return value
	}
	return newPredictor(m)
}
