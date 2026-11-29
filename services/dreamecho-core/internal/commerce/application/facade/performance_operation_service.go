package facade

import (
	"crypto/rand"
	"dreamecho.local/core/internal/commerce/ports"
	"encoding/base32"
	"strings"
)

type PerformanceOperationOptions struct {
	DevelopmentFixtureBenefitsEnabled bool
	NewID                             func(string) string
}
type PerformanceOperationService struct {
	store     ports.PerformanceOperationStore
	validator CanonicalValidator
	options   PerformanceOperationOptions
}

func NewPerformanceOperationService(store ports.PerformanceOperationStore, validator CanonicalValidator, options PerformanceOperationOptions) *PerformanceOperationService {
	if options.NewID == nil {
		options.NewID = func(kind string) string {
			var v [16]byte
			if _, e := rand.Read(v[:]); e != nil {
				return ""
			}
			return "de_" + kind + "_" + strings.ToLower(base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding).EncodeToString(v[:]))
		}
	}
	return &PerformanceOperationService{store: store, validator: validator, options: options}
}
func (s *PerformanceOperationService) ready() bool {
	return s != nil && s.store != nil && s.validator != nil
}
