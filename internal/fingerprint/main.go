package fingerprint

import (
	"encoding/json"
	"net/http"
	"slices"

	"github.com/tubblelive/star/internal/keyring"
)

type Result struct {
	Version    int               `json:"version"`
	IDs        IDs               `json:"ids"`
	Risk       Risk              `json:"risk"`
	Components map[string]string `json:"components,omitempty"`
}

type Service struct {
	tor  *exitList
	keys *keyring.Keyring
}

func NewService(client *http.Client, keys *keyring.Keyring) *Service {
	return &Service{tor: &exitList{client: client}, keys: keys}
}

func generic(value any) any {
	var decoded any
	encoded, _ := json.Marshal(value)
	json.Unmarshal(encoded, &decoded)

	return decoded
}

func (s *Service) Analyze(payload Payload, request Request) Result {
	values := map[string]any{"http": generic(httpSignal(request))}
	if request.TLS != nil {
		values["tls"] = generic(request.TLS)
	}

	for name, signal := range payload.Signals {
		if signal.Status != StatusOK || !slices.Contains(clientSignals, name) {
			continue
		}

		var value any
		if err := json.Unmarshal(signal.Value, &value); err == nil && value != nil {
			values[name] = value
		}
	}

	agent := request.Header("user-agent")
	findings := payload.Findings

	automation := append(accepted(findings.Automation, automationCodes), automationFindings(values, request, agent)...)
	inconsistencies := append(accepted(findings.Inconsistencies, inconsistencyCodes), inconsistencyFindings(values, request, agent)...)
	tampering := accepted(findings.Tampering, tamperingCodes)
	tor := s.tor.Contains(request.IP)

	ids := IDs{
		Full:         digest("full", values),
		CrossBrowser: digest("cross-browser", crossBrowserComponents(values)),
	}

	interrupted := slices.ContainsFunc(
		[]string{"navigator", "webgl", "webgl_render", "math", "engine", "architecture", "fonts"},
		func(name string) bool {
			return payload.Signals[name].Status == StatusTimeout
		},
	)

	var components map[string]string
	if !interrupted {
		stable := stableComponents(values)
		ids.Stable = digest("stable", stable)
		components = componentDigests(stable)
	}

	return Result{
		Version:    Version,
		IDs:        ids,
		Components: components,
		Risk: Risk{
			Bot:         score(automation),
			Spoofing:    score(inconsistencies),
			AntiDetect:  score(tampering),
			Findings:    slices.Compact(slices.Sorted(slices.Values(slices.Concat(automation, inconsistencies, tampering)))),
			Protections: slices.Compact(slices.Sorted(slices.Values(accepted(findings.Protections, protections)))),
			Tor:         tor != nil && *tor,
		},
	}
}
