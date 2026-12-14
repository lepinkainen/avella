package rules

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"sync"
	"time"

	"github.com/lepinkainen/avella/actions"
	"github.com/lepinkainen/avella/config"
	"github.com/lepinkainen/avella/ssh"
)

type compiledRule struct {
	name      string
	match     config.MatchRule
	regex     *regexp.Regexp
	minAge    time.Duration
	actions   []actions.Action
	onSuccess []actions.Action
	onFail    []actions.Action
}

type compiledIgnore struct {
	name   string
	match  config.MatchRule
	regex  *regexp.Regexp
	minAge time.Duration
}

// Engine evaluates files against configured rules.
type Engine struct {
	mu      sync.Mutex
	rules   []compiledRule
	ignores []compiledIgnore
	dryRun  bool
}

// SetDryRun enables or disables dry-run mode at runtime.
func (e *Engine) SetDryRun(enabled bool) {
	e.mu.Lock()
	e.dryRun = enabled
	e.mu.Unlock()
}

// DryRun returns whether dry-run mode is currently enabled.
func (e *Engine) DryRun() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.dryRun
}

// compileMinAge parses min_age string; falls back to min_age_seconds.
func compileMinAge(m config.MatchRule) time.Duration {
	if m.MinAge != "" {
		if d, err := time.ParseDuration(m.MinAge); err == nil {
			return d
		}
	}
	if m.MinAgeSeconds > 0 {
		return time.Duration(m.MinAgeSeconds) * time.Second
	}
	return 0
}

// NewEngine creates an Engine with pre-compiled regexes and actions for all rules.
// The sshPool may be nil if no SSH hosts are configured, and the notifier may
// be nil to drop the messages of notify actions.
func NewEngine(
	cfgRules []config.Rule,
	ignored map[string]config.IgnoreRule,
	sshPool *ssh.Pool,
	notifier actions.Notifier,
	dryRun bool,
) (*Engine, error) {
	compiled := make([]compiledRule, len(cfgRules))
	for i, r := range cfgRules {
		cr := compiledRule{
			name:   r.Name,
			match:  r.Match,
			minAge: compileMinAge(r.Match),
		}

		if r.Match.FilenameRegex != "" {
			re, err := regexp.Compile(r.Match.FilenameRegex)
			if err != nil {
				return nil, fmt.Errorf("rule %q: compile regex: %w", r.Name, err)
			}
			cr.regex = re
		}

		var err error
		if cr.actions, err = compileActions(r.Name, "action", r.Actions, sshPool, notifier); err != nil {
			return nil, err
		}
		if cr.onSuccess, err = compileActions(r.Name, "on_success", r.OnSuccess, sshPool, notifier); err != nil {
			return nil, err
		}
		if cr.onFail, err = compileActions(r.Name, "on_fail", r.OnFail, sshPool, notifier); err != nil {
			return nil, err
		}

		compiled[i] = cr
	}

	var compiledIgnores []compiledIgnore
	for name, ig := range ignored {
		ci := compiledIgnore{
			name:   name,
			match:  ig.Match,
			minAge: compileMinAge(ig.Match),
		}
		if ig.Match.FilenameRegex != "" {
			re, err := regexp.Compile(ig.Match.FilenameRegex)
			if err != nil {
				return nil, fmt.Errorf("ignored %q: compile regex: %w", name, err)
			}
			ci.regex = re
		}
		compiledIgnores = append(compiledIgnores, ci)
	}

	return &Engine{rules: compiled, ignores: compiledIgnores, dryRun: dryRun}, nil
}

// compileActions builds the actions of one of a rule's action lists.
func compileActions(
	ruleName, list string,
	acs []config.ActionConfig,
	sshPool *ssh.Pool,
	notifier actions.Notifier,
) ([]actions.Action, error) {
	acts := make([]actions.Action, 0, len(acs))
	for j, ac := range acs {
		action, err := actions.FromConfig(ac, sshPool, notifier)
		if err != nil {
			return nil, fmt.Errorf("rule %q %s %d: %w", ruleName, list, j, err)
		}
		if n, ok := action.(*actions.NotifyAction); ok {
			n.Rule = ruleName
		}
		acts = append(acts, action)
	}
	return acts, nil
}

// ShouldIgnore returns true if the file matches any configured ignore rule.
func (e *Engine) ShouldIgnore(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	for _, ci := range e.ignores {
		if Matches(path, info, ci.match, ci.regex, ci.minAge) {
			slog.Debug("ignoring file", "rule", ci.name, "path", path)
			return true
		}
	}
	return false
}

