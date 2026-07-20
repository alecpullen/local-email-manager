package gmail

import (
	"strings"
	"testing"
)

func TestStripHTML(t *testing.T) {
	cases := []struct {
		name string
		html string
		want string
	}{
		{"simple paragraph", "<p>Hello world</p>", "Hello world"},
		{"nested tags", "<div><p>Line 1</p><p>Line 2</p></div>", "Line 1 Line 2"},
		{"script and style ignored", "<script>alert('x')</script><style>.x{}</style><p>Keep</p>", "Keep"},
		{"entities decoded", "<p>Tom &amp; Jerry</p>", "Tom & Jerry"},
		{"whitespace collapsed", "<p>  a   b  </p>", "a b"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := stripHTML(c.html)
			got = strings.TrimSpace(got)
			want := strings.TrimSpace(c.want)
			if got != want {
				t.Errorf("stripHTML(%q) = %q, want %q", c.html, got, want)
			}
		})
	}
}
