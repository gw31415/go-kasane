package kasane

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"
)

func newEngine(t *testing.T, opts Options) *Engine {
	t.Helper()
	opts.WorkerCount = 2
	e, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.Close)
	return e
}

func keys(s *Snapshot) []string {
	var out []string
	for _, r := range s.Results {
		out = append(out, r.Key)
	}
	return out
}

func search(t *testing.T, e *Engine, q string) *Snapshot {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	s, err := e.Search(ctx, q)
	if err != nil {
		t.Fatalf("search %q: %v", q, err)
	}
	return s
}

func TestSearch(t *testing.T) {
	if v := ABIVersion(); v != 1 {
		t.Fatalf("ABI version %d", v)
	}
	e := newEngine(t, Options{})
	src, err := e.Source("words")
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	if _, err := src.Upsert(
		Item{Key: "1", Fields: []Field{Text("text", "今回の予定")}},
		Item{Key: "2", Fields: []Field{Text("text", "かんたん")}},
		Item{Key: "3", Fields: []Field{Text("text", "document", "other value")}},
	); err != nil {
		t.Fatal(err)
	}

	s := search(t, e, "kantan")
	if len(s.Results) == 0 || s.Results[0].Key != "2" || s.Results[0].Source != "words" {
		t.Fatalf("kantan: %+v", s.Results)
	}
	h := s.Results[0].Highlights
	if len(h) == 0 || h[0] != (Highlight{Field: "text", ValueIndex: 0, Start: 0, End: len("かんたん")}) {
		t.Fatalf("highlights: %+v", h)
	}

	if got := keys(search(t, e, "doc")); !slices.Equal(got, []string{"3"}) {
		t.Fatalf("doc: %v", got)
	}

	if _, err := src.Remove("3"); err != nil {
		t.Fatal(err)
	}
	if got := keys(search(t, e, "doc")); len(got) != 0 {
		t.Fatalf("doc after remove: %v", got)
	}

	if _, err := src.Replace(ReplaceAtomic, []Item{
		{Key: "2", Fields: []Field{Text("text", "かんたん")}},
		{Key: "4", Fields: []Field{Text("text", "kantan mode")}},
	}); err != nil {
		t.Fatal(err)
	}
	got := keys(search(t, e, "kantan"))
	if !slices.Contains(got, "2") || !slices.Contains(got, "4") {
		t.Fatalf("after replace: %v", got)
	}
	if got := keys(search(t, e, "yotei")); len(got) != 0 {
		t.Fatalf("replaced item still found: %v", got)
	}
}

func TestManyItemsAndConcurrentQueries(t *testing.T) {
	e := newEngine(t, Options{Expander: Literal, ResultLimit: 5})
	src, err := e.Source("bulk")
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	items := make([]Item, 10000) // more than one engine batch
	for i := range items {
		items[i] = Item{Key: strconv.Itoa(i), Fields: []Field{Text("t", "item number "+strconv.Itoa(i))}}
	}
	if _, err := src.Upsert(items...); err != nil {
		t.Fatal(err)
	}
	s := search(t, e, "number")
	if s.KnownItems != len(items) || len(s.Results) != 5 {
		t.Fatalf("known %d, results %d", s.KnownItems, len(s.Results))
	}

	// Concurrent searches: each ends complete or superseded, never wrong.
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			q := []string{"item", "number", "1234", "zzz"}[i%4]
			if _, err := e.Search(ctx, q); err != nil && !errors.Is(err, ErrSuperseded) {
				t.Errorf("%s: %v", q, err)
			}
		}()
	}
	wg.Wait()
}

func TestErrors(t *testing.T) {
	if _, err := New(Options{Expander: Migemo, Dictionary: "/nonexistent/dict"}); err == nil {
		t.Fatal("missing dictionary accepted")
	}
	e := newEngine(t, Options{})
	sub, err := e.Subscribe()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := sub.Next(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("next with a cancelled context: %v", err)
	}
	sub.Close()
	if _, err := sub.Next(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("closed subscription: %v", err)
	}
	e.Close()
	if _, err := e.SetQuery("x"); !errors.Is(err, ErrClosed) {
		t.Fatalf("closed engine: %v", err)
	}
}
