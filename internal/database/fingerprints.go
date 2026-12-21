package database

import "github.com/tubblelive/star/internal/fingerprint"

type Fingerprint struct {
	FingerprintVersion      *int    `json:"fingerprint_version" db:"fingerprint_version"`
	FingerprintStable       *string `json:"fingerprint_stable" db:"fingerprint_stable"`
	FingerprintCrossBrowser *string `json:"fingerprint_cross_browser" db:"fingerprint_cross_browser"`
	FingerprintFull         *string `json:"fingerprint_full" db:"fingerprint_full"`
}

func FingerprintOf(result *fingerprint.Result) Fingerprint {
	if result == nil {
		return Fingerprint{}
	}

	fingerprint := Fingerprint{
		FingerprintVersion:      &result.Version,
		FingerprintCrossBrowser: &result.IDs.CrossBrowser,
		FingerprintFull:         &result.IDs.Full,
	}

	if result.IDs.Stable != "" {
		fingerprint.FingerprintStable = &result.IDs.Stable
	}

	return fingerprint
}

func (f Fingerprint) Matches(result *fingerprint.Result) bool {
	if f.FingerprintStable == nil || f.FingerprintVersion == nil || result == nil {
		return false
	}

	return *f.FingerprintVersion == result.Version && *f.FingerprintStable == result.IDs.Stable
}

func (f Fingerprint) Newer() bool {
	return f.FingerprintVersion != nil && *f.FingerprintVersion > fingerprint.Version
}
