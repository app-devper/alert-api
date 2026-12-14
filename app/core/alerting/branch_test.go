package alerting

import "testing"

func TestNormalizeBranchId(t *testing.T) {
	cases := []struct{ in, want string }{
		{"B1", "B1"},
		{" B1 ", "B1"},
		{"\tB1\n", "B1"},
		{"   ", ""},
		{"b1", "b1"}, // case is kept: stored ids already match case-sensitively
	}
	for _, c := range cases {
		if got := NormalizeBranchId(c.in); got != c.want {
			t.Errorf("NormalizeBranchId(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
