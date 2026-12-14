package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDiagnosticsAreOptInAndNeverOverwrite(t *testing.T) {
	t.Setenv("SSHUB_DIAGNOSTICS", "")
	if openDiagnostics() != nil {
		t.Fatal("diagnostics enabled by default")
	}
	path := filepath.Join(t.TempDir(), "diagnostics.jsonl")
	t.Setenv("SSHUB_DIAGNOSTICS", path)
	d := openDiagnostics()
	if d == nil {
		t.Fatal("diagnostics missing")
	}
	d.ready = time.Now()
	a := &app{diagnostics: d}
	a.sampleDiagnostics()
	close(d.queue)
	<-d.done
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var sample diagnosticSample
	if err = json.Unmarshal(data, &sample); err != nil || sample.ReadyAt.IsZero() {
		t.Fatal("missing readiness sample", err)
	}
	if openDiagnostics() != nil {
		t.Fatal("diagnostics overwrote existing file")
	}
	got, _ := os.ReadFile(path)
	if string(got) != string(data) {
		t.Fatal("original data changed")
	}
}
