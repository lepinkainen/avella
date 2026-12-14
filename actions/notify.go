package actions

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/lepinkainen/avella/template"
)

// Notification is a rule-driven message for the user, shown by the tray.
type Notification struct {
	Rule    string // name of the rule that sent it
	Message string // resolved message text
	// Path is the file's location on local disk, for revealing it in
	// Finder; empty when no local copy exists.
	Path string
}

// Notifier delivers notifications to the user.
type Notifier interface {
	Notify(n Notification)
}

// NotifyAction hands a templated message to the Notifier, which the tray
// shows as a native notification.
type NotifyAction struct {
	Message  string
	Rule     string   // set by the rules engine
	Notifier Notifier // nil drops the notification
}

func (a *NotifyAction) String() string { return fmt.Sprintf("notify → %s", a.Message) }

// Describe returns the resolved notification message for a specific file.
func (a *NotifyAction) Describe(path string) string {
	msg, err := template.ResolveDest(a.Message, path)
	if err != nil {
		return a.String()
	}
	return fmt.Sprintf("notify → %s", msg)
}

// Execute sends the expanded message to the Notifier.
func (a *NotifyAction) Execute(_ context.Context, path string) error {
	msg, err := template.ResolveDest(a.Message, path)
	if err != nil {
		return fmt.Errorf("resolve notify message: %w", err)
	}
	if a.Notifier == nil {
		slog.Debug("no notifier, dropping notification", "rule", a.Rule, "message", msg)
		return nil
	}

	n := Notification{Rule: a.Rule, Message: msg}
	if _, statErr := os.Stat(path); statErr == nil {
		n.Path = path
	}
	a.Notifier.Notify(n)
	return nil
}
