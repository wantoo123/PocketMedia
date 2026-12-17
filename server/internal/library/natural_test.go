package library

import "testing"

func TestNaturalLess(t *testing.T) {
	ordered := []string{
		"1", "2", "02", "10", "a1", "a2", "a10", "B1", "b2", "z",
		"电影", "电影2", "第1集", "第2集", "第10集",
	}
	for i := 1; i < len(ordered); i++ {
		if !NaturalLess(ordered[i-1], ordered[i]) {
			t.Errorf("expected %q < %q", ordered[i-1], ordered[i])
		}
		if NaturalLess(ordered[i], ordered[i-1]) {
			t.Errorf("expected %q not < %q", ordered[i], ordered[i-1])
		}
	}
	cases := []struct {
		a, b string
		want bool
	}{
		{"a10", "a9", false},
		{"a9", "a10", true},
		{"x", "x", false},
		{"A", "a", true},
		{"a", "A", false},
		{"", "a", true},
		{"a", "", false},
	}
	for _, tc := range cases {
		if got := NaturalLess(tc.a, tc.b); got != tc.want {
			t.Errorf("NaturalLess(%q,%q)=%v want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestClassifyExt(t *testing.T) {
	cases := map[string]string{
		"mp4": Direct, "m4v": Direct, "mov": Direct, "webm": Direct,
		"mkv": Remux, "ts": Remux, "m2ts": Remux,
		"avi": Unsupported, "wmv": Unsupported, "flv": Unsupported,
	}
	for ext, want := range cases {
		if got := ClassifyExt(ext); got != want {
			t.Errorf("ClassifyExt(%q)=%q want %q", ext, got, want)
		}
	}
}