// ProcessResult describes what happened when a file was processed.
type ProcessResult struct {
	Matched  bool     // true if a rule matched
	RuleName string   // name of the matched rule
	Actions  []string // human-readable description of each action
	DryRun   bool     // true if dry-run mode was active
	// FinalPath is where the file is on local disk once the actions have run
	// (the original path in dry-run), or "" if no local copy remains.
	FinalPath string
	// Notified is true when a notify action ran for the file, so the tray
	// can skip its generic "file processed" notification.
	Notified bool
}

// Process evaluates a file against all rules. First match wins.
func (e *Engine) Process(ctx context.Context, path string) (ProcessResult, error) {
	info, err := os.Stat(path)
	if err != nil {
		return ProcessResult{}, fmt.Errorf("stat %s: %w", path, err)
	}

	dryRun := e.DryRun()

	for _, cr := range e.rules {
		select {
		case <-ctx.Done():
			return ProcessResult{}, ctx.Err()
		default:
		}

		if !Matches(path, info, cr.match, cr.regex, cr.minAge) {
			continue
		}

		slog.Info("rule matched", "rule", cr.name, "path", path)

		if len(cr.actions) == 0 {
			continue // no actions — pass-through rule (e.g. validation-only)
		}

		// Resolve descriptions and destination before executing: templates
		// read the file's metadata, and the file may be moved or gone after.
		result := ProcessResult{
			Matched:   true,
			RuleName:  cr.name,
			Actions:   describeActions(cr.actions, path),
			DryRun:    dryRun,
			FinalPath: finalPath(cr.actions, path),
		}

		if dryRun {
			result.FinalPath = path // nothing moves in dry-run
			logDryRun(cr.name, "action", cr.actions, path)
			logDryRun(cr.name, "on_success", cr.onSuccess, path)
			logDryRun(cr.name, "on_fail", cr.onFail, path)
			return result, nil
		}

		var actionErr error
		for _, action := range cr.actions {
			if execErr := action.Execute(ctx, path); execErr != nil {
				slog.Error("action failed", "rule", cr.name, "path", path, "error", execErr)
				actionErr = fmt.Errorf("rule %q action failed: %w", cr.name, execErr)
				break
			}
		}

		if actionErr != nil {
			runHooks(ctx, cr.name, "on_fail", cr.onFail, path)
			return result, actionErr
		}

		// The actions may have moved the file: point the hooks at where it
		// is now, falling back to the original path when no copy remains.
		hookPath := path
		if result.FinalPath != "" {
			hookPath = result.FinalPath
		}
		runHooks(ctx, cr.name, "on_success", cr.onSuccess, hookPath)
		result.Notified = hasNotify(cr.actions) || hasNotify(cr.onSuccess)
		return result, nil // first match wins
	}

	slog.Debug("no rule matched", "path", path)
	return ProcessResult{}, nil
}

// finalPath returns where the file at path ends up on local disk after acts
// run, or "" if it no longer exists locally.
func finalPath(acts []actions.Action, path string) string {
	final := path
	for _, action := range acts {
		switch act := action.(type) {
		case *actions.MoveAction:
			dest, err := act.DestPath(path)
			if err != nil {
				return ""
			}
			final = dest
		case *actions.SCPAction:
			if act.DeleteSource {
				return ""
			}
		}
	}
	return final
}

func hasNotify(acts []actions.Action) bool {
	for _, action := range acts {
		if _, ok := action.(*actions.NotifyAction); ok {
			return true
		}
	}
	return false
}

func describeActions(acts []actions.Action, path string) []string {
	descs := make([]string, len(acts))
	for i, action := range acts {
		desc := fmt.Sprint(action)
		if d, ok := action.(actions.Describer); ok {
			desc = d.Describe(path)
		}
		descs[i] = desc
	}
	return descs
}

func logDryRun(ruleName, list string, acts []actions.Action, path string) {
	for _, action := range acts {
		desc := fmt.Sprint(action)
		if d, ok := action.(actions.Describer); ok {
			desc = d.Describe(path)
		}
		slog.Info("[dry-run] would execute", "rule", ruleName, "list", list, "action", desc, "path", path)
	}
}

func runHooks(ctx context.Context, ruleName, list string, acts []actions.Action, path string) {
	for _, action := range acts {
		if err := action.Execute(ctx, path); err != nil {
			slog.Error("hook action failed", "rule", ruleName, "list", list, "path", path, "error", err)
		}
	}
}
