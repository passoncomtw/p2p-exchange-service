package mask

import "testing"

func TestName(t *testing.T) {
	cases := map[string]string{
		"":          "",
		"王":         "*",
		"王明":        "王*",
		"王小明":       "王*明",
		"歐陽小明":      "歐**明",
		"Alice Lin": "A*******n",
	}
	for in, want := range cases {
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q, want %q", in, got, want)
		}
	}
}
