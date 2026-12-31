package token

import (
	"encoding/json"
	"errors"
	"maps"

	"github.com/go-jose/go-jose/v4"
	"github.com/tubblelive/star/internal/database"
	"github.com/tubblelive/star/internal/openid"
	"github.com/tubblelive/star/internal/state"
)

var ErrInvalidIDTokenHint = errors.New("the id_token_hint is invalid")

type IDTokenHint struct {
	Subject         string   `json:"sub"`
	Audience        Audience `json:"aud"`
	AuthorizedParty string   `json:"azp"`
	Issuer          string   `json:"iss"`
}

func CreateIDToken(
	server *state.StarServer,
	session *database.Session,
	application *database.Application,
	claims map[string]any,
	nonce *string,
) (JWT, error) {
	fields := maps.Clone(claims)
	if fields == nil {
		fields = map[string]any{}
	}

	fields["sub"] = session.UserID
	fields["sid"] = session.FamilyID
	fields["aud"] = application.ClientID
	fields["azp"] = application.ClientID
	fields["auth_time"] = session.AuthenticatedAt.Unix()

	if session.ImpersonatorID != nil {
		fields[openid.ImpersonatorClaim] = *session.ImpersonatorID
	}

	if nonce != nil {
		fields["nonce"] = *nonce
	}

	return createJWT(server, JWTOptions{
		Type:      TypeJWT,
		Algorithm: application.SigningAlgorithm,
		Duration:  application.TokenDuration.Duration(),
		Fields:    fields,
	})
}

func VerifyIDTokenHint(state *state.StarServer, jwt string) (*IDTokenHint, error) {
	signature, publicKey, err := parseSigned(state, jwt)
	if err != nil {
		return nil, ErrInvalidIDTokenHint
	}

	if signature.Signatures[0].Protected.ExtraHeaders[jose.HeaderType] != string(TypeJWT) {
		return nil, ErrInvalidIDTokenHint
	}

	data, err := signature.Verify(publicKey)
	if err != nil {
		return nil, ErrInvalidIDTokenHint
	}

	var hint IDTokenHint
	if err := json.Unmarshal(data, &hint); err != nil {
		return nil, ErrInvalidIDTokenHint
	}

	trusted := hint.Issuer == state.Config.ServerURL && hint.Subject != "" && len(hint.Audience) > 0
	if !trusted {
		return nil, ErrInvalidIDTokenHint
	}

	return &hint, nil
}

func (hint *IDTokenHint) ClientID() string {
	if hint.AuthorizedParty != "" {
		return hint.AuthorizedParty
	}

	return hint.Audience[0]
}
