package trim

import "testing"

func TestSection(t *testing.T) {
	got, ok := Section(345, 720, 1000)
	if !ok || got != "*0:05:45-0:12:00" {
		t.Fatalf("got %q %v", got, ok)
	}
	if _, ok := Section(0, 1000, 1000); ok {
		t.Fatal("the whole file is not a cut")
	}
	if _, ok := Section(10, 10, 100); ok {
		t.Fatal("empty range")
	}
	if _, ok := Section(-1, 20, 100); ok {
		t.Fatal("negative")
	}
}
