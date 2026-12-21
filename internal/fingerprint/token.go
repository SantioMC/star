package fingerprint

import (
	"encoding/json"
	"errors"
	"time"
)

var ErrInvalidToken = errors.New("the fingerprint token is invalid or expired")

type claims struct {
	Result
	ExpiresAt int64 `json:"exp"`
}

func (s *Service) Issue(result Result) (string, time.Time, error) {
	expiresAt := time.Now().Add(time.Minute * 30)
	encoded, err := json.Marshal(claims{Result: result, ExpiresAt: expiresAt.Unix()})

	if err != nil {
		return "", time.Time{}, err
	}

	token, err := s.keys.Encrypt(string(encoded), "fingerprint")
	return token, expiresAt, err
}

func (s *Service) Parse(token string) (*Result, error) {
	if token == "" || len(token) > 4096 {
		return nil, ErrInvalidToken
	}

	decrypted, err := s.keys.DecryptClient(token, "fingerprint")
	if err != nil {
		return nil, ErrInvalidToken
	}

	parsed := claims{}
	if err := json.Unmarshal([]byte(decrypted), &parsed); err != nil {
		return nil, ErrInvalidToken
	}

	if time.Now().Unix() >= parsed.ExpiresAt || parsed.Version != Version {
		return nil, ErrInvalidToken
	}

	return &parsed.Result, nil
}
