package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOldBasicAuthConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	cfgDir := filepath.Join(dir, "dankcalendar")
	if err := os.MkdirAll(cfgDir, 0700); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{
  "timezone": "UTC",
  "calendars": [
    {"url": "https://caldav.example.com/user/", "username": "user@example.com"}
  ]
}`)
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), data, 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Timezone != "UTC" {
		t.Fatalf("Timezone = %q, want UTC", cfg.Timezone)
	}
	if len(cfg.Calendars) != 1 {
		t.Fatalf("len(Calendars) = %d, want 1", len(cfg.Calendars))
	}
	cal := cfg.Calendars[0]
	if cal.Auth != "" || cal.Provider != "" || cal.Account != "" {
		t.Fatalf("old config should leave provider metadata empty, got %+v", cal)
	}
}

func TestSaveKeepsLinkedConfig(t *testing.T) {
	// The config directory is a link too, so "../elsewhere.json" is next to the
	// real directory and not next to the link.
	xdg, real := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	if err := os.Mkdir(filepath.Join(real, "dankcalendar"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(real, "dankcalendar"), Dir()); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../elsewhere.json", Path()); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(xdg, "elsewhere.json")
	if err := os.WriteFile(unrelated, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := Save(&Config{Timezone: "UTC"}); err == nil {
		t.Error("Save() worked through a broken link")
	}
	if err := os.WriteFile(filepath.Join(real, "elsewhere.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Save(&Config{Timezone: "UTC"}); err != nil {
		t.Fatal(err)
	}

	if link, err := os.Readlink(Path()); err != nil || link != "../elsewhere.json" {
		t.Errorf("link = %q, %v", link, err)
	}
	if cfg, err := Load(); err != nil || cfg.Timezone != "UTC" {
		t.Errorf("Load() = %+v, %v", cfg, err)
	}
	if data, err := os.ReadFile(unrelated); err != nil || string(data) != "unrelated" {
		t.Errorf("unrelated file = %q, %v", data, err)
	}
}

func TestFailedSaveKeepsConfig(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to protected files")
	}
	for _, protect := range []struct {
		name string
		path func() string
		mode os.FileMode
	}{{"file", Path, 0400}, {"directory", Dir, 0500}} {
		t.Run(protect.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			if err := Save(&Config{Timezone: "UTC"}); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(protect.path(), protect.mode); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(protect.path(), 0700) })

			if err := Save(&Config{Timezone: "Europe/Oslo"}); err == nil {
				t.Error("Save() worked on a protected config")
			}

			if cfg, err := Load(); err != nil || cfg.Timezone != "UTC" {
				t.Errorf("Load() = %+v, %v", cfg, err)
			}
			if files, err := os.ReadDir(Dir()); err != nil || len(files) != 1 {
				t.Errorf("files: %v, %v", files, err)
			}
		})
	}
}
