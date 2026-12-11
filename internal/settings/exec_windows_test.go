package settings

import "testing"

func TestEditorCommandBoundsWaitForInheritedPipes(t *testing.T) {
	cmd := editorCommand(t.Context(), "", "code.exe", "--list-extensions")
	if cmd.WaitDelay <= 0 {
		t.Fatal("an editor child process can keep stdout open after the command times out")
	}
}
