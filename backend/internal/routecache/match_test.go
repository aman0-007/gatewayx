package routecache

import "testing"

func TestMatchLongestPrefix(t *testing.T) {
	rs := []Route{
		{ID: "a", PathPrefix: "/funds", IsActive: true},
		{ID: "b", PathPrefix: "/funds/v2", IsActive: true},
		{ID: "c", PathPrefix: "/fund", IsActive: true},
		{ID: "d", PathPrefix: "/funds/v2/admin", IsActive: false},
	}
	cases := []struct{ path, id, rest string }{
		{"/funds/nav", "a", "/nav"},
		{"/funds/v2/nav", "b", "/nav"},
		{"/funds/v2", "b", "/"},
		{"/funds", "a", "/"},
		{"/funds/v2/admin/x", "b", "/admin/x"}, // inactive longer route is skipped
		{"/fund/x", "c", "/x"},
		{"/fundsX/x", "", ""}, // not on a segment boundary
		{"/other", "", ""},
	}
	for _, c := range cases {
		r, rest, ok := Match(rs, c.path)
		if c.id == "" {
			if ok {
				t.Errorf("%s: unexpected match %s", c.path, r.ID)
			}
			continue
		}
		if !ok || r.ID != c.id || rest != c.rest {
			t.Errorf("%s: got %s %q %v want %s %q", c.path, r.ID, rest, ok, c.id, c.rest)
		}
	}
}
