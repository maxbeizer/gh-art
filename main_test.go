package main

import (
	"testing"
	"time"
)

func TestValidateImportName(t *testing.T) {
	builtin := []Artwork{{Name: "mona-lisa"}}
	tests := []struct {
		name    string
		wantErr bool
	}{
		{"my-art", false},
		{"my_art2", false},
		{"mona-lisa", true},
		{"../../escape", true},
		{"sub/dir", true},
		{`back\slash`, true},
		{"-leading-dash", true},
		{"has space", true},
		{"", true},
	}
	for _, tt := range tests {
		err := validateImportName(tt.name, builtin)
		if (err != nil) != tt.wantErr {
			t.Errorf("validateImportName(%q) error = %v, wantErr %v", tt.name, err, tt.wantErr)
		}
	}
}

func TestPauseReturnsEarlyWhenStopped(t *testing.T) {
	stopCh := make(chan struct{})
	close(stopCh)

	start := time.Now()
	pause(stopCh, 5*time.Second)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("pause took %s after stop; want an immediate return", elapsed)
	}
}
