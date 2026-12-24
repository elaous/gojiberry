package telemetry

import (
	"strings"
	"testing"
	"time"
)

func TestFormatKeepsOnlyTheShape(t *testing.T) {
	cases := []struct {
		name  Name
		typed string
		want  string
	}{
		{Number, "1,5", "form|pt-BR|0,0"},
		{Number, "123.456.789-09", "form|pt-BR|other:000.000.000?00"},
		{Date, "24/12/2026", "form|pt-BR|dd/mm/yyyy"},
	}
	for _, c := range cases {
		e := Format(c.name, "form", "pt-BR", c.typed)
		if e.Value != c.want || !e.Valid() {
			t.Errorf("%q: %q valid=%v, want %q", c.typed, e.Value, e.Valid(), c.want)
		}
	}
}

func TestFormatRefusesAnythingTyped(t *testing.T) {
	for _, v := range []string{"form|pt-BR|1,5", "form|pt-BR|maria", "form|maria|0,0", "name|pt-BR|0,0", "form|pt-BR|0,0|x", "form|pt-BR", "form"} {
		if (Event{Number, v}).Valid() {
			t.Errorf("%q was accepted", v)
		}
	}
}

func TestFormatShowsFromOneAndIsCapped(t *testing.T) {
	now := time.Date(2030, 5, 1, 12, 0, 0, 0, time.UTC)
	col := NewCollector(func() time.Time { return now })
	if err := col.SetConsent(true); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= maxFormatPerBatch+5; i++ {
		if err := col.RecordFormat(Number, "form", "en-US", strings.Repeat("9", i)+";"); err != nil {
			t.Fatal(err)
		}
	}
	if err := col.Record(Feature, "find"); err != nil {
		t.Fatal(err)
	}
	b, ok := col.Batch()
	if !ok || len(b.Counts) != maxFormatPerBatch+1 {
		t.Fatalf("%d counts", len(b.Counts))
	}
	if err := b.Validate(now); err != nil {
		t.Fatal(err)
	}
	c := NewCounters()
	c.Add(b, now)
	if got := c.Report(DefaultK); len(got) != maxFormatPerBatch {
		t.Fatalf("%d reported, want the %d format failures alone", len(got), maxFormatPerBatch)
	}
}

func TestFormatDayCapSurvivesASnapshot(t *testing.T) {
	now := time.Date(2030, 5, 1, 12, 0, 0, 0, time.UTC)
	c := NewCounters()
	for i := range maxFormatPerDay + 8 {
		e := Format(Number, "form", "en-US", strings.Repeat("9", i%36+1)+";"+strings.Repeat("9", i/36+1))
		c.Add(Batch{Day: "2030-05-01", Counts: []Count{{e.Name, e.Value, 1}}}, now)
	}
	if n := len(c.Report(1)); n != maxFormatPerDay {
		t.Fatalf("%d entries kept, want %d", n, maxFormatPerDay)
	}
	if err := NewCounters().Restore(c.Snapshot(), now); err != nil {
		t.Fatal(err)
	}
}
