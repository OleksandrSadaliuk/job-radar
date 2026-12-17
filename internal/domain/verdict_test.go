package domain

import "testing"

func TestVerdictFor(t *testing.T) {
	tests := []struct {
		value int
		want  Verdict
	}{
		{0, VerdictSkip},
		{49, VerdictSkip},
		{50, VerdictMaybe},
		{79, VerdictMaybe},
		{80, VerdictStrong},
		{100, VerdictStrong},
	}
	for _, tt := range tests {
		if got := VerdictFor(tt.value); got != tt.want {
			t.Errorf("VerdictFor(%d) = %s, want %s", tt.value, got, tt.want)
		}
	}
}
