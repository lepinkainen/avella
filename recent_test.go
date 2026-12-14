package main

import (
	"testing"

	"github.com/lepinkainen/avella/rules"
	"github.com/lepinkainen/avella/ui"
)

// captureUI records recent files and ignores everything else.
type captureUI struct {
	ui.NoopUI
	recent []ui.RecentFile
}

func (c *captureUI) AddRecentFile(file ui.RecentFile) { c.recent = append(c.recent, file) }

func TestAddRecentFromResultCarriesFinalPath(t *testing.T) {
	u := &captureUI{}
	addRecentFromResult(u, "/watch/clip.mp4", rules.ProcessResult{
		Matched:   true,
		RuleName:  "videos",
		Actions:   []string{"move → /media/videos"},
		FinalPath: "/media/videos/clip.mp4",
	})

	if len(u.recent) != 1 {
		t.Fatalf("got %d recent files, want 1", len(u.recent))
	}
	got := u.recent[0]
	if got.Path != "/media/videos/clip.mp4" {
		t.Errorf("Path = %q, want the file's final location", got.Path)
	}
	if got.Action != "move → /media/videos" {
		t.Errorf("Action = %q, want the display label unchanged", got.Action)
	}
}

func TestAddRecentFromResultCarriesNotified(t *testing.T) {
	u := &captureUI{}
	addRecentFromResult(u, "/watch/clip.mp4", rules.ProcessResult{Matched: true, RuleName: "videos", Notified: true})

	if len(u.recent) != 1 || !u.recent[0].Notified {
		t.Errorf("recent = %+v, want one entry with Notified set", u.recent)
	}
}
