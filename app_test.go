package main

import "testing"

func TestParseMonitorTargetsAllowsHostPortLists(t *testing.T) {
	targets, err := parseMonitorTargets("host:3000,5173,8080-8081, php83:8000-8001")
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 {
		t.Fatalf("expected 2 targets, got %d", len(targets))
	}
	if targets[0].Name != "host" {
		t.Fatalf("expected host target, got %q", targets[0].Name)
	}
	assertPorts(t, targets[0].Ports, []int{3000, 5173, 8080, 8081})
	if targets[1].Name != "php83" {
		t.Fatalf("expected php83 target, got %q", targets[1].Name)
	}
	assertPorts(t, targets[1].Ports, []int{8000, 8001})
}

func TestNormalizeHostAliases(t *testing.T) {
	targets, err := parseMonitorTargets("localhost:5173, mac:3000, local:8080")
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range targets {
		if target.Name != "host" {
			t.Fatalf("expected host alias to normalize to host, got %q", target.Name)
		}
	}
}

func TestParseLsof(t *testing.T) {
	output := "p1816\ncnode\nn*:5173\np42\ncother\nn*:9999\n"
	processes := parseLsof(output, []int{5173})
	if len(processes) != 1 {
		t.Fatalf("expected 1 process, got %d", len(processes))
	}
	if processes[0].Container != "host" || processes[0].Port != 5173 || processes[0].PID != 1816 {
		t.Fatalf("unexpected process: %+v", processes[0])
	}
}

func TestLsofNamePort(t *testing.T) {
	tests := map[string]int{
		"*:5173":            5173,
		"127.0.0.1:3000":    3000,
		"[::1]:8080":        8080,
		"localhost:9090->x": 0,
	}
	for name, want := range tests {
		got, ok := lsofNamePort(name)
		if want == 0 {
			if ok {
				t.Fatalf("expected %q not to parse, got %d", name, got)
			}
			continue
		}
		if !ok || got != want {
			t.Fatalf("expected %q to parse as %d, got %d ok=%v", name, want, got, ok)
		}
	}
}

func assertPorts(t *testing.T, got []int, want []int) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("expected ports %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected ports %v, got %v", want, got)
		}
	}
}
