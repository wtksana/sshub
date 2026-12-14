package highlight

import (
	"fmt"
	"sync"
)

// Date shapes are deliberately bounded; this is highlighting, not calendar validation.
const datePattern = `(?:[0-9]{4}[-/][0-9]{2}[-/][0-9]{2}(?:[T ][0-9]{2}:[0-9]{2}:[0-9]{2}(?:[.,][0-9]{1,9})?(?:Z|[+-][0-9]{2}:?[0-9]{2})?)?|[0-9]{2}:[0-9]{2}:[0-9]{2}(?:[.,][0-9]{1,9})?(?:Z|[+-][0-9]{2}:?[0-9]{2})?)`

type Preset struct {
	ID, Pattern           string
	LightColor, DarkColor string
}

// Presets returns a fresh list in matching priority order.
func Presets() []Preset {
	return []Preset{
		{"trace", "(?i)trace", "#57606A", "#8B949E"},
		{"debug", "(?i)debug", "#8250DF", "#BC8CFF"},
		{"info", "(?i)info", "#1A7F37", "#3FB950"},
		{"warn", "(?i)warn(?:ing)?", "#9A6700", "#D29922"},
		{"error", "(?i)error", "#CF222E", "#F85149"},
		{"fatal", "(?i)(?:fatal|panic)", "#CF222E", "#F85149"},
		{"date", datePattern, "#0969DA", "#58A6FF"},
	}
}

// PresetCost reserves all presets, including disabled ones, for configuration validation.
func PresetCost() (int, error) { return presetCost() }

var presetCost = sync.OnceValues(func() (int, error) {
	total := 0
	for _, preset := range Presets() {
		_, cost, err := Compile(preset.Pattern)
		if err != nil {
			return 0, fmt.Errorf("日志高亮预设 %s 编译失败：%w", preset.ID, err)
		}
		total += cost
	}
	if total > MaxTotalInstructions {
		return 0, fmt.Errorf("日志高亮预设超出总指令限制 %d", MaxTotalInstructions)
	}
	return total, nil
})
