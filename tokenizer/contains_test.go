package tokenizer

import (
	"fmt"
	"strings"
	"testing"
)

func referenceContainsAll(line string, queryTokens []string) bool {
	if len(queryTokens) == 0 {
		return true
	}
	set := make(map[string]struct{})
	for _, tok := range Tokenize(line) {
		set[tok] = struct{}{}
	}
	for _, qt := range queryTokens {
		if _, ok := set[qt]; !ok {
			return false
		}
	}
	return true
}

func TestContainsAllTokensEdgeCases(t *testing.T) {
	// Build 64 and 65 distinct tokens
	tokens64 := make([]string, 64)
	for i := range tokens64 {
		tokens64[i] = fmt.Sprintf("tok%02d", i)
	}
	line64 := strings.Join(tokens64, " ")

	tokens65 := append(append([]string(nil), tokens64...), "tok64")
	line65 := strings.Join(tokens65, " ")

	tests := []struct {
		name        string
		line        string
		queryTokens []string
		want        bool
	}{
		{
			name:        "empty query tokens",
			line:        "INFO hello world",
			queryTokens: nil,
			want:        true,
		},
		{
			name:        "empty string token in query",
			line:        "INFO hello world",
			queryTokens: []string{""},
			want:        false,
		},
		{
			name:        "duplicate query tokens",
			line:        "ERROR payment timeout",
			queryTokens: []string{"error", "error", "timeout"},
			want:        true,
		},
		{
			name:        "uppercase in line",
			line:        "ERROR PaymentService TIMEOUT_99",
			queryTokens: []string{"error", "paymentservice", "timeout", "99"},
			want:        true,
		},
		{
			name:        "non-ASCII bytes act as delimiters",
			line:        "café—error🔥timeout",
			queryTokens: []string{"caf", "error", "timeout"},
			want:        true,
		},
		{
			name:        "exactly 64 tokens match",
			line:        line64,
			queryTokens: tokens64,
			want:        true,
		},
		{
			name:        "exactly 64 tokens missing last",
			line:        strings.Join(tokens64[:63], " "),
			queryTokens: tokens64,
			want:        false,
		},
		{
			name:        "65 tokens fallback match",
			line:        line65,
			queryTokens: tokens65,
			want:        true,
		},
		{
			name:        "65 tokens fallback missing last",
			line:        line64,
			queryTokens: tokens65,
			want:        false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ContainsAllTokens(tc.line, tc.queryTokens)
			if got != tc.want {
				t.Fatalf("ContainsAllTokens() = %v, want %v", got, tc.want)
			}
			ref := referenceContainsAll(tc.line, tc.queryTokens)
			if got != ref {
				t.Fatalf("mismatch vs reference: ContainsAllTokens=%v, reference=%v", got, ref)
			}
		})
	}
}

func TestContainsAllTokensZeroAllocs(t *testing.T) {
	line := "1700000000000 INFO service=payment action=checkout status=error request=12345 trace_id=tr-000000012345"
	queryTokens := []string{"error", "payment", "12345"}

	allocs := testing.AllocsPerRun(1000, func() {
		if !ContainsAllTokens(line, queryTokens) {
			t.Fatal("expected match")
		}
	})

	if allocs != 0 {
		t.Fatalf("expected 0 allocs/op, got %v", allocs)
	}
}

func FuzzContainsAllTokens(f *testing.F) {
	f.Add("1700000000000 ERROR payment timeout", "error timeout")
	f.Add("café—error🔥timeout", "error")
	f.Add("", "")
	f.Add("UPPERCASE_123", "uppercase 123")

	f.Fuzz(func(t *testing.T, line string, query string) {
		queryTokens := Tokenize(query)
		got := ContainsAllTokens(line, queryTokens)
		want := referenceContainsAll(line, queryTokens)
		if got != want {
			t.Fatalf("mismatch for line=%q query=%q (tokens=%q): got %v, want %v",
				line, query, queryTokens, got, want)
		}
	})
}
