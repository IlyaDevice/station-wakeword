package daemon

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"time"

	"wakeword/internal/kws"
	"wakeword/internal/wav"
)

// House sounds: a long recording of everyday home life for one word,
// used as negatives when it is trained. It runs in the background (the
// page may be closed), with detection paused so the station does not
// answer the noise it is recording.
const (
	houseMinSecs   = 30
	houseMaxSecs   = 10 * 60
	houseTrainSecs = 30 * 60 // newest recordings used per training
)

// houseRec is a house recording in progress.
type houseRec struct {
	Word    string
	Name    string
	Started time.Time
	c       *capture
	stop    chan struct{}
}

// houseView is the recording state shown in the UI.
type houseView struct {
	Word string  `json:"word"`
	Name string  `json:"name"`
	Secs float64 `json:"secs"`
	Want float64 `json:"want"`
}

func housePaths(dir string) []string {
	p, _ := filepath.Glob(filepath.Join(dir, "house-*.wav"))
	sort.Strings(p) // house-<unix>.wav: oldest first
	return p
}

// houseSecs is the length of a word's saved house recordings.
func houseSecs(dir string) float64 {
	var n int64
	for _, p := range housePaths(dir) {
		if fi, err := os.Stat(p); err == nil {
			n += max(0, fi.Size()-44) // 16-bit mono after the header
		}
	}
	return float64(n) / 2 / kws.SampleRate
}

// readHouse loads the newest house recordings, up to houseTrainSecs.
func readHouse(dir string) ([][]int16, error) {
	paths := housePaths(dir)
	var out [][]int16
	total := 0
	for i := len(paths) - 1; i >= 0 && total < houseTrainSecs*kws.SampleRate; i-- {
		pcm, err := wav.ReadFile(paths[i], kws.SampleRate)
		if err != nil {
			return nil, err
		}
		out = append(out, pcm)
		total += len(pcm)
	}
	return out, nil
}

func (d *Daemon) startHouse(id string, secs float64) error {
	dir := d.wordDir(id)
	name, err := os.ReadFile(filepath.Join(dir, "name.txt"))
	if err != nil || wordID(id) != id {
		return errors.New("нет такого слова")
	}
	secs = min(max(secs, houseMinSecs), houseMaxSecs)
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.house != nil:
		return errors.New("запись звуков дома уже идёт")
	case d.enroll != nil:
		return errors.New("идёт запись слова — сначала закончите её")
	case d.capture != nil:
		return errBusy
	case !d.audioOK:
		return errors.New("нет звука со станции: " + d.audioErr)
	}
	c := &capture{want: int(secs * kws.SampleRate), done: make(chan struct{})}
	h := &houseRec{Word: id, Name: string(name), Started: time.Now(), c: c, stop: make(chan struct{})}
	d.capture, d.house = c, h
	d.paused++
	go d.waitHouse(h)
	return nil
}

// stopHouse ends the recording early, keeping what was recorded.
func (d *Daemon) stopHouse() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.house == nil {
		return errors.New("запись не идёт")
	}
	select {
	case <-d.house.stop:
	default:
		close(d.house.stop)
	}
	return nil
}

func (d *Daemon) waitHouse(h *houseRec) {
	select {
	case <-h.c.done:
	case <-h.stop:
	}
	d.mu.Lock()
	if d.capture == h.c {
		d.capture = nil
	}
	pcm := h.c.buf[:min(len(h.c.buf), h.c.want)]
	d.paused--
	d.mu.Unlock()
	// d.house stays set until the file is written, so the UI shows the
	// recording's length only once it is saved.
	defer func() {
		d.mu.Lock()
		d.house = nil
		d.mu.Unlock()
	}()

	if len(pcm) < houseMinSecs*kws.SampleRate {
		log.Printf("house %s: %.0fs is too short, not saved", h.Word, float64(len(pcm))/kws.SampleRate)
		return
	}
	p := filepath.Join(d.wordDir(h.Word), fmt.Sprintf("house-%d.wav", h.Started.Unix()))
	if err := wav.WriteFile(p, pcm, kws.SampleRate); err != nil {
		log.Printf("house %s: %v", h.Word, err)
		return
	}
	log.Printf("house %s: saved %.0fs (%.1f dBFS)", h.Word, float64(len(pcm))/kws.SampleRate, dbfs(pcm))
}

// deleteHouse removes a word's house recordings.
func (d *Daemon) deleteHouse(id string) error {
	if wordID(id) != id {
		return errors.New("bad id")
	}
	for _, p := range housePaths(d.wordDir(id)) {
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	return nil
}
