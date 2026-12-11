package lines

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

var errStart = errors.New("lines: starting the line's agent")

// process is a line's ACP agent, running as a child of the runner.
type process struct {
	cmd    *exec.Cmd
	stdin  *os.File
	stdout *os.File
	exited chan struct{}
}

// startProcess starts an agent in a process group of its own, so stopping it stops what it
// started too, such as the harness. Its standard error is discarded: it can hold anything a
// session does, which the runner never logs.
func startProcess(path string, args, env []string, dir string) (*process, error) {
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("lines: %w", err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		_, _ = inR.Close(), inW.Close()
		return nil, fmt.Errorf("lines: %w", err)
	}
	cmd := exec.Command(path, args...) //nolint:gosec,noctx // G204: the agent of a line's manifest. It's stopped through stop, as a process group.
	cmd.Env = env
	cmd.Dir = dir
	cmd.Stdin = inR
	cmd.Stdout = outW
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = cmd.Start()
	// The child has its own copies of these now.
	_, _ = inR.Close(), outW.Close()
	if err != nil {
		_, _ = inW.Close(), outR.Close()
		return nil, fmt.Errorf("%w: %w", errStart, err)
	}
	p := &process{cmd: cmd, stdin: inW, stdout: outR, exited: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		close(p.exited)
	}()
	return p, nil
}

// stop asks the agent to stop by closing its input, as ACP agents stop at the end of their
// input, then signals its process group if it doesn't.
func (p *process) stop() {
	_ = p.stdin.Close()
	pgid := p.cmd.Process.Pid
	select {
	case <-p.exited:
	case <-time.After(5 * time.Second):
		_ = syscall.Kill(-pgid, syscall.SIGTERM)
		select {
		case <-p.exited:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			<-p.exited
		}
	}
	// What the agent started can outlive it, holding its output open.
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
	_ = p.stdout.Close()
}
