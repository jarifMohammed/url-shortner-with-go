package base62

import (
	"strings"
	"testing"
)

func TestGenerateReturnsRequestedLengthAndCharset(t *testing.T) {
	t.Parallel()

	got := Generate(24)
	if len(got) != 24 {
		t.Fatalf("expected length 24, got %d", len(got))
	}

	if strings.Trim(got, charset) != "" {
		t.Fatalf("generated string contains invalid characters: %q", got)
	}
}

func TestGenerateZeroLength(t *testing.T) {
	t.Parallel()

	if got := Generate(0); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
}

func TestGenerateProducesHighUniqueness(t *testing.T) {
	t.Parallel()

	const samples = 256
	seen := make(map[string]struct{}, samples)
	for i := 0; i < samples; i++ {
		code := Generate(8)
		if _, exists := seen[code]; exists {
			t.Fatalf("unexpected collision for 8-char base62 code: %q", code)
		}
		seen[code] = struct{}{}
	}
}

func BenchmarkGenerate(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = Generate(6)
	}
}
