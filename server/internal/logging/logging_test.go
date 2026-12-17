package logging

import (
	"os"
	"strings"
	"testing"
)

func TestRingBuffer(t *testing.T) {
	r := &ringBuffer{max: 3}
	for _, line := range []string{"a", "b", "c", "d", "e"} {
		_, _ = r.Write([]byte(line + "\n"))
	}
	got := r.Recent(2)
	if len(got) != 2 || got[0] != "d" || got[1] != "e" {
		t.Fatalf("recent = %v", got)
	}
	all := r.Recent(10)
	if len(all) != 3 || all[0] != "c" || all[2] != "e" {
		t.Fatalf("all = %v", all)
	}
}

func TestOpenWritesAndRedacts(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(Options{Dir: dir, Level: "debug", MaxSizeMB: 1, MaxBackups: 3})
	if err != nil {
		t.Fatal(err)
	}
	l.Debug("debug line")
	l.Info("ready", "token", "super-secret", "port", 7788)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "debug line") {
		t.Fatalf("debug line missing: %s", text)
	}
	if strings.Contains(text, "super-secret") {
		t.Fatalf("token was not redacted: %s", text)
	}
	if !strings.Contains(text, "[redacted]") {
		t.Fatalf("redaction marker missing: %s", text)
	}
	recent := l.Recent(10)
	if len(recent) < 2 || !strings.Contains(recent[len(recent)-1], "ready") {
		t.Fatalf("recent = %v", recent)
	}
}

func TestRollingWriterRotatesBySize(t *testing.T) {
	dir := t.TempDir()
	w, err := newRollingWriter(dir, 200, 3)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		if _, err := w.Write([]byte(strings.Repeat("x", 60) + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var logs []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), filePrefix) && strings.HasSuffix(e.Name(), ".log") {
			logs = append(logs, e.Name())
		}
	}
	if len(logs) == 0 || len(logs) > 3 {
		t.Fatalf("rotated files = %v", logs)
	}
}
