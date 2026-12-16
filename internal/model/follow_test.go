package model

import "testing"

func TestFollowRule(t *testing.T) {
	s := Settings{FollowExclude: `^(KeePassXC\.exe|com\.example\..+)$`}
	match, e := s.FollowRule()
	if e != nil || match("") || !match("notepad.exe") || match("keepassxc.EXE") || match("com.example.App") {
		t.Fatal("default or exclusion")
	}
	s.Follow = "mail.exe, KeePassXC.exe"
	match, _ = s.FollowRule()
	if !match("MAIL.exe") || match("KeePassXC.exe") || match("notepad.exe") {
		t.Fatal("legacy")
	}
	s.FollowExclude = "["
	if s.ValidateForSave() == nil {
		t.Fatal("invalid regex")
	}
	s.FollowMode = "off"
	if m, _ := s.FollowRule(); m != nil {
		t.Fatal("disabled")
	}
}
