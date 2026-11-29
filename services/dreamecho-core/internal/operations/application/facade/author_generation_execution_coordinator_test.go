package facade

import (
	"encoding/json"
	"errors"
	"testing"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
)

func TestAuthorGenerationCoordinatorRequiresAllInstalledDependencies(t *testing.T) {
	if _, e := NewAuthorGenerationCoordinator(AuthorGenerationCoordinatorConfig{}); !errors.Is(e, commerce.ErrPerformanceOperationUnavailable) {
		t.Fatal("missing runtime chain became installed", e)
	}
}
func TestAuthorGenerationCoordinatorBindsExactReviewedQuoteBeforeContent(t *testing.T) {
	var command commerce.CreateAuthoringPerformanceCommand
	var quote commerce.PerformanceQuoteRecord
	quote.Result.Quote.Metadata.QuoteID = "original-quote"
	quote.Result.Quote.Metadata.ETag = "original-tag"
	quote.Result.Quote.Terms.Price.PriceVersion = "original-price"
	quote.Command.Request.Task.InputHash = "original-input"
	quote.Command.Request.Task.InputCanonicalBytes = 17
	raw, _ := json.Marshal(quote.Command.Request.Task)
	taskHash, _ := canonicalHash(raw)
	command.InputHash = "original-input"
	command.InputCanonicalBytes = 17
	command.Request.Acceptance = commerce.PerformanceQuoteAcceptance{Kind: "retail_quote", QuoteID: "original-quote", QuoteTag: "original-tag", PriceVersion: "original-price", TaskHash: taskHash}
	if e := authorGenerationReviewedQuote(command, quote); e != nil {
		t.Fatal("exact reviewed binding rejected", e)
	}
	for _, name := range []string{"quote", "tag", "price", "task", "input", "bytes"} {
		t.Run(name, func(t *testing.T) {
			c := command
			switch name {
			case "quote":
				c.Request.Acceptance.QuoteID = "other"
			case "tag":
				c.Request.Acceptance.QuoteTag = "other"
			case "price":
				c.Request.Acceptance.PriceVersion = "other"
			case "task":
				c.Request.Acceptance.TaskHash = "other"
			case "input":
				c.InputHash = "other"
			case "bytes":
				c.InputCanonicalBytes++
			}
			if !errors.Is(authorGenerationReviewedQuote(c, quote), commerce.ErrPerformanceOperationConflict) {
				t.Fatal("unreviewed binding accepted", name)
			}
		})
	}
}
