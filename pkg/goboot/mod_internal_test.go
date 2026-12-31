package goboot

import (
	"testing"

	"golang.org/x/mod/modfile"
)

func TestSetLocalReplacementPathHandlesNilSyntax(t *testing.T) {
	t.Parallel()

	replacement := &modfile.Replace{}
	replacement.Old.Path = "example.com/old"
	replacement.New.Path = "../old"

	setLocalReplacementPath(replacement, "/abs/old")

	if replacement.New.Path != "/abs/old" {
		t.Fatalf("expected updated New.Path, got %q", replacement.New.Path)
	}
}
