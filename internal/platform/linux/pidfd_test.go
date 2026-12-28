package linux

import "testing"

func TestMatchesPIDFD(t *testing.T) {
	for _, tc := range []struct {
		info string
		want bool
	}{
		{"pos:\t0\nflags:\t02000002\nPid:\t1127\nNSpid:\t1127\t32\n", true},
		{"Pid: 1127", true},
		{"Pid:\t891\nNSpid:\t891\t1127\n", false},
		{"NSpid:\t1127\n", false},
		{"Pid:\t-1\n", false},
		{"Pid:\t0\n", false},
		{"Pid:\t1127\t25\n", false},
		{"Pid:\t1127\nPid:\t1127\n", false},
		{"", false},
	} {
		if MatchesPIDFD(tc.info, 1127) != tc.want {
			t.Errorf("unexpected PID match for %q", tc.info)
		}
	}
}
