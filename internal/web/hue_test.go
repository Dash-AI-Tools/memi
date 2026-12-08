package web

import "testing"

func TestTypeHue(t *testing.T) {
	for key, want := range map[string]string{
		"expense": "lime", "debt": "orange", "event": "blue", "reminder": "blue",
		"task": "blue", "goal": "pink", "note": "lavender", "": "",
	} {
		if got := typeHue(key); got != want {
			t.Errorf("typeHue(%q) = %q, want %q", key, got, want)
		}
	}
	if got := typeHue("groceries_list"); got != "" {
		t.Errorf("custom types take no hue, got %q", got)
	}
}

func TestViewHue(t *testing.T) {
	cases := []struct {
		types []string
		want  string
	}{
		{nil, ""},
		{[]string{"expense"}, "lime"},
		{[]string{"event", "reminder", "task"}, "blue"},
		{[]string{"expense", "debt"}, ""},
	}
	for _, c := range cases {
		if got := viewHue(c.types); got != c.want {
			t.Errorf("viewHue(%v) = %q, want %q", c.types, got, c.want)
		}
	}
}

func TestNounPlural(t *testing.T) {
	for in, want := range map[string]string{"entry": "entries", "expense": "expenses", "day": "days", "box": "boxes", "pet vet visit": "pet vet visits"} {
		if got := nounPlural(in); got != want {
			t.Errorf("nounPlural(%q) = %q, want %q", in, got, want)
		}
	}
}
