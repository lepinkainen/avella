package rules

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/lepinkainen/avella/actions"
	"github.com/lepinkainen/avella/config"
)

func TestEngineFirstMatchWins(t *testing.T) {
	dir := t.TempDir()
	destDir1 := filepath.Join(dir, "dest1")
	destDir2 := filepath.Join(dir, "dest2")

	path := filepath.Join(dir, "test.torrent")
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	rules := []config.Rule{
		{
			Name:  "torrents",
			Match: config.MatchRule{FilenameRegex: `.*\.torrent$`},
			Actions: []config.ActionConfig{
				{Move: &config.MoveConfig{Dest: destDir1}},
			},
		},
		{
			Name:  "catch_all",
			Match: config.MatchRule{},
			Actions: []config.ActionConfig{
				{Move: &config.MoveConfig{Dest: destDir2}},
			},
		},
	}

	engine, err := NewEngine(rules, nil, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := engine.Process(context.Background(), path); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// File should be in dest1 (first rule), not dest2
	if _, err := os.Stat(filepath.Join(destDir1, "test.torrent")); err != nil {
		t.Error("file not found in first rule's dest dir")
	}
	if _, err := os.Stat(filepath.Join(destDir2, "test.torrent")); !os.IsNotExist(err) {
		t.Error("file should not be in second rule's dest dir")
	}
}

func TestEngineNoMatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "readme.md")
	if err := os.WriteFile(path, []byte("# Hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	rules := []config.Rule{
		{
			Name:  "videos",
			Match: config.MatchRule{FilenameRegex: `.*\.(mkv|mp4)$`},
			Actions: []config.ActionConfig{
				{Move: &config.MoveConfig{Dest: filepath.Join(dir, "videos")}},
			},
		},
	}

	engine, err := NewEngine(rules, nil, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := engine.Process(context.Background(), path); err != nil {
		t.Fatalf("unexpected error for no-match: %v", err)
	}

	// File should still be in original location
	if _, err := os.Stat(path); err != nil {
		t.Error("file should still exist when no rule matches")
	}
}

func TestEngineCorrectRuleSelected(t *testing.T) {
	dir := t.TempDir()
	destDir := filepath.Join(dir, "videos")

	path := filepath.Join(dir, "movie.mkv")
	if err := os.WriteFile(path, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}

	rules := []config.Rule{
		{
			Name:  "subtitles",
			Match: config.MatchRule{FilenameRegex: `.*\.srt$`},
			Actions: []config.ActionConfig{
				{Exec: &config.ExecConfig{Command: "echo"}},
			},
		},
		{
			Name:  "videos",
			Match: config.MatchRule{FilenameRegex: `.*\.(mkv|mp4)$`},
			Actions: []config.ActionConfig{
				{Move: &config.MoveConfig{Dest: destDir}},
			},
		},
	}

	engine, err := NewEngine(rules, nil, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := engine.Process(context.Background(), path); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// File should be moved to videos dest
	if _, err := os.Stat(filepath.Join(destDir, "movie.mkv")); err != nil {
		t.Error("file not found in videos dest dir")
	}
}

func TestEngineDryRun(t *testing.T) {
	dir := t.TempDir()
	destDir := filepath.Join(dir, "dest")

	path := filepath.Join(dir, "test.torrent")
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	rules := []config.Rule{
		{
			Name:  "torrents",
			Match: config.MatchRule{FilenameRegex: `.*\.torrent$`},
			Actions: []config.ActionConfig{
				{Move: &config.MoveConfig{Dest: destDir}},
			},
		},
	}

	engine, err := NewEngine(rules, nil, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}

	result, err := engine.Process(context.Background(), path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// File should NOT have moved
	if _, err := os.Stat(path); err != nil {
		t.Error("file should still exist in dry-run mode")
	}
	if _, err := os.Stat(filepath.Join(destDir, "test.torrent")); !os.IsNotExist(err) {
		t.Error("file should not have been moved in dry-run mode")
	}

	// ProcessResult should reflect dry-run match.
	if !result.Matched {
		t.Error("expected Matched=true")
	}
	if result.RuleName != "torrents" {
		t.Errorf("RuleName = %q, want torrents", result.RuleName)
	}
	if !result.DryRun {
		t.Error("expected DryRun=true")
	}
	if len(result.Actions) != 1 {
		t.Fatalf("Actions len = %d, want 1", len(result.Actions))
	}
	if result.FinalPath != path {
		t.Errorf("FinalPath = %q, want original path %q (dry-run moves nothing)", result.FinalPath, path)
	}
}

func TestEngineBadRegex(t *testing.T) {
	rules := []config.Rule{
		{
			Name:  "bad",
			Match: config.MatchRule{FilenameRegex: "[invalid"},
			Actions: []config.ActionConfig{
				{Move: &config.MoveConfig{Dest: "/tmp"}},
			},
		},
	}

	_, err := NewEngine(rules, nil, nil, nil, false)
	if err == nil {
		t.Fatal("expected error for bad regex")
	}
}

func TestProcessFinalPathAfterMove(t *testing.T) {
	dir := t.TempDir()
	destDir := filepath.Join(dir, "dest")
	path := filepath.Join(dir, "test.torrent")
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	engine, err := NewEngine([]config.Rule{{
		Name:    "torrents",
		Match:   config.MatchRule{FilenameRegex: `.*\.torrent$`},
		Actions: []config.ActionConfig{{Move: &config.MoveConfig{Dest: destDir}}},
	}}, nil, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}

	result, err := engine.Process(context.Background(), path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := filepath.Join(destDir, "test.torrent")
	if result.FinalPath != want {
		t.Errorf("FinalPath = %q, want %q", result.FinalPath, want)
	}
	if _, statErr := os.Stat(result.FinalPath); statErr != nil {
		t.Errorf("FinalPath does not point at the moved file: %v", statErr)
	}
}

func TestProcessFinalPathWithoutMove(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	engine, err := NewEngine([]config.Rule{{
		Name:    "touch",
		Actions: []config.ActionConfig{{Exec: &config.ExecConfig{Command: "true"}}},
	}}, nil, nil, nil, false)
	if err != nil {
		t.Fatal(err)
	}

	result, err := engine.Process(context.Background(), path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.FinalPath != path {
		t.Errorf("FinalPath = %q, want unchanged %q", result.FinalPath, path)
	}
}

func TestFinalPath(t *testing.T) {
	// A real file: template placeholders resolve from its metadata.
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		acts []actions.Action
		want string
	}{
		{"no actions keep the file in place", nil, path},
		{"exec keeps the file in place", []actions.Action{&actions.ExecAction{Command: "true"}}, path},
		{"move relocates the file", []actions.Action{&actions.MoveAction{Dest: "/media/videos"}}, "/media/videos/clip.mp4"},
		{"move resolves templates", []actions.Action{&actions.MoveAction{Dest: "/media/{{.Type}}"}}, "/media/Video/clip.mp4"},
		{"scp keeps the source by default", []actions.Action{&actions.SCPAction{Host: "h", Dest: "/r"}}, path},
		{"scp with delete_source leaves no local copy", []actions.Action{&actions.SCPAction{Host: "h", Dest: "/r", DeleteSource: true}}, ""},
		{"move then scp with delete_source leaves no local copy", []actions.Action{
			&actions.MoveAction{Dest: "/media"},
			&actions.SCPAction{Host: "h", Dest: "/r", DeleteSource: true},
		}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := finalPath(tt.acts, path); got != tt.want {
				t.Errorf("finalPath() = %q, want %q", got, tt.want)
			}
		})
	}
}

type captureNotifier struct{ got []actions.Notification }

func (c *captureNotifier) Notify(n actions.Notification) { c.got = append(c.got, n) }

func notifyAfterMoveRule(destDir string) []config.Rule {
	return []config.Rule{{
		Name:      "torrents",
		Match:     config.MatchRule{FilenameRegex: `.*\.torrent$`},
		Actions:   []config.ActionConfig{{Move: &config.MoveConfig{Dest: destDir}}},
		OnSuccess: []config.ActionConfig{{Notify: &config.NotifyConfig{Message: "Sorted {{.Filename}}"}}},
	}}
}

// An on_success notify must see the file where the move put it: templates
// stat the file, and the original path no longer exists.
func TestProcessOnSuccessNotifyAfterMove(t *testing.T) {
	dir := t.TempDir()
	destDir := filepath.Join(dir, "dest")
	path := filepath.Join(dir, "test.torrent")
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	n := &captureNotifier{}
	engine, err := NewEngine(notifyAfterMoveRule(destDir), nil, nil, n, false)
	if err != nil {
		t.Fatal(err)
	}

	result, err := engine.Process(t.Context(), path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !result.Notified {
		t.Error("Notified = false, want true after a notify hook ran")
	}
	if len(n.got) != 1 {
		t.Fatalf("got %d notifications, want 1", len(n.got))
	}
	want := actions.Notification{
		Rule:    "torrents",
		Message: "Sorted test.torrent",
		Path:    filepath.Join(destDir, "test.torrent"),
	}
	if n.got[0] != want {
		t.Errorf("notification = %+v, want %+v", n.got[0], want)
	}
}

func TestProcessDryRunSendsNoNotification(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.torrent")
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	n := &captureNotifier{}
	engine, err := NewEngine(notifyAfterMoveRule(filepath.Join(dir, "dest")), nil, nil, n, true)
	if err != nil {
		t.Fatal(err)
	}

	result, err := engine.Process(t.Context(), path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Notified || len(n.got) != 0 {
		t.Errorf("Notified = %v with %d notifications, want none in dry-run", result.Notified, len(n.got))
	}
}
