package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"

	"github.com/oneo-dev/neohm/source/locales"
	"go.yaml.in/yaml/v3"
)

// config holds the preferences saved in ~/.neohm/config.yaml, the access token
// included.
type config struct {
	Address string `yaml:"address"`
	Token   string `yaml:"token"`
	// Entity is the air conditioner opened last, which the panel shows
	// in place of Home.
	Entity string `yaml:"entity"`
	// Language is the catalog the app shows, as "zh-Hans", or "" for the
	// one that suits the system's languages best.
	Language string `yaml:"language,omitempty"`
	// ManualUpdates checks for updates only when Settings asks, not by
	// itself every day.
	ManualUpdates bool `yaml:"manualUpdates,omitempty"`
	// AreaOrder lists Home's areas by ID, "" for the devices of no area,
	// as the user dragged them; the areas it misses follow in Home
	// Assistant's order. TileOrder lists each area's tiles by entity the
	// same way, and Collapsed the areas whose tiles Home folds away.
	// Pinned lists the entities whose tiles Home shows above the areas,
	// in the order it shows them.
	AreaOrder []string            `yaml:"areaOrder,omitempty"`
	TileOrder map[string][]string `yaml:"tileOrder,omitempty"`
	Collapsed []string            `yaml:"collapsed,omitempty"`
	Pinned    []string            `yaml:"pinned,omitempty"`
}

func loadConfig(path string) (config, error) {
	var c config
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := yaml.Unmarshal(data, &c); err != nil {
		return config{}, err
	}
	if !slices.Contains(locales.Catalog.Languages(), c.Language) {
		c.Language = ""
	}
	return c, nil
}

// saveConfig replaces the file atomically so an interrupted save leaves the
// old preferences. The file is the user's alone to read, as os.CreateTemp
// makes it, for it holds the token.
func saveConfig(path string, c config) error {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(c); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(buf.Bytes()); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
