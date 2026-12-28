package linux

import (
	"strings"
	"testing"
)

func TestBootTime(t *testing.T) {
	input := "intr " + strings.Repeat("0 ", 100000) + "\nbtime 1700000000\nprocesses 2345\n"
	if got, err := BootTime(strings.NewReader(input)); err != nil || got.Unix() != 1700000000 {
		t.Fatalf("boot timestamp after large interrupt line = %v, %v", got, err)
	}
	for _, data := range []string{"", "btime -2", "btime invalid", strings.Repeat("x", 4096) + "btime 42\n"} {
		if _, err := BootTime(strings.NewReader(data)); err == nil {
			t.Error("accepted a missing or invalid boot time")
		}
	}
}
