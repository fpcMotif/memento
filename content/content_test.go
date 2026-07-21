package content

import "testing"

func TestDialectIsMath(t *testing.T) {
	cases := []struct {
		d    Dialect
		want bool
	}{
		{Text, false},
		{Typst, true},
		{TeX, true},
	}
	for _, c := range cases {
		if got := c.d.IsMath(); got != c.want {
			t.Errorf("%s.IsMath() = %v, want %v", c.d, got, c.want)
		}
	}
}

func TestDialectString(t *testing.T) {
	cases := []struct {
		d    Dialect
		want string
	}{
		{Text, "text"},
		{Typst, "typst"},
		{TeX, "tex"},
	}
	for _, c := range cases {
		if got := c.d.String(); got != c.want {
			t.Errorf("Dialect(%d).String() = %q, want %q", c.d, got, c.want)
		}
	}
}
