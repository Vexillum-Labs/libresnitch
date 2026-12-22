package logger

import "testing"

func TestLogLevelParsing(t *testing.T) {
	tests := []struct {
		input string
		want  Level
	}{
		{"debug", LevelDebug},
		{"info", LevelInfo},
		{"warn", LevelWarn},
		{"error", LevelError},
		{"unknown", LevelInfo},
		{"", LevelInfo},
	}

	for _, tt := range tests {
		l := New(tt.input)
		if l.level != tt.want {
			t.Errorf("New(%q).level = %d, want %d", tt.input, l.level, tt.want)
		}
	}
}
