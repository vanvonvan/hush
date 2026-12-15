// Package store keeps Hush's settings and records in one JSON file.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/vanvonvan/hush/internal/game"
)

// Result is one finished run.
type Result struct {
	Score   int    `json:"score"`
	Depth   int    `json:"depth"` // how many caves were cleared
	Won     bool   `json:"won"`
	Daily   bool   `json:"daily,omitempty"`
	Date    string `json:"date"`
	Seconds int    `json:"seconds"`
	Cause   string `json:"cause,omitempty"`
}

// Data is everything that is saved.
type Data struct {
	Version    int                 `json:"version"`
	Volume     float64             `json:"volume"` // 0 to 1
	Muted      bool                `json:"muted"`
	NoMusic    bool                `json:"noMusic"`
	Calm       bool                `json:"calm"` // less shaking and flashing
	Fullscreen bool                `json:"fullscreen"`
	Width      int                 `json:"width,omitempty"`
	Height     int                 `json:"height,omitempty"`
	SeenHelp   bool                `json:"seenHelp"`
	Controls   map[string][]string `json:"controls,omitempty"`
	Runs       []Result            `json:"runs,omitempty"` // the best, best first
	Played     int                 `json:"played"`
	Daily      map[string]int      `json:"daily,omitempty"` // the best score each day
	Run        *game.Run           `json:"run,omitempty"`   // a run left part way
}

const version = 1

// Keep is how many runs are kept.
const Keep = 8

// Store is the saved data and where it lives.
type Store struct {
	Data
	path string
}

// Path returns where the file is kept. HUSH_DATA overrides the folder.
func Path() (string, error) {
	if dir := os.Getenv("HUSH_DATA"); dir != "" {
		return filepath.Join(dir, "hush.json"), nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Hush", "hush.json"), nil
}

// Fresh returns a store with default settings that saves to path ("" never saves).
func Fresh(path string) *Store {
	return &Store{path: path, Data: Data{Version: version, Volume: 0.8, Daily: map[string]int{}}}
}

// Open reads the file. It always returns a usable store. A damaged file is
// set aside, not deleted, and the error says so in plain words.
func Open(path string) (*Store, error) {
	s := Fresh(path)
	if path == "" {
		return s, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		s.path = ""
		return s, fmt.Errorf("Your saved records can't be read, so nothing will be saved this time.")
	}
	if err := json.Unmarshal(raw, &s.Data); err != nil {
		s = Fresh(path)
		if os.Rename(path, path+".damaged") != nil {
			s.path = ""
		}
		return s, fmt.Errorf("Your saved records were damaged, so Hush is starting fresh. The old file was kept beside the new one.")
	}
	if s.Version > version {
		s.path = ""
		return s, fmt.Errorf("Your saved records are from a newer Hush. They won't be changed.")
	}
	s.tidy()
	return s, nil
}

// tidy mends anything out of range.
func (s *Store) tidy() {
	s.Version = version
	if !(s.Volume >= 0 && s.Volume <= 1) {
		s.Volume = 0.8
	}
	if s.Width < 0 || s.Height < 0 || s.Width > 20000 || s.Height > 20000 {
		s.Width, s.Height = 0, 0
	}
	if s.Daily == nil {
		s.Daily = map[string]int{}
	}
	sort.SliceStable(s.Runs, func(i, j int) bool { return s.Runs[i].Score > s.Runs[j].Score })
	if len(s.Runs) > Keep {
		s.Runs = s.Runs[:Keep]
	}
	if r := s.Run; r != nil {
		bad := r.Depth < 0 || r.Depth >= game.Depths || r.HP < 1 || r.HP > 9 || r.Done
		for i, n := range r.Gifts {
			bad = bad || n < 0 || n > game.Gifts[i].Max
		}
		for _, g := range r.Offer {
			bad = bad || g < 0 || g >= game.NumGifts
		}
		if bad {
			s.Run = nil
		}
	}
}

// AddRun records a finished run, and reports whether it is the best yet.
func (s *Store) AddRun(r Result) bool {
	best := len(s.Runs) == 0 || r.Score > s.Runs[0].Score
	s.Played++
	s.Runs = append(s.Runs, r)
	s.tidy()
	return best
}

// AddDaily records a day's run, and keeps the last month.
func (s *Store) AddDaily(date string, score int) bool {
	old, ok := s.Daily[date]
	if !ok || score > old {
		s.Daily[date] = score
	}
	for len(s.Daily) > 31 {
		first := ""
		for d := range s.Daily {
			if first == "" || d < first {
				first = d
			}
		}
		delete(s.Daily, first)
	}
	return !ok || score > old
}

// Save writes the file. It writes a new file and swaps it in, so a crash
// can't leave half a file behind.
func (s *Store) Save() error {
	if s.path == "" {
		return nil
	}
	raw, err := json.Marshal(s.Data)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".new"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Today is the date in the form records use.
func Today(t time.Time) string { return t.Format("2006-01-02") }
