package facade

import "dreamecho.local/core/internal/asset/application/codec"

func ImageVideoIdentityHash(v ImageVideoStageIdentity) (string, error) {
	return codec.ImageVideoIdentityHash(v)
}
