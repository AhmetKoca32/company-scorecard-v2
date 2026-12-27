package infra

import (
	"context"
	"errors"
	"testing"

	quotes "github.com/AhmetKoca32/company-scorecard-v2/internal/quotes/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/scorecard/app"
)

type totals struct {
	org string
	err error
}

func (f *totals) OpenTotal(_ context.Context, org string) (quotes.OpenTotal, error) {
	f.org = org
	return quotes.OpenTotal{TotalKurus: 500, Count: 2}, f.err
}

func TestPipelineReadsTheOpenTotal(t *testing.T) {
	f := &totals{}
	got, err := NewPipeline(f).OpenQuotes(t.Context(), "o1")
	if err != nil || got != (app.OpenQuotes{TotalKurus: 500, Count: 2}) || f.org != "o1" {
		t.Fatalf("%+v, %v for %q", got, err, f.org)
	}
	f.err = errors.New("boom")
	if _, err := NewPipeline(f).OpenQuotes(t.Context(), "o1"); !errors.Is(err, f.err) {
		t.Fatalf("a failure is passed on, got %v", err)
	}
}
