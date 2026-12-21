package fingerprint

import (
	"regexp"
	"slices"
	"strings"
)

var parenthetical = regexp.MustCompile(`\s*\([^()]*\)`)
var driverSuffix = regexp.MustCompile(`(?i)\s+(direct3d|d3d\d|vs_\d|ps_\d|opengl|vulkan|metal|gles)\b.*$`)

func field(value any, path ...string) any {
	current := value
	for _, key := range path {
		object, ok := current.(map[string]any)
		if !ok {
			return nil
		}

		current = object[key]
	}

	return current
}

func text(value any, path ...string) string {
	result, _ := field(value, path...).(string)
	return result
}

func list(value any, path ...string) []any {
	result, _ := field(value, path...).([]any)
	return result
}

func compact(values map[string]any) map[string]any {
	for key, value := range values {
		switch typed := value.(type) {
		case nil:
			delete(values, key)
		case string:
			if typed == "" {
				delete(values, key)
			}
		case map[string]any:
			if len(typed) == 0 {
				delete(values, key)
			}
		}
	}

	if len(values) == 0 {
		return nil
	}

	return values
}

func splitTopLevel(value string) []string {
	parts := []string{}
	depth := 0
	start := 0

	for index, char := range value {
		switch char {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(value[start:index]))
				start = index + 1
			}
		}
	}

	return append(parts, strings.TrimSpace(value[start:]))
}

func gpuRenderer(webgl any) string {
	renderer := text(webgl, "unmasked_renderer")
	if renderer == "" {
		renderer = text(webgl, "renderer")
	}

	if inner, ok := strings.CutPrefix(renderer, "ANGLE ("); ok {
		parts := splitTopLevel(strings.TrimSuffix(inner, ")"))
		if len(parts) >= 2 {
			renderer = parts[1]
		}
	}

	renderer = strings.TrimSuffix(renderer, ", or similar")
	for parenthetical.MatchString(renderer) {
		renderer = parenthetical.ReplaceAllString(renderer, "")
	}

	renderer = driverSuffix.ReplaceAllString(renderer, "")
	renderer = strings.TrimPrefix(strings.ToLower(renderer), "mesa ")

	return strings.Join(strings.Fields(renderer), " ")
}

func gpuVendor(webgl any) string {
	if webgl == nil {
		return ""
	}

	description := strings.ToLower(strings.Join([]string{
		text(webgl, "unmasked_renderer"),
		text(webgl, "renderer"),
		text(webgl, "unmasked_vendor"),
		text(webgl, "vendor"),
	}, " "))

	vendors := [][2]string{
		{"swiftshader", "software"},
		{"llvmpipe", "software"},
		{"softpipe", "software"},
		{"microsoft basic", "software"},
		{"nvidia", "nvidia"},
		{"geforce", "nvidia"},
		{"quadro", "nvidia"},
		{"radeon", "amd"},
		{"amd", "amd"},
		{"intel", "intel"},
		{"apple", "apple"},
		{"adreno", "qualcomm"},
		{"qualcomm", "qualcomm"},
		{"mali", "arm"},
		{"powervr", "imagination"},
		{"virtualbox", "virtual"},
		{"vmware", "virtual"},
		{"parallels", "virtual"},
	}

	for _, vendor := range vendors {
		if strings.Contains(description, vendor[0]) {
			return vendor[1]
		}
	}

	return "unknown"
}

func osFamily(value string) string {
	lowered := strings.ToLower(value)

	families := [][2]string{
		{"android", "android"},
		{"iphone", "ios"},
		{"ipad", "ios"},
		{"ipod", "ios"},
		{"ios", "ios"},
		{"win", "windows"},
		{"mac", "macos"},
		{"cros", "chromeos"},
		{"chrome os", "chromeos"},
		{"linux", "linux"},
		{"freebsd", "bsd"},
		{"openbsd", "bsd"},
	}

	for _, family := range families {
		if strings.Contains(lowered, family[0]) {
			return family[1]
		}
	}

	return ""
}

func platformName(navigator any) string {
	platform := text(navigator, "platform")
	touchPoints, _ := field(navigator, "max_touch_points").(float64)
	family := osFamily(platform)

	if family == "ios" || family == "macos" && touchPoints > 1 {
		return "iOS"
	}

	if family == "android" || family == "linux" && touchPoints > 1 {
		return "Android"
	}

	return platform
}

func unaliasedFonts(fonts any) any {
	installed, ok := fonts.([]any)
	if !ok {
		return nil
	}

	aliased := []any{
		"Arial",
		"Arial Narrow",
		"Arimo",
		"Bookman Old Style",
		"C059",
		"Caladea",
		"Calibri",
		"Cambria",
		"Carlito",
		"Century Schoolbook",
		"Courier",
		"Courier New",
		"Cousine",
		"Gelasio",
		"Georgia",
		"Helvetica",
		"Liberation Mono",
		"Liberation Sans",
		"Liberation Serif",
		"Nimbus Mono PS",
		"Nimbus Roman",
		"Nimbus Sans",
		"P052",
		"Palatino",
		"Palatino Linotype",
		"Symbol",
		"TeX Gyre Heros",
		"TeX Gyre Termes",
		"Times",
		"Times New Roman",
		"Tinos",
		"URW Bookman",
		"URW Gothic",
		"Z003",
		"Zapf Dingbats",
	}

	return slices.DeleteFunc(slices.Clone(installed), func(font any) bool {
		return slices.Contains(aliased, font)
	})
}
