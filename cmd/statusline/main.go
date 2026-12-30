// Command statusline is the Claude Code statusLine hook binary.
// It reads a JSON payload from stdin and writes two ANSI-colored lines to stdout.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"claude-code-statusline/internal/gitcache"
	"claude-code-statusline/internal/model"
	"claude-code-statusline/internal/peername"
	"claude-code-statusline/internal/renderer"
)

// version is set at build time via -ldflags "-X main.version=v1.2.3".
// Local dev builds report "dev".
var version = "dev"

type cliConfig struct {
	Options     renderer.Options
	ShowVersion bool
	// UsageAPI turns on the extra quota items read from the usage API.
	UsageAPI bool
	Warnings []string
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv, version))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string, buildVersion string) int {
	// net/http reports some events through the standard logger, and the text
	// can come from the server. This program never logs that way itself.
	log.SetOutput(io.Discard)
	return runWithGit(args, stdin, stdout, stderr, getenv, buildVersion, gitcache.Get)
}

func runWithGit(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string, buildVersion string, getGit func(string, time.Duration) (string, bool)) int {
	return runWith(args, stdin, stdout, stderr, getenv, buildVersion, getGit, defaultUsageSource(buildVersion))
}

// runWith is run with everything external passed in: the git lookup and
// the usage API source.
func runWith(args []string, stdin io.Reader, stdout, stderr io.Writer, getenv func(string) string, buildVersion string, getGit func(string, time.Duration) (string, bool), usageFrom usageSource) int {
	cfg := parseCLIConfig(args, getenv)
	if cfg.ShowVersion {
		fmt.Fprintln(stdout, buildVersion)
		return 0
	}

	for _, warning := range cfg.Warnings {
		fmt.Fprintln(stderr, "statusline warning:", warning)
	}

	p, err := model.ParsePayload(stdin)
	if err != nil {
		// Fallback: single gray line, exit 0 so Claude Code still works.
		fmt.Fprint(stdout, "\033[90m─ │ parse error\033[0m\n")
		return 0
	}

	// Git info via cache
	branch, dirty := getGit(p.Workspace.CurrentDir, 5*time.Second)

	git := renderer.GitInfo{
		Branch: branch,
		Dirty:  dirty,
	}

	session := resolveSession(cfg.Options, string(p.SessionID), getenv, os.UserHomeDir, peername.Lookup)

	quota := resolveUsage(cfg, p, getenv, time.Now(), usageFrom, usageDeadline, func(msg string) {
		fmt.Fprintln(stderr, "statusline warning:", msg)
	})

	line1, line2 := renderer.Render(p, git, session, quota, cfg.Options)
	fmt.Fprint(stdout, line1, "\n", line2)
	return 0
}

// resolveSession looks up the session peer name, and the Remote Control
// bridge id when connected, in the Claude Code session registry. It skips
// the lookup, and every file read, when the session section is hidden or the
// payload has no session id. A home directory error only drops the
// <home>/.claude candidate.
func resolveSession(
	opts renderer.Options,
	sessionID string,
	getenv func(string) string,
	homeDir func() (string, error),
	lookup func(sessionID string, configDirs []string) peername.Info,
) renderer.SessionInfo {
	if opts.Hidden(renderer.SectionSession) || sessionID == "" {
		return renderer.SessionInfo{}
	}
	home, err := homeDir()
	if err != nil {
		home = ""
	}
	info := lookup(sessionID, peername.ConfigDirs(getenv, home))
	return renderer.SessionInfo{PeerName: info.Name, BridgeSessionID: info.BridgeSessionID}
}

func parseCLIConfig(args []string, getenv func(string) string) cliConfig {
	opts := renderer.DefaultOptions()
	opts.TrueColor = envEquals(getenv("COLORTERM"), "truecolor", "24bit")

	var hideValues []string
	var showVersion, usageAPI bool

	fs := flag.NewFlagSet("statusline", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&opts.ASCIIMode, "ascii", false, "enable pure ASCII rendering")
	fs.BoolVar(&opts.NerdFont, "nerdfont", false, "enable Nerd Font symbols")
	fs.BoolVar(&opts.Powerline, "powerline", false, "enable Powerline separators")
	fs.BoolVar(&showVersion, "version", false, "print version and exit")
	fs.BoolVar(&usageAPI, "usage-api", false, "show extra quota items from the usage API (uses the Claude Code login token)")
	fs.Func("hide", "comma-separated section keys to hide", func(value string) error {
		hideValues = append(hideValues, value)
		return nil
	})

	var warnings []string
	parseErr := fs.Parse(args)
	if parseErr != nil {
		warnings = append(warnings, fmt.Sprintf("invalid command-line config: %v", parseErr))
	}
	positional := fs.Args()
	if len(positional) > 0 {
		warnings = append(warnings, "ignoring positional arguments: "+strings.Join(positional, " "))
	}
	if usageAPI && (parseErr != nil || len(positional) > 0) {
		// Parsing stopped early: a "--hide rate" further on was not seen, and
		// "--usage-api false" asks for the opposite of what it does. Reading
		// a login token needs a clear yes.
		usageAPI = false
		warnings = append(warnings, "ignoring --usage-api: some arguments were not understood")
	}

	opts.Powerline = opts.Powerline || opts.NerdFont
	if opts.ASCIIMode && (opts.NerdFont || opts.Powerline) {
		warnings = append(warnings, "--ascii conflicts with --nerdfont/--powerline; using ASCII rendering")
		opts.NerdFont = false
		opts.Powerline = false
	}

	hidden := make(map[renderer.SectionKey]bool)
	for _, value := range hideValues {
		for _, rawKey := range strings.Split(value, ",") {
			name := strings.TrimSpace(rawKey)
			if name == "" {
				continue
			}
			key, ok := renderer.SectionKeyForName(name)
			if !ok {
				warnings = append(warnings, "unknown --hide key ignored: "+name)
				continue
			}
			hidden[key] = true
		}
	}
	if len(hidden) > 0 {
		opts.HiddenSections = hidden
	}

	return cliConfig{
		Options:     opts,
		ShowVersion: showVersion,
		UsageAPI:    usageAPI,
		Warnings:    warnings,
	}
}

// envEquals returns true if value equals any of the given values, case-insensitively.
func envEquals(value string, values ...string) bool {
	for _, want := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}
	return false
}
