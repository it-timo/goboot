package goboot

import (
	"testing"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

func TestSetLocalReplacementPathHandlesNilSyntax(t *testing.T) {
	t.Parallel()

	replacement := &modfile.Replace{
		Old: module.Version{Path: "example.com/old"},
		New: module.Version{Path: "../old"},
	}

	setLocalReplacementPath(replacement, "/abs/old")

	if replacement.New.Path != "/abs/old" {
		t.Fatalf("expected updated New.Path, got %q", replacement.New.Path)
	}
}
