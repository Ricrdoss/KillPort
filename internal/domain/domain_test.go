package domain

import (
	"testing"
	"time"
)

func TestBounds(t *testing.T) {
	for _, s := range []string{"0", "-1", "1.0", "", " 4", "+4", "2147483648"} {
		if _, err := ParsePID(s); err == nil {
			t.Error(s)
		}
		if _, err := ParsePort(s); err == nil {
			t.Error(s)
		}
	}
	if _, err := ParsePort("65536"); err == nil {
		t.Fatal("port overflow")
	}
	if p, err := ParsePort("65535"); err != nil || p != 65535 {
		t.Fatal(p, err)
	}
	if p, err := ParsePID("2147483647"); err != nil || p != 2147483647 {
		t.Fatal(p, err)
	}
}

func TestEndpoint(t *testing.T) {
	for in, want := range map[string]string{"::ffff:7f00:1": "[::ffff:127.0.0.1]:80", "0.0.0.0": "0.0.0.0:80", "0:0:0:0:0:0:0:1": "[::1]:80", "fe80::1%3": "[fe80::1%3]:80"} {
		e, err := (Endpoint{Address: in}).Normalize()
		if err != nil || e.HostPort(80) != want {
			t.Error(e, err)
		}
	}
}

func TestSearchSortDisplay(t *testing.T) {
	p := ProcessInfo{Name: "node", Command: "npm start", CWD: "/dev/project/app", Git: GitInfo{Root: "/dev/project", Branch: "main"}}
	row := Listener{Port: 3000, PID: 42, Process: p}
	for _, q := range []string{"3000", "42", "NoDe", "START", "app", "project", "main"} {
		if !row.Matches(q) {
			t.Error(q)
		}
	}
	rows := []Listener{row, {Port: 3000, PID: 10}, {Port: 80, PID: 43}}
	Sort(rows, "port")
	if rows[0].PID != 43 || rows[1].PID != 10 || p.Project() != "project (main)" || row.Matches("absent") {
		t.Fatal(rows)
	}
	if FormatMemory(512<<10) != "512 KB" || FormatMemory(42<<20) != "42 MB" || FormatMemory(1288490189) != "1.2 GB" || FormatMemory(0) != "—" {
		t.Error("memory")
	}
	if FormatUptime(72*time.Hour) != "3d" || FormatUptime(0) != "—" || FormatUptime(245*time.Second) != "4m" {
		t.Error("uptime")
	}
	if SafeText("a\x1b\n\u009b\u202e") != "a����" {
		t.Error("unsafe output")
	}
}
