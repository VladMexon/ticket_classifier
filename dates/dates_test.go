package dates

import (
	"math"
	"testing"
	"time"
)

func dt(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
}

func TestSerialToDateTime(t *testing.T) {
	// 45000 — контрольная точка (15.03.2023).
	got, ok := SerialToDateTime(45000.0)
	if !ok || !got.Equal(dt(2023, 3, 15, 0, 0)) {
		t.Fatalf("45000 -> %v, ok=%v", got, ok)
	}

	// Реальное значение из выгрузки: 01.07.2026 00:00:41.
	got, ok = SerialToDateTime(46204.000474537)
	if !ok {
		t.Fatal("серия из выгрузки не разобрана")
	}
	if got.Year() != 2026 || got.Month() != time.July || got.Day() != 1 {
		t.Fatalf("дата серии: %v", got)
	}
	if got.Hour() != 0 || got.Minute() != 0 || got.Second() != 41 {
		t.Fatalf("время серии: %v", got)
	}
}

func TestSerialToDateTimeEarlyDates(t *testing.T) {
	got, ok := SerialToDateTime(1.0)
	if !ok || !got.Equal(dt(1900, 1, 1, 0, 0)) {
		t.Fatalf("1 -> %v, ok=%v", got, ok)
	}
	got, ok = SerialToDateTime(61.0)
	if !ok || !got.Equal(dt(1900, 3, 1, 0, 0)) {
		t.Fatalf("61 -> %v, ok=%v", got, ok)
	}
}

func TestSerialToDateTimeRejectsImplausible(t *testing.T) {
	for _, serial := range []float64{0, -5, math.NaN(), math.Inf(1), math.Inf(-1), 3_000_000} {
		if got, ok := SerialToDateTime(serial); ok {
			t.Errorf("%v -> %v, ожидался отказ", serial, got)
		}
	}
}

func TestParseText(t *testing.T) {
	got, ok := ParseText("46204.000474537")
	if !ok || !got.Equal(dt(2026, 7, 1, 0, 0).Add(41*time.Second)) {
		t.Fatalf("серия текстом: %v ok=%v", got, ok)
	}

	cases := map[string]time.Time{
		"25.06.2026 14:35:07": dt(2026, 6, 25, 14, 35).Add(7 * time.Second),
		"25.06.2026 14:35":    dt(2026, 6, 25, 14, 35),
		"25.06.2026":          dt(2026, 6, 25, 0, 0),
		"2026-06-25T09:15":    dt(2026, 6, 25, 9, 15),
		"2026-06-25":          dt(2026, 6, 25, 0, 0),
		"25/06/2026":          dt(2026, 6, 25, 0, 0),
	}
	for input, want := range cases {
		got, ok := ParseText(input)
		if !ok || !got.Equal(want) {
			t.Errorf("ParseText(%q) = %v, ok=%v; want %v", input, got, ok, want)
		}
	}

	for _, input := range []string{"   ", "нет даты"} {
		if got, ok := ParseText(input); ok {
			t.Errorf("ParseText(%q) = %v, ожидался отказ", input, got)
		}
	}
}

func TestFindDateColumn(t *testing.T) {
	headers := []string{"Номер", "Дата создания", "Время создания"}
	if got, ok := FindDateColumn(headers); !ok || got != 2 {
		t.Fatalf("FindDateColumn = %d, %v; want 2", got, ok)
	}

	fallback := []string{"Номер", "Крайний срок"}
	if got, ok := FindDateColumn(fallback); !ok || got != 1 {
		t.Fatalf("FindDateColumn = %d, %v; want 1", got, ok)
	}

	none := []string{"Номер", "Описание"}
	if got, ok := FindDateColumn(none); ok {
		t.Fatalf("FindDateColumn = %d, ожидался отказ", got)
	}
}

func TestDateFilter(t *testing.T) {
	from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	filter := DateFilter{From: &from, To: &to}

	accept := func(want bool, value *time.Time) {
		t.Helper()
		if got := filter.Accepts(value); got != want {
			t.Errorf("Accepts(%v) = %v, want %v", value, got, want)
		}
	}
	start := dt(2026, 6, 1, 0, 0)
	end := dt(2026, 6, 30, 23, 59)
	may := dt(2026, 5, 31, 23, 59)
	july := dt(2026, 7, 1, 0, 0)
	accept(true, &start)
	accept(true, &end)
	accept(false, &may)
	accept(false, &july)
	accept(false, nil)

	var empty DateFilter
	if !empty.Accepts(nil) || !empty.Accepts(&start) {
		t.Fatal("пустой фильтр должен пропускать всё")
	}
}

func TestGroupBy(t *testing.T) {
	date := dt(2026, 7, 1, 12, 0) // 1 июля 2026, среда

	if got := GroupMonth.KeyPeriod(date); got != "2026-07" {
		t.Errorf("month key = %q", got)
	}
	if got := GroupMonth.Label(date); got != "июль 2026" {
		t.Errorf("month label = %q", got)
	}
	if got := GroupWeek.KeyPeriod(date); got != "2026-W27" {
		t.Errorf("week key = %q", got)
	}
	if got := GroupWeek.Label(date); got != "29.06–05.07.2026" {
		t.Errorf("week label = %q", got)
	}
	if ParseGroupBy("week") != GroupWeek || ParseGroupBy("month") != GroupMonth ||
		ParseGroupBy("что-то") != GroupMonth || ParseGroupBy("недели") != GroupWeek {
		t.Error("ParseGroupBy неверно разбирает значения")
	}
}

func TestISODates(t *testing.T) {
	got, ok := ParseISO("2026-07-01")
	if !ok || !got.Equal(time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("ParseISO = %v, %v", got, ok)
	}
	if _, ok := ParseISO(""); ok {
		t.Error("пустая строка не должна разбираться")
	}
	if _, ok := ParseISO("01.07.2026"); ok {
		t.Error("формат интерфейса — ISO")
	}
	if ToISO(time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)) != "2026-07-01" {
		t.Error("ToISO")
	}

	filter := FilterFromISO("2026-07-01", "")
	if filter.From == nil || !filter.From.Equal(time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)) || filter.To != nil {
		t.Errorf("FilterFromISO = %+v", filter)
	}
	if !FilterFromISO("", "").IsEmpty() {
		t.Error("пустые границы должны давать пустой фильтр")
	}
}

func TestFormatDateValue(t *testing.T) {
	if got, ok := FormatDateValue("46204.000474537"); !ok || got != "01.07.2026 00:00:41" {
		t.Errorf("FormatDateValue = %q, %v", got, ok)
	}
	if got, ok := FormatDateValue("25.06.2026 14:35:07"); !ok || got != "25.06.2026 14:35:07" {
		t.Errorf("FormatDateValue = %q, %v", got, ok)
	}
	if _, ok := FormatDateValue("не дата"); ok {
		t.Error("не дата не должна форматироваться")
	}
}
