package collect

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"syscall"
	"time"

	"sdlc/internal/envelope"
)

const outputTailBytes = 4000

// waitDelay is how long to wait for a finished command's output pipes to
// close when a background process it started still holds them.
var waitDelay = 2 * time.Second

// CheckResult is the outcome of one configured check command.
type CheckResult struct {
	Name       string `json:"name"`
	Configured bool   `json:"configured"`
	Command    string `json:"command,omitempty"`
	Passed     bool   `json:"passed"`
	ExitCode   *int   `json:"exitCode"`
	TimedOut   bool   `json:"timedOut"`
	DurationMs int64  `json:"durationMs"`
	// OutputTail is the end of the command's combined output.
	OutputTail      string `json:"outputTail"`
	OutputTruncated bool   `json:"outputTruncated"`
	// StartError is set when the command could not be started at all.
	StartError string `json:"startError,omitempty"`
}

// ChecksFacts is the checks collector's facts.
type ChecksFacts struct {
	TimeoutSeconds float64       `json:"timeoutSeconds"`
	Checks         []CheckResult `json:"checks"`
	AllPassed      bool          `json:"allPassed"`
}

// Checks runs the project's configured build, test and lint commands.
func Checks(o Options) envelope.Envelope {
	cfg, missing, err := loadConfig(o.Repo)
	if err != nil {
		return envelope.Fail("checks", err.Error())
	}
	if cfg == nil {
		return envelope.Skip("checks", missing)
	}
	commands := []struct{ name, command string }{
		{"build", cfg.Checks.Build}, {"test", cfg.Checks.Test}, {"lint", cfg.Checks.Lint},
	}
	if cfg.Checks.Build == "" && cfg.Checks.Test == "" && cfg.Checks.Lint == "" {
		return envelope.Skip("checks", "no check commands configured in .sdlc/config.json")
	}
	timeout := time.Duration(cfg.CheckTimeoutSeconds) * time.Second
	if o.CheckTimeout > 0 {
		timeout = o.CheckTimeout
	}
	facts := ChecksFacts{TimeoutSeconds: timeout.Seconds(), AllPassed: true}
	for _, c := range commands {
		if c.command == "" {
			facts.Checks = append(facts.Checks, CheckResult{Name: c.name})
			continue
		}
		r := runCheck(o.Repo, c.name, c.command, timeout)
		if !r.Passed {
			facts.AllPassed = false
		}
		facts.Checks = append(facts.Checks, r)
	}
	return envelope.New("checks", facts)
}

func runCheck(dir, name, command string, timeout time.Duration) CheckResult {
	res := CheckResult{Name: name, Configured: true, Command: command}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = dir
	// Run in its own process group so a timeout stops the whole tree,
	// not only the shell.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = waitDelay
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out

	start := time.Now()
	err := cmd.Run()
	res.DurationMs = time.Since(start).Milliseconds()

	tail := out.Bytes()
	if len(tail) > outputTailBytes {
		tail = tail[len(tail)-outputTailBytes:]
		res.OutputTruncated = true
	}
	res.OutputTail = string(bytes.ToValidUTF8(tail, []byte("?")))

	if ctx.Err() == context.DeadlineExceeded {
		res.TimedOut = true
		return res
	}
	var exitErr *exec.ExitError
	switch {
	case errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil:
		// The command itself finished; a process it left running kept
		// the output pipes open. Its own exit code is the result.
		code := cmd.ProcessState.ExitCode()
		res.ExitCode, res.Passed = &code, code == 0
	case err == nil:
		code := 0
		res.ExitCode, res.Passed = &code, true
	case errors.As(err, &exitErr):
		code := exitErr.ExitCode()
		res.ExitCode = &code
	default:
		res.StartError = err.Error()
	}
	return res
}
