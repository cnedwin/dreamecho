//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dreamecho.local/core/internal/commerce/domain"
)

func TestPerformanceQuoteStorageCanonicalHelpersMatchWireOracle(t *testing.T) {
	pool := performanceStorageAdmin(t)
	root := filepath.Join("..", "..", "..", "..", "..", "..", "contracts", "examples", "accepted")
	for _, suffix := range []string{"", "Paid", "AuthorZero"} {
		request, e := os.ReadFile(filepath.Join(root, "CreatePerformanceRetailQuoteRequest"+suffix+".json"))
		if e != nil {
			t.Fatal(e)
		}
		response, e := os.ReadFile(filepath.Join(root, "PerformanceRetailQuoteWriteResultV1"+suffix+".json"))
		if e != nil {
			t.Fatal(e)
		}
		var out domain.PerformanceQuoteWrite
		if e = json.Unmarshal(response, &out); e != nil {
			t.Fatal(e)
		}
		var value any
		if e = json.Unmarshal(request, &value); e != nil {
			t.Fatal(e)
		}
		canonical := performanceTestCanonical(t, value)
		var fp, tag string
		m := out.Quote.Metadata
		e = pool.QueryRow(context.Background(), `SELECT dreamecho_commerce.performance_quote_fingerprint($1,$2),dreamecho_commerce.performance_quote_etag($3,$4,$5,$6)`, out.Receipt.OperationType, string(canonical), m.QuoteID, m.ContentHash, m.IssuedAt, m.ExpiresAt).Scan(&fp, &tag)
		if e != nil || fp != out.Receipt.RequestFingerprint || tag != m.ETag {
			t.Fatalf("SQL helpers differ from canonical wire %s: %s/%s %v", suffix, fp, tag, e)
		}
	}
	for _, limits := range [][4]*uint64{{}, {quoteLimit(0), nil, quoteLimit(1), quoteLimit(domain.MaxPerformanceAccountCounter)}, {quoteLimit(domain.MaxPerformanceAccountCounter), quoteLimit(0), quoteLimit(0), quoteLimit(1)}} {
		for _, period := range []bool{false, true} {
			r := quoteQuotaRule()
			r.DailyFreeLimit, r.DailyHardLimit, r.MonthlyFreeLimit, r.MonthlyHardLimit = limits[0], limits[1], limits[2], limits[3]
			basis := domain.PerformanceQuoteFreeBasis{Rule: r}
			if period {
				basis.PeriodID = performanceTestID(t, "entitlement_period")
				basis.GrantOperationID = performanceTestID(t, "operation")
			}
			canonical := performanceTestCanonical(t, basis)
			want := performanceRawHash(canonical)
			var got string
			if e := pool.QueryRow(context.Background(), `SELECT dreamecho_commerce.performance_quote_free_basis_hash($1::jsonb)`, string(canonical)).Scan(&got); e != nil || got != want {
				t.Fatalf("fixed-schema free-candidate SQL JCS differs: %s != %s %v", got, want, e)
			}
		}
	}
	// The quote tag uses exact raw instants; nanosecond wire metadata is never
	// silently converted to a rounded PostgreSQL timestamp before hashing.
	issued, expires := "2026-10-31T12:34:56.123456789Z", "2026-10-31T12:35:56.987654321Z"
	id, h := performanceTestID(t, "perfquote"), "sha256:"+strings.Repeat("b", 64)
	want := `"dreamecho-performance-quote-` + performanceRawHash(performanceTestCanonical(t, map[string]any{"quoteId": id, "contentHash": h, "issuedAt": issued, "expiresAt": expires}))[7:] + `"`
	var got string
	if e := pool.QueryRow(context.Background(), `SELECT dreamecho_commerce.performance_quote_etag($1,$2,$3,$4)`, id, h, issued, expires).Scan(&got); e != nil || got != want {
		t.Fatalf("nanosecond metadata tag mismatch: %s != %s %v", got, want, e)
	}
}

func quoteLimit(v uint64) *uint64 { return &v }
