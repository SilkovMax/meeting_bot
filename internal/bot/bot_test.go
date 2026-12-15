package bot

import "testing"

func TestParseCommand(t *testing.T) {
	cases := []struct {
		in   string
		name string
		arg  string
	}{
		{"/start", "start", ""},
		{"list", "list", ""},
		{"/status 5", "status", "5"},
		{"/find budget", "find", "budget"},
		{"/chat 5 what was decided", "chat", "5 what was decided"},
		{"/start@mybot", "start", ""},
		{"  /GET 7  ", "get", "7"},
	}
	for _, c := range cases {
		name, arg := parseCommand(c.in)
		if name != c.name || arg != c.arg {
			t.Fatalf("parseCommand(%q) = (%q,%q), want (%q,%q)", c.in, name, arg, c.name, c.arg)
		}
	}
}
