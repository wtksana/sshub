package desktop

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/plugins/terminal"
	layout "sshub/internal/workspace"
)

func TestCommandConfirmationBindsPaneAndSession(t *testing.T) {
	a := &app{layout: layout.New()}
	key, _ := a.layout.Add("one")
	one := &sessionTab{key: key, term: new(terminal.Terminal), status: "已连接", command: commandBar{confirm: true, skipHistory: true}}
	key, _ = a.layout.Add("two")
	two := &sessionTab{key: key}
	a.tabs = []*sessionTab{one, two}
	a.layout.Activate(one.key)
	a.submitCommand(one, "echo one", false)
	if a.sendCommand == nil || !a.commandTargetValid(a.sendCommand) {
		t.Fatal("active terminal cannot be confirmed")
	}
	old := a.sendCommand
	one.command.skipHistory = false
	if old.text != "echo one" || !old.skipHistory || old.clearDraft {
		t.Fatal("confirmation did not capture text and history choice at submission")
	}
	a.layout.Activate(two.key)
	a.checkCommandConfirmation()
	a.layout.Activate(one.key)
	if a.sendCommand != nil {
		t.Fatal("switching away and back revived confirmation")
	}
	one.attempt++
	if a.commandTargetValid(old) {
		t.Fatal("old handshake generation remained valid")
	}
	a.submitCommand(one, "echo one", false)
	if err := a.layout.Split("horizontal"); err != nil {
		t.Fatal(err)
	}
	a.checkCommandConfirmation()
	if a.sendCommand != nil {
		t.Fatal("switching to empty pane preserved old confirmation")
	}
	a.layout.Activate(one.key)
	a.submitCommand(one, "echo one\necho two", true)
	if a.sendCommand != nil {
		t.Fatal("multiline command opened a send confirmation")
	}
}

func TestMatchingCommandsPreservesPrefixAndHistoryOrder(t *testing.T) {
	commands := []string{"Echo A", "echo A", "echo", " echo A", "echo 中文"}
	for _, tt := range []struct {
		prefix string
		want   []string
	}{
		{"", nil}, {"echo", []string{"echo A", "echo 中文"}}, {" echo", []string{" echo A"}}, {"echo\n", nil},
	} {
		if got := matchingCommands(commands, tt.prefix); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("matchingCommands(%q) = %q, want %q", tt.prefix, got, tt.want)
		}
	}
}
