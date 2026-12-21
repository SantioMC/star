package fingerprint

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

const Version = 1

type IDs struct {
	Stable       string `json:"stable"`
	CrossBrowser string `json:"cross_browser"`
	Full         string `json:"full"`
}

func digest(kind string, value any) string {
	encoded, _ := json.Marshal(value)
	sum := sha256.Sum256(append(fmt.Appendf(nil, "star/fingerprint/v%d/%s:", Version, kind), encoded...))

	return hex.EncodeToString(sum[:16])
}

func cores(navigator any, tiered bool) any {
	count, ok := field(navigator, "hardware_concurrency").(float64)
	if !ok || !tiered {
		return field(navigator, "hardware_concurrency")
	}

	if count >= 8 {
		return 8
	}

	return 4
}

func stableComponents(values map[string]any) map[string]any {
	webgl := values["webgl"]
	navigator := values["navigator"]

	return compact(map[string]any{
		"navigator": compact(map[string]any{
			"platform":             platformName(navigator),
			"hardware_concurrency": cores(navigator, text(values["engine"], "name") == "spidermonkey"),
			"device_memory":        field(navigator, "device_memory"),
			"max_touch_points":     field(navigator, "max_touch_points"),
		}),
		"webgl": compact(map[string]any{
			"gpu":        gpuRenderer(webgl),
			"vendor":     gpuVendor(webgl),
			"parameters": field(webgl, "parameters"),
			"precision":  field(webgl, "precision"),
		}),
		"webgl_render": values["webgl_render"],
		"math":         values["math"],
		"engine":       values["engine"],
		"architecture": values["architecture"],
		"fonts":        values["fonts"],
	})
}

func componentDigests(components map[string]any) map[string]string {
	digests := map[string]string{}
	for name, value := range components {
		nested, ok := value.(map[string]any)
		if !ok {
			digests[name] = digest("component", value)[:8]
			continue
		}

		for key, inner := range nested {
			digests[name+"."+key] = digest("component", inner)[:8]
		}
	}

	return digests
}

func crossBrowserComponents(values map[string]any) map[string]any {
	navigator := values["navigator"]

	return compact(map[string]any{
		"navigator": compact(map[string]any{
			"os":                   osFamily(platformName(navigator)),
			"hardware_concurrency": cores(navigator, true),
			"max_touch_points":     field(navigator, "max_touch_points"),
		}),
		"webgl":        gpuVendor(values["webgl"]),
		"architecture": values["architecture"],
		"timezone":     field(values["timezone"], "zone"),
		"fonts":        unaliasedFonts(values["fonts"]),
	})
}
