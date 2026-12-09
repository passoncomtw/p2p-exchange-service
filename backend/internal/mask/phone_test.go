package mask

import "testing"

func TestPhone(t *testing.T) {
	cases := map[string]string{
		"0912345678": "091****678",
		"":           "",
		"09123":      "09123",
	}
	for in, want := range cases {
		if got := Phone(in); got != want {
			t.Errorf("Phone(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNameOrPhone(t *testing.T) {
	phone := "0912345678"
	other := "0987654321"
	if got := NameOrPhone("0912345678", &phone); got != "091****678" {
		t.Errorf("same as phone: got %q", got)
	}
	if got := NameOrPhone("alice", &phone); got != "alice" {
		t.Errorf("different name: got %q", got)
	}
	if got := NameOrPhone("alice", nil); got != "alice" {
		t.Errorf("nil phone: got %q", got)
	}
	if got := NameOrPhone("0912345678", &other); got != "0912345678" {
		t.Errorf("name unrelated to phone: got %q", got)
	}
}
