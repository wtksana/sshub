package highlight

import "testing"

func TestPresetCompatibility(t *testing.T) {
	want := []struct {
		id, light, dark, example string
		cost                     int
	}{
		{"trace", "#57606A", "#8B949E", "TRACE", 7},
		{"debug", "#8250DF", "#BC8CFF", "debug", 7},
		{"info", "#1A7F37", "#3FB950", "Info", 6},
		{"warn", "#9A6700", "#D29922", "WARNING", 10},
		{"error", "#CF222E", "#F85149", "Error", 7},
		{"fatal", "#CF222E", "#F85149", "PANIC", 13},
		{"date", "#0969DA", "#58A6FF", "2026-12-14T12:34:56Z", 89},
	}
	presets := Presets()
	if len(presets) != len(want) {
		t.Fatalf("got %d presets", len(presets))
	}
	total := 0
	for i, w := range want {
		p := presets[i]
		if p.ID != w.id || p.LightColor != w.light || p.DarkColor != w.dark {
			t.Fatalf("preset %d changed: %+v", i, p)
		}
		re, cost, err := Compile(p.Pattern)
		if err != nil || cost != w.cost || re.FindString(w.example) != w.example {
			t.Fatalf("%s: cost %d, error %v", p.ID, cost, err)
		}
		total += cost
	}
	presets[0].Pattern = "["
	if Presets()[0].Pattern == "[" {
		t.Fatal("caller mutated shared presets")
	}
	if got, err := PresetCost(); err != nil || got != total || got != 139 {
		t.Fatalf("reserved %d of %d, error %v", got, total, err)
	}
}
