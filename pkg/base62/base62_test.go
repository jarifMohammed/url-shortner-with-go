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
