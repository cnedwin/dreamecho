package ports

import "dreamecho.local/core/internal/content/domain"

type PlaytestGrantDecoder interface {
	DecodePlaytestGrantCreate(string, []byte) (domain.DecodedPlaytestGrant, error)
	DecodePlaytestGrantRevoke(string, string, []byte) (domain.DecodedPlaytestGrant, error)
}

type PlaytestGrantHasher interface {
	SealPlaytestVersion(domain.PlaytestContentOwner, string, domain.RevisionMetadata, domain.PlaytestProjection) (domain.PlaytestVersionMetadata, error)
	HashPlaytestViewerBinding(domain.PlaytestViewerBinding) (string, error)
	PlaytestGrantETag(domain.PlaytestContentOwner, domain.PlaytestViewerBinding, domain.PlaytestGrantMetadata, uint64) (string, error)
}

type PlaytestGrantCodec interface {
	PlaytestGrantDecoder
	PlaytestGrantHasher
}
