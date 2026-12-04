package importer

import (
	"errors"
	"strings"

	"github.com/tubblelive/star/internal/database"
)

type claims struct {
	ids       map[string]bool
	names     map[string]bool
	addresses map[string]bool
}

func newClaims() *claims {
	return &claims{ids: map[string]bool{}, names: map[string]bool{}, addresses: map[string]bool{}}
}

func (c *claims) claim(identity database.ImportedIdentity) error {
	name := strings.ToLower(identity.User.Name)
	addresses := identity.VerifiedAddresses()

	if c.ids[identity.User.ID] {
		return errors.New("id appears more than once in this batch")
	} else if c.names[name] {
		return errors.New("username appears more than once in this batch")
	}

	for _, address := range addresses {
		if c.addresses[address] {
			return errors.New("a verified email appears more than once in this batch")
		}
	}

	c.ids[identity.User.ID] = true
	c.names[name] = true

	for _, address := range addresses {
		c.addresses[address] = true
	}

	return nil
}
