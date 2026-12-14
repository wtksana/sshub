package desktop

import (
	"reflect"
	"testing"
)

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
