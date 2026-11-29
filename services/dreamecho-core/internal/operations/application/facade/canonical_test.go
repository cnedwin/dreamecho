package facade

import (
	"encoding/json"
	"testing"
)

func request(c AcceptCommand) []byte {
	b, _ := json.Marshal(map[string]any{"clientMessageId": c.ClientMessageID, "locale": c.Locale, "expectedWorldRevision": c.ExpectedRevision, "intent": json.RawMessage(c.IntentJSON), "priceAcceptance": map[string]string{"kind": "quote", "acceptedQuoteId": c.QuoteID}})
	return b
}
func TestOriginalFingerprintBindsWholeBusinessBody(t *testing.T) {
	s := Scope{InstanceID: "instance", BranchID: "branch"}
	c := AcceptCommand{ClientMessageID: "client", Locale: "en", IntentJSON: []byte(`{"type":"say","text":"hello"}`)}
	c.RequestJSON = request(c)
	a, e := RequestFingerprint(s, c)
	if e != nil {
		t.Fatal(e)
	}
	c.IntentJSON = []byte(`{ "text":"hello", "type":"say" }`)
	c.RequestJSON = request(c)
	b, e := RequestFingerprint(s, c)
	if e != nil || a != b {
		t.Fatal("equivalent intent changed identity")
	}
	c.Locale = "fr"
	c.RequestJSON = request(c)
	b, _ = RequestFingerprint(s, c)
	if a == b {
		t.Fatal("locale not bound")
	}
	c.Locale = "en"
	c.ExpectedRevision = 1
	c.RequestJSON = request(c)
	b, _ = RequestFingerprint(s, c)
	if a == b {
		t.Fatal("revision not bound")
	}
	c.ExpectedRevision = 0
	c.QuoteID = "quote"
	c.RequestJSON = request(c)
	b, _ = RequestFingerprint(s, c)
	if a == b {
		t.Fatal("quote not bound")
	}
	c.RequestJSON = []byte(`{"intent":{"type":"say","type":"choose"}}`)
	if _, e = RequestFingerprint(s, c); e == nil {
		t.Fatal("duplicate key accepted")
	}
}
