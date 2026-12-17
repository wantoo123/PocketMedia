package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const stateFileName = "state.json"

type windowState struct {
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	AddrIP string `json:"addrIp,omitempty"`
}

func defaultWindowState() windowState {
	return windowState{Width: 1200, Height: 800}
}

func loadWindowState(dir string) windowState {
	st := defaultWindowState()
	data, err := os.ReadFile(filepath.Join(dir, stateFileName))
	if err != nil {
		return st
	}
	var loaded windowState
	if err := json.Unmarshal(data, &loaded); err != nil {
		return st
	}
	if loaded.Width >= 880 {
		st.Width = loaded.Width
	}
	if loaded.Height >= 620 {
		st.Height = loaded.Height
	}
	if abs(loaded.X) <= 20000 && abs(loaded.Y) <= 20000 {
		st.X, st.Y = loaded.X, loaded.Y
	}
	st.AddrIP = loaded.AddrIP
	return st
}

func saveWindowState(dir string, st windowState) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, "state-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, filepath.Join(dir, stateFileName)); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// removeStaleParts deletes interrupted .part files in data/tmp.
func removeStaleParts(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if filepath.Ext(e.Name()) == ".part" {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

var errServerNotReady = errors.New("服务尚未启动")
