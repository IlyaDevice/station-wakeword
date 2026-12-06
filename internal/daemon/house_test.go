package daemon

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"wakeword/internal/kws"
)

func TestHouseRecording(t *testing.T) {
	d := newTestDaemon(t)
	dir := d.wordDir("петра")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "name.txt"), []byte("Петра"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := d.startHouse("петра", 60); err == nil {
		t.Fatal("started without audio")
	}
	feed := func(secs int) {
		chunk := make([]int16, kws.SampleRate/10)
		for i := range chunk {
			chunk[i] = int16(i % 7)
		}
		for range secs * 10 {
			d.onAudio(chunk)
		}
	}
	feed(1)
	if err := d.startHouse("нет", 60); err == nil {
		t.Fatal("started for a missing word")
	}
	if err := d.startHouse("петра", 60); err != nil {
		t.Fatal(err)
	}
	if err := d.startHouse("петра", 60); err == nil {
		t.Fatal("second recording started")
	}
	if _, err := d.startEnroll("Другое"); err == nil {
		t.Fatal("enrolment started during a house recording")
	}
	d.mu.Lock()
	paused := d.paused
	d.mu.Unlock()
	if paused != 1 {
		t.Fatalf("paused = %d during recording, want 1", paused)
	}
	feed(40)
	if v := d.state().House; v == nil || v.Secs < 39 || v.Want != 60 {
		t.Fatalf("house state = %+v", v)
	}
	if err := d.stopHouse(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for d.state().House != nil {
		if time.Now().After(deadline) {
			t.Fatal("recording did not stop")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if p := housePaths(dir); len(p) != 1 {
		t.Fatalf("saved %v", p)
	}
	if s := houseSecs(dir); s < 39 || s > 41 {
		t.Fatalf("house secs = %.1f, want ~40", s)
	}
	got, err := readHouse(dir)
	if err != nil || len(got) != 1 || len(got[0]) < 39*kws.SampleRate {
		t.Fatalf("readHouse: %d recordings, %v", len(got), err)
	}
	d.mu.Lock()
	paused = d.paused
	d.mu.Unlock()
	if paused != 0 {
		t.Fatalf("paused = %d after recording, want 0", paused)
	}

	// A recording shorter than houseMinSecs is dropped.
	if err := d.startHouse("петра", 60); err != nil {
		t.Fatal(err)
	}
	feed(5)
	d.stopHouse()
	for d.state().House != nil {
		time.Sleep(10 * time.Millisecond)
	}
	if p := housePaths(dir); len(p) != 1 {
		t.Fatalf("short recording saved: %v", p)
	}
	if err := d.deleteHouse("петра"); err != nil || houseSecs(dir) != 0 {
		t.Fatalf("delete: %v, %.0f s left", err, houseSecs(dir))
	}
}
