package trim

import "testing"

func TestExactCut(t *testing.T) {
	// Asking 0:30-0:45 and getting a 24.99 s file that starts at 0:20.02: cut 9.99 s in, keep 15 s.
	from, length, ok := ExactCut(30, 45, 24.99)
	if !ok || from != 9.99 || length != 15 {
		t.Fatalf("30-45 of 24.99 → from=%v length=%v ok=%v", from, length, ok)
	}
	// 0:32-0:41 gave 10.99 s from 0:30.02: cut 1.99 s in, keep 9 s.
	if from, length, ok = ExactCut(32, 41, 10.99); !ok || from != 1.99 || length != 9 {
		t.Fatalf("32-41 of 10.99 → from=%v length=%v ok=%v", from, length, ok)
	}
	// A file that is already the range asked for is left alone, within the frame a cut can lose.
	if _, _, ok = ExactCut(30, 45, 15.2); ok {
		t.Fatal("15.2 s for a 15 s range was cut")
	}
	// Longer than the end it was told about: the length says nothing about the start.
	if _, _, ok = ExactCut(10, 20, 25); ok {
		t.Fatal("a file longer than end was cut")
	}
	// 10-20 from a 15 s file that began at 5: the cut lands dead on the range asked for.
	if from, length, ok = ExactCut(10, 20, 15); !ok || from != 5 || length != 10 {
		t.Fatalf("10-20 of 15 → from=%v length=%v ok=%v", from, length, ok)
	}
	// Nothing to cut, and no measurement.
	if _, _, ok = ExactCut(0, 30, 29.99); ok {
		t.Fatal("an exact file was cut")
	}
	if _, _, ok = ExactCut(30, 45, 0); ok {
		t.Fatal("no duration was cut")
	}
}
