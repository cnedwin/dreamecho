package domain

import (
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"net/url"
)

var testEvidenceCodec = EvidenceCodec{Canonical: jsoncanonicalizer.Transform, CheckoutURL: func(value, origin string) bool {
	u, e := url.Parse(value)
	base, be := url.Parse(origin)
	return e == nil && be == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Fragment == "" && u.Opaque == "" && u.Scheme == base.Scheme && u.Host == base.Host && base.Path == "" && base.RawQuery == "" && len(value) <= 2048
}}
