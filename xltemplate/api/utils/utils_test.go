package utils

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

type captureHandler struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *captureHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *captureHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.records = append(h.records, r.Clone())

	return nil
}

func (h *captureHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *captureHandler) WithGroup(string) slog.Handler      { return h }

func TestStringSliceIndex(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		slice  []string
		target string
		want   int
	}{
		{name: "found at start", slice: []string{"a", "b", "c"}, target: "a", want: 0},
		{name: "found in middle", slice: []string{"a", "b", "c"}, target: "b", want: 1},
		{name: "found at end", slice: []string{"a", "b", "c"}, target: "c", want: 2},
		{name: "not found", slice: []string{"a", "b", "c"}, target: "d", want: -1},
		{name: "empty slice", slice: []string{}, target: "a", want: -1},
		{name: "nil slice", slice: nil, target: "a", want: -1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := StringSliceIndex(tc.slice, tc.target); got != tc.want {
				t.Fatalf("StringSliceIndex(%v, %q) = %d, want %d", tc.slice, tc.target, got, tc.want)
			}
		})
	}
}

func TestStringSliceContains(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		slice  []string
		target string
		want   bool
	}{
		{name: "contains element", slice: []string{"a", "b", "c"}, target: "b", want: true},
		{name: "missing element", slice: []string{"a", "b", "c"}, target: "z", want: false},
		{name: "empty slice", slice: []string{}, target: "a", want: false},
		{name: "nil slice", slice: nil, target: "a", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := StringSliceContains(tc.slice, tc.target); got != tc.want {
				t.Fatalf("StringSliceContains(%v, %q) = %v, want %v", tc.slice, tc.target, got, tc.want)
			}
		})
	}
}

func TestSameEndingSubSlice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		a    []string
		b    []string
		want bool
	}{
		{name: "matching suffix", a: []string{"a", "b", "c"}, b: []string{"b", "c"}, want: true},
		{name: "matching suffix reversed args", a: []string{"b", "c"}, b: []string{"a", "b", "c"}, want: true},
		{name: "equal slices", a: []string{"a", "b"}, b: []string{"a", "b"}, want: true},
		{name: "non-matching suffix", a: []string{"a", "b", "c"}, b: []string{"a", "b"}, want: false},
		{name: "one empty", a: []string{}, b: []string{"a"}, want: false},
		{name: "both empty", a: []string{}, b: []string{}, want: true},
		{name: "both nil", a: nil, b: nil, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := SameEndingSubSlice(tc.a, tc.b); got != tc.want {
				t.Fatalf("SameEndingSubSlice(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestErrTimeOut(t *testing.T) {
	t.Parallel()

	err := NewErrTimeOut(5*time.Second, "git fetch")
	wantMsg := "hit 5s timeout running 'git fetch'"

	if err.Error() != wantMsg {
		t.Fatalf("Error() = %q, want %q", err.Error(), wantMsg)
	}

	if !IsErrTimeout(err) {
		t.Fatal("IsErrTimeout(direct) = false, want true")
	}

	wrapped := fmt.Errorf("outer: %w", err)
	if !IsErrTimeout(wrapped) {
		t.Fatal("IsErrTimeout(wrapped) = false, want true")
	}

	if IsErrTimeout(errors.New("other error")) {
		t.Fatal("IsErrTimeout(other) = true, want false")
	}

	if IsErrTimeout(nil) {
		t.Fatal("IsErrTimeout(nil) = true, want false")
	}
}

func TestTimedCall(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		err := TimedCall("ok op", time.Second, func() error {
			return nil
		})
		if err != nil {
			t.Fatalf("TimedCall returned unexpected error: %v", err)
		}
	})

	t.Run("returns function error", func(t *testing.T) {
		t.Parallel()

		sentinel := errors.New("boom")

		err := TimedCall("failing op", time.Second, func() error {
			return sentinel
		})
		if !errors.Is(err, sentinel) {
			t.Fatalf("TimedCall error = %v, want %v", err, sentinel)
		}
	})

	t.Run("times out", func(t *testing.T) {
		t.Parallel()

		release := make(chan struct{})
		defer close(release)

		err := TimedCall("slow op", 20*time.Millisecond, func() error {
			<-release
			return nil
		})
		if !IsErrTimeout(err) {
			t.Fatalf("TimedCall error = %v, want timeout error", err)
		}

		if !strings.Contains(err.Error(), "slow op") {
			t.Fatalf("timeout error %q does not contain description", err.Error())
		}
	})
}

//nolint:paralleltest // Mutates the global slog.Default logger.
func TestNoValueScan(t *testing.T) {
	orig := slog.Default()

	t.Cleanup(func() { slog.SetDefault(orig) })

	t.Run("no matches", func(t *testing.T) {
		h := &captureHandler{}
		slog.SetDefault(slog.New(h))

		NoValueScan("line one\nline two\nline three")

		if len(h.records) != 0 {
			t.Fatalf("got %d warnings, want 0", len(h.records))
		}
	})

	t.Run("single match", func(t *testing.T) {
		h := &captureHandler{}
		slog.SetDefault(slog.New(h))

		NoValueScan("ok\ntrigger <no value> here\nok")

		if len(h.records) != 1 {
			t.Fatalf("got %d warnings, want 1", len(h.records))
		}

		attrs := recordAttrs(h.records[0])
		if attrs["line"] != int64(2) {
			t.Fatalf("line = %v, want 2", attrs["line"])
		}

		if attrs["text"] != "trigger <no value> here" {
			t.Fatalf("text = %v, want %q", attrs["text"], "trigger <no value> here")
		}
	})

	t.Run("multiple matches", func(t *testing.T) {
		h := &captureHandler{}
		slog.SetDefault(slog.New(h))

		NoValueScan("<no value>\nok\nsecond <no value>")

		if len(h.records) != 2 {
			t.Fatalf("got %d warnings, want 2", len(h.records))
		}

		first := recordAttrs(h.records[0])

		second := recordAttrs(h.records[1])
		if first["line"] != int64(1) || second["line"] != int64(3) {
			t.Fatalf("got lines %v and %v, want 1 and 3", first["line"], second["line"])
		}
	})
}

func recordAttrs(r slog.Record) map[string]any {
	out := map[string]any{}

	r.Attrs(func(a slog.Attr) bool {
		out[a.Key] = a.Value.Any()
		return true
	})

	return out
}
