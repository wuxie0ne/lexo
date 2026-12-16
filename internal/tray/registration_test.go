package tray

import "testing"

func TestExplorerRestart(t *testing.T) {
	var r Registration
	present := false
	adds := 0
	shell := func(op Operation, guid bool) bool {
		if !guid {
			t.Fatal("changed identity")
		}
		switch op {
		case Add:
			if present {
				t.Fatal("duplicate registration")
			}
			adds++
			present = true
		case Delete:
			if !present {
				t.Fatal("duplicate cleanup")
			}
			present = false
		case Modify:
			return present
		}
		return true
	}
	if !r.Ensure(shell) || !r.Ensure(shell) {
		t.Fatal("initial registration")
	}
	present = false
	if !r.Ensure(shell) || !r.Ensure(shell) || adds != 2 {
		t.Fatal("restore", adds)
	}
	r.Close(shell)
	r.Close(shell)
	if present {
		t.Fatal("icon left on exit")
	}
}

func TestMovedExecutable(t *testing.T) {
	var r Registration
	legacy := false
	shell := func(op Operation, guid bool) bool {
		if guid {
			return false
		}
		if op == Add {
			legacy = true
		}
		if op == Delete {
			legacy = false
		}
		return true
	}
	if r.Ensure(shell) || r.Ensure(shell) || legacy {
		t.Fatal("premature fallback")
	}
	if !r.Ensure(shell) || !legacy {
		t.Fatal("no fallback")
	}
	r.Close(shell)
	if legacy {
		t.Fatal("wrong cleanup identity")
	}
}
