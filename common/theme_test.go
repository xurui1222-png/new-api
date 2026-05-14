package common

import "testing"

func TestNormalizeFrontendTheme(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
		ok   bool
	}{
		{name: "default path", in: "/web/default", want: "default", ok: true},
		{name: "classic path", in: "/web/classic", want: "classic", ok: true},
		{name: "legacy default", in: "default", want: "default", ok: true},
		{name: "legacy classic", in: "classic", want: "classic", ok: true},
		{name: "invalid", in: "/web/unknown", want: "", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := NormalizeFrontendTheme(tt.in)
			if ok != tt.ok || got != tt.want {
				t.Fatalf("NormalizeFrontendTheme(%q) = (%q, %v), want (%q, %v)", tt.in, got, ok, tt.want, tt.ok)
			}
		})
	}
}
