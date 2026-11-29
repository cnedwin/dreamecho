package domain

import (
	"go/parser"
	"go/token"
	"strconv"
	"testing"
)

func TestCommerceEvidenceDomainHasNoExternalCodecs(t *testing.T) {
	for _, file := range []string{"provider_billing.go", "retail_purchase.go"} {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if path == "net/url" || path == "github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer" {
				t.Errorf("%s imports external codec %s", file, path)
			}
		}
	}
}
