package application

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
)

type Preferences struct {
	Version  int    `json:"version"`
	SQLMode  string `json:"sqlMode"`
	PageSize int    `json:"pageSize"`
}
type PreferencesReply struct {
	Preferences Preferences `json:"preferences"`
	Error       *Failure    `json:"error"`
}

func validPageSize(size int) bool {
	return size == 0 || size == 100 || size == 250 || size == MaxRows
}

func DesktopPreferences(next *Preferences) PreferencesReply {
	root, err := os.UserConfigDir()
	if err != nil {
		return PreferencesReply{Error: failure("preferences", "The local settings folder is unavailable.")}
	}
	return loadOrSavePreferences(filepath.Join(root, "Querylight", "preferences.json"), next)
}

func loadOrSavePreferences(path string, next *Preferences) PreferencesReply {
	defaults := Preferences{Version: 1, SQLMode: "rows", PageSize: MaxRows}
	invalid := PreferencesReply{Preferences: defaults, Error: failure("preferences", "Preferences could not be read or saved.")}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return invalid
	}
	lock := flock.New(path + ".lock")
	locked, err := lock.TryLock()
	if err != nil || !locked {
		return invalid
	}
	defer lock.Unlock()
	valid := func(value Preferences) bool {
		return value.Version == 1 && (value.SQLMode == "rows" || value.SQLMode == "statement") &&
			value.PageSize != 0 && validPageSize(value.PageSize)
	}
	var current Preferences
	err = readJSON(path, 4096, &current)
	switch {
	case errors.Is(err, os.ErrNotExist):
		current = defaults
	case err != nil || !valid(current):
		return invalid
	}
	if next != nil {
		if !valid(*next) || writeJSON(path, *next) != nil {
			return invalid
		}
		current = *next
	}
	return PreferencesReply{Preferences: current}
}
