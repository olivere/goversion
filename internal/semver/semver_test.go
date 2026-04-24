package semver

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		in      string
		want    Version
		wantErr bool
	}{
		{in: "go1.22", want: Version{Major: 1, Minor: 22}},
		{in: "go1.24.0", want: Version{Major: 1, Minor: 24, Patch: 0}},
		{in: "go1.24.2", want: Version{Major: 1, Minor: 24, Patch: 2}},
		{in: "go1.24rc1", want: Version{Major: 1, Minor: 24, Pre: "rc1"}},
		{in: "go1.24beta1", want: Version{Major: 1, Minor: 24, Pre: "beta1"}},
		{in: "go1.24.0rc1", want: Version{Major: 1, Minor: 24, Patch: 0, Pre: "rc1"}},
		{in: "go2.0.0", want: Version{Major: 2, Minor: 0, Patch: 0}},

		// Errors.
		{in: "", wantErr: true},
		{in: "1.24.2", wantErr: true}, // missing "go" prefix
		{in: "go", wantErr: true},     // empty after prefix
		{in: "go1", wantErr: true},    // missing minor
		{in: "go1.x", wantErr: true},  // non-numeric
		{in: "go-1.2", wantErr: true}, // negative-looking
		{in: "go1.2.3.4", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := Parse(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Parse(%q) err = %v, wantErr = %v", tt.in, err, tt.wantErr)
			}
			if err != nil {
				if !errors.Is(err, ErrInvalid) {
					t.Errorf("Parse(%q) error = %v, want errors.Is(err, ErrInvalid)", tt.in, err)
				}
				return
			}
			if got != tt.want {
				t.Errorf("Parse(%q) = %+v, want %+v", tt.in, got, tt.want)
			}
		})
	}
}

func TestLess(t *testing.T) {
	tests := []struct {
		a, b string
		less bool
	}{
		{"go1.22", "go1.23", true},
		{"go1.23", "go1.22", false},
		{"go1.24.0", "go1.24.1", true},
		{"go1.24.2", "go1.24.10", true},
		{"go1.24", "go1.24.0", false}, // 1.24 == 1.24.0 → not less
		{"go1.24.0", "go1.24", false},
		{"go1.24rc1", "go1.24", true}, // pre-release < final
		{"go1.24", "go1.24rc1", false},
		{"go1.24beta1", "go1.24rc1", true},
		{"go1.24rc1", "go1.24rc2", true},
		{"go1.24rc1", "go1.24rc1", false}, // equal
		{"go1.24.2", "go2.0.0", true},
	}

	for _, tt := range tests {
		t.Run(tt.a+"_vs_"+tt.b, func(t *testing.T) {
			a, err := Parse(tt.a)
			if err != nil {
				t.Fatalf("Parse(%q) failed: %v", tt.a, err)
			}
			b, err := Parse(tt.b)
			if err != nil {
				t.Fatalf("Parse(%q) failed: %v", tt.b, err)
			}
			if got := a.Less(b); got != tt.less {
				t.Errorf("(%s).Less(%s) = %v, want %v", tt.a, tt.b, got, tt.less)
			}
		})
	}
}

func TestString(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"go1.22", "go1.22"},
		{"go1.24.0", "go1.24"}, // patch 0 elided — same as upstream
		{"go1.24.2", "go1.24.2"},
		{"go1.24rc1", "go1.24rc1"},
		{"go1.24.0rc1", "go1.24rc1"},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			v, err := Parse(tt.in)
			if err != nil {
				t.Fatalf("Parse(%q) failed: %v", tt.in, err)
			}
			if got := v.String(); got != tt.want {
				t.Errorf("Parse(%q).String() = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
