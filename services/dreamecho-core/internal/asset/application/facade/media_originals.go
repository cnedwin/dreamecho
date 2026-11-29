package facade

import (
	"context"

	"dreamecho.local/core/internal/asset/domain"
	"dreamecho.local/core/internal/asset/ports"
	identity "dreamecho.local/core/internal/identity/application/facade"
)

type ShareSnapshot = domain.ShareSnapshot
type LicenseSnapshot = domain.LicenseSnapshot
type ErasureSnapshot = domain.ErasureSnapshot

func (s *Service) originalReader() (ports.MediaOriginalReader, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	r, ok := s.config.Repository.(ports.MediaOriginalReader)
	if !ok {
		return nil, ErrUnavailable
	}
	return r, nil
}

func (s *Service) InspectLifecycle(ctx context.Context, sub identity.Subject, asset, command, action string) (LifecycleReceipt, error) {
	r, err := s.originalReader()
	if err != nil {
		return LifecycleReceipt{}, err
	}
	if !typed(asset, "asset") || !typed(command, "operation") || (action != "erase" && action != "revoke") {
		return LifecycleReceipt{}, ErrInvalid
	}
	var result LifecycleReceipt
	err = s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		var e error
		result, e = r.InspectLifecycle(tx, owner(sub), asset, command, action)
		return e
	})
	return result, err
}

func (s *Service) InspectShare(ctx context.Context, sub identity.Subject, q PlaytestShare) (ShareSnapshot, error) {
	r, err := s.originalReader()
	if err != nil {
		return ShareSnapshot{}, err
	}
	if !typed(q.AssetID, "asset") || !typed(q.GrantID, "playtestgrant") || q.AssetVersion < 1 || q.AssetVersion > 9007199254740991 || q.ExpiresAt.IsZero() {
		return ShareSnapshot{}, ErrInvalid
	}
	var result ShareSnapshot
	err = s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error { var e error; result, e = r.InspectShare(tx, owner(sub), q); return e })
	return result, err
}

func (s *Service) InspectLicense(ctx context.Context, sub identity.Subject, id, version string) (LicenseSnapshot, error) {
	r, err := s.originalReader()
	if err != nil {
		return LicenseSnapshot{}, err
	}
	if !typed(id, "license") || !hashPattern.MatchString(version) {
		return LicenseSnapshot{}, ErrInvalid
	}
	var result LicenseSnapshot
	err = s.transactAs(ctx, scope(sub), sub, "OPERATOR", func(tx context.Context) error {
		var e error
		result, e = r.InspectLicense(tx, owner(sub), id, version)
		return e
	})
	return result, err
}

func (s *Service) InspectErasure(ctx context.Context, sub identity.Subject, id string) (ErasureSnapshot, error) {
	r, err := s.originalReader()
	if err != nil {
		return ErasureSnapshot{}, err
	}
	if !typed(id, "asset") {
		return ErasureSnapshot{}, ErrInvalid
	}
	var result ErasureSnapshot
	err = s.transactAs(ctx, scope(sub), sub, "AUTHOR", func(tx context.Context) error {
		var e error
		result, e = r.InspectErasure(tx, owner(sub), id)
		return e
	})
	return result, err
}
