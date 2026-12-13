package fold

import "testing"

func TestString(t *testing.T) {
	for in, want := range map[string]string{
		"Caffè Roma":       "caffe roma",
		"CAFFÈ":            "caffe",
		"ÉTÉ":              "ete",
		"Più tardi":        "piu tardi",
		"Crème brûlée":     "creme brulee",
		"Año Niño":         "ano nino",
		"Straße Müller":    "straße muller",
		"Sconto 50%_extra": "sconto 50%_extra",
		"":                 "",
		// Already decomposed: e + combining grave accent.
		"Caffè": "caffe",
	} {
		if got := String(in); got != want {
			t.Errorf("String(%q) = %q, want %q", in, got, want)
		}
	}
}
