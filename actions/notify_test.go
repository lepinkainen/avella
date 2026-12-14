package actions

import (
	"os"
	"path/filepath"
	"testing"
)

type captureNotifier struct{ got []Notification }

func (c *captureNotifier) Notify(n Notification) { c.got = append(c.got, n) }

func TestNotifyActionSendsResolvedMessage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	n := &captureNotifier{}
	a := &NotifyAction{Message: "Sorted {{.Filename}}", Rule: "videos", Notifier: n}

	if err := a.Execute(t.Context(), path); err != nil {
		t.Fatal(err)
	}

	if len(n.got) != 1 {
		t.Fatalf("got %d notifications, want 1", len(n.got))
	}
	want := Notification{Rule: "videos", Message: "Sorted clip.mp4", Path: path}
	if n.got[0] != want {
		t.Errorf("notification = %+v, want %+v", n.got[0], want)
	}
}

func TestNotifyActionMissingFileHasNoRevealPath(t *testing.T) {
	n := &captureNotifier{}
	a := &NotifyAction{Message: "Uploaded", Rule: "upload", Notifier: n}

	if err := a.Execute(t.Context(), filepath.Join(t.TempDir(), "gone.txt")); err != nil {
		t.Fatal(err)
	}

	if len(n.got) != 1 {
		t.Fatalf("got %d notifications, want 1", len(n.got))
	}
	if n.got[0].Path != "" {
		t.Errorf("Path = %q, want empty for a file that no longer exists", n.got[0].Path)
	}
}

func TestNotifyActionWithoutNotifierIsNoop(t *testing.T) {
	a := &NotifyAction{Message: "hello"}
	if err := a.Execute(t.Context(), "/nonexistent"); err != nil {
		t.Errorf("Execute = %v, want nil", err)
	}
}
