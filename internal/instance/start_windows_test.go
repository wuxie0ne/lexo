package instance

import (
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

// A separate process exercises the kernel object, including a second launch
// before the first has finished constructing its workspace.
func TestSecondLaunch(t *testing.T) {
	const env = "LEXO_TEST_EVENT"
	if name := os.Getenv(env); name != "" {
		g, err := acquire(name)
		if err != nil || g != nil {
			t.Fatalf("second launch became primary or failed: %v", err)
		}
		return
	}
	name := fmt.Sprintf(`Local\Lexo.Test.%d`, os.Getpid())
	g, err := acquire(name)
	if err != nil || g == nil {
		t.Fatal("first launch", err)
	}
	func() {
		defer g.Close()
		activation := make(chan struct{}, 2)
		for i := 0; i < 2; i++ {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestSecondLaunch$")
			cmd.Env = append(os.Environ(), env+"="+name)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			if i == 0 {
				g.Listen(func() { activation <- struct{}{} })
			}
			select {
			case <-activation:
			case <-time.After(5 * time.Second):
				t.Fatal("lost activation")
			}
		}
	}()
	next, err := acquire(name)
	if err != nil || next == nil {
		t.Fatal("failed to restart", err)
	}
	next.Close()
}

func TestExitingProcess(t *testing.T) {
	if exiting(uint32(os.Getpid())) {
		t.Fatal("running process ignored")
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := uint32(cmd.Process.Pid)
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if !exiting(pid) {
		t.Fatal("exited process still blocks launch")
	}
}
