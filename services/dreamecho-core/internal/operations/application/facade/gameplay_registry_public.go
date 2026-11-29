package facade

import "context"

func (p *PublicCore) getGameplayComponentCatalog(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if !p.contentReady() {
		return PublicResponse{}, unavailable()
	}
	var raw []byte
	k, err := p.config.UnitOfWork.Within(ctx, ownerScope(r.Subject), func(tx context.Context) error {
		if e := p.contentAuthorize(tx, r); e != nil {
			return e
		}
		if e := p.contentAuthority(tx, r, false); e != nil {
			return e
		}
		var e error
		raw, e = p.config.Content.ReadGameplayComponentCatalog()
		if e != nil {
			return e
		}
		if len(raw) > 65536 || p.config.Validator.Validate("#/$defs/GameplayComponentCatalogV1", raw) != nil {
			return ErrInconsistent
		}
		return p.contentAdmission(tx, r)
	})
	if k != Committed {
		return PublicResponse{}, unavailable()
	}
	if err != nil {
		return PublicResponse{}, contentPublicError(err)
	}
	return PublicResponse{Status: 200, Body: raw}, nil
}
