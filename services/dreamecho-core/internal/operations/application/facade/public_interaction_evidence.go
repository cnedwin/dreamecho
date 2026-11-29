package facade

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	identity "dreamecho.local/core/internal/identity/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// InteractionEvidenceApplication is installed only for authenticated OPERATOR
// operations. It never borrows a player's scope and never invokes execution.
type InspectionAuthorityConfig struct {
	RuntimeMetrics        *RuntimeMetrics
	CurrentAuthorityCheck func(context.Context, domain.Scope) error
}

type InteractionEvidenceApplication struct {
	metrics        *RuntimeMetrics
	authorityCheck func(context.Context, domain.Scope) error
	unit           ports.UnitOfWork
	store          ports.InteractionEvidenceStore
	identity       *identity.Service
	validator      CanonicalValidator
	key            []byte
	next           PublicApplication
}

func NewInteractionEvidenceApplication(unit ports.UnitOfWork, store ports.InteractionEvidenceStore, id *identity.Service, validator CanonicalValidator, key []byte, next PublicApplication, authority InspectionAuthorityConfig) (*InteractionEvidenceApplication, error) {
	if unit == nil || store == nil || id == nil || validator == nil || len(key) < 32 || authority.CurrentAuthorityCheck == nil {
		return nil, ErrInvalid
	}
	return &InteractionEvidenceApplication{unit: unit, store: store, identity: id, validator: validator, key: append([]byte(nil), key...), next: next, authorityCheck: authority.CurrentAuthorityCheck, metrics: authority.RuntimeMetrics}, nil
}

type inspectionCursor struct {
	Tenant, Operator, Region        string
	Epoch, Authorization, Watermark uint64
	FilterHash                      string
	From, To, BeforeAt              time.Time
	BeforeTurnID                    string
	ExpiresAt                       time.Time
}

func inspectionID(value, kind string) bool {
	return regexp.MustCompile(`^de_` + kind + `_[0-9a-hjkmnp-tv-z]{26}$`).MatchString(value)
}
func (a *InteractionEvidenceApplication) sign(c inspectionCursor) (string, error) {
	b, e := json.Marshal(c)
	if e != nil {
		return "", e
	}
	m := hmac.New(sha256.New, a.key)
	m.Write(b)
	return base64.RawURLEncoding.EncodeToString(b) + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil)), nil
}
func (a *InteractionEvidenceApplication) decode(value string) (inspectionCursor, error) {
	var c inspectionCursor
	if len(value) > 4096 {
		return c, ErrInvalid
	}
	parts := strings.Split(value, ".")
	if len(parts) != 2 {
		return c, ErrInvalid
	}
	b, e := base64.RawURLEncoding.DecodeString(parts[0])
	if e != nil {
		return c, ErrInvalid
	}
	sig, e := base64.RawURLEncoding.DecodeString(parts[1])
	if e != nil {
		return c, ErrInvalid
	}
	m := hmac.New(sha256.New, a.key)
	m.Write(b)
	if !hmac.Equal(sig, m.Sum(nil)) {
		return c, ErrInvalid
	}
	if json.Unmarshal(b, &c) != nil || !c.ExpiresAt.After(time.Now()) {
		return c, ErrInvalid
	}
	return c, nil
}
func (a *InteractionEvidenceApplication) query(r PublicRequest) (domain.InteractionEvidenceQuery, string, error) {
	p := r.Parameters
	q := domain.InteractionEvidenceQuery{PlayerID: p["playerId"], ContentWorldVersionID: p["contentWorldVersionId"], InstanceID: p["instanceId"], BranchID: p["branchId"], CharacterID: p["characterId"], TurnID: p["turnId"], RunID: p["runId"], EventID: p["eventId"], Status: p["status"], Limit: 25}
	var e error
	for key, kind := range map[string]string{"playerId": "principal", "contentWorldVersionId": "(worldversion|version)", "instanceId": "instance", "branchId": "branch", "characterId": "character", "turnId": "turn", "runId": "run", "eventId": "event"} {
		if p[key] != "" && !inspectionID(p[key], kind) {
			return q, "", ErrInvalid
		}
	}
	if q.Status != "" && !strings.Contains("|ACCEPTED|RUNNING|RECONCILING|COMMITTED|FAILED|CONFLICTED|CANCELED|EXPIRED|REJECTED|", "|"+q.Status+"|") {
		return q, "", ErrInvalid
	}
	if p["limit"] != "" {
		q.Limit, e = strconv.Atoi(p["limit"])
		if e != nil || q.Limit < 1 || q.Limit > 100 {
			return q, "", ErrInvalid
		}
	}
	c := inspectionCursor{}
	if p["cursor"] != "" {
		c, e = a.decode(p["cursor"])
		if e != nil {
			return q, "", e
		}
	}
	q.To = time.Now().UTC()
	if !c.To.IsZero() {
		q.To = c.To
	}
	if p["to"] != "" {
		q.To, e = time.Parse(time.RFC3339Nano, p["to"])
		if e != nil {
			return q, "", ErrInvalid
		}
	}
	q.From = q.To.Add(-24 * time.Hour)
	if !c.From.IsZero() {
		q.From = c.From
	}
	if p["from"] != "" {
		q.From, e = time.Parse(time.RFC3339Nano, p["from"])
		if e != nil {
			return q, "", ErrInvalid
		}
	}
	if !q.From.Before(q.To) || q.To.Sub(q.From) > 31*24*time.Hour || q.To.After(time.Now().Add(time.Minute)) {
		return q, "", ErrInvalid
	}
	b, _ := json.Marshal(q)
	h := sha256.Sum256(b)
	filter := hex.EncodeToString(h[:])
	if p["cursor"] != "" {
		s := r.Subject
		if c.Tenant != s.TenantID || c.Operator != s.PrincipalID || c.Region != s.Region || c.Epoch != s.SessionEpoch || c.Authorization != s.AuthorizationVersion || c.FilterHash != filter {
			return q, "", ErrInvalid
		}
		q.Watermark = c.Watermark
		q.BeforeAt = c.BeforeAt
		q.BeforeTurnID = c.BeforeTurnID
	}
	return q, filter, nil
}
func (a *InteractionEvidenceApplication) Execute(ctx context.Context, r PublicRequest) (PublicResponse, error) {
	if r.OperationID == "readRuntimeMetrics" {
		return a.runtimeMetricsReport(ctx, r)
	}
	if r.OperationID == "readFinanceReport" {
		return a.financeReport(ctx, r)
	}
	if r.OperationID == "readUsageReport" {
		return a.usageReport(ctx, r)
	}
	if r.OperationID != "listPlayerInteractions" && r.OperationID != "getPlayerInteraction" {
		if a.next != nil {
			return a.next.Execute(ctx, r)
		}
		return PublicResponse{}, unavailable()
	}
	var q domain.InteractionEvidenceQuery
	var filter string
	var err error
	if r.OperationID == "listPlayerInteractions" {
		q, filter, err = a.query(r)
	} else if !inspectionID(r.Parameters["turnId"], "turn") {
		err = ErrInvalid
	}
	if err != nil {
		return PublicResponse{}, publicError(err)
	}
	o := domain.InspectionOperator{Scope: ownerScope(r.Subject), SessionEpoch: r.Subject.SessionEpoch, AuthorizationVersion: r.Subject.AuthorizationVersion}
	var body []byte
	var value any
	def := "InteractionEvidenceDetailV1"
	k, err := a.unit.Within(WithSubject(ctx, r.Subject, "OPERATOR"), o.Scope, func(tx context.Context) error {
		if e := a.identity.AuthorizeInTransaction(tx, r.Subject, "OPERATOR", time.Now()); e != nil {
			return e
		}
		if e := a.authorityCheck(tx, o.Scope); e != nil {
			return e
		}
		if r.OperationID == "listPlayerInteractions" {
			p, e := a.store.ListInteractionEvidence(tx, o, q)
			if e != nil {
				return e
			}
			if p.HasMore {
				p.NextCursor, e = a.sign(inspectionCursor{Tenant: r.Subject.TenantID, Operator: r.Subject.PrincipalID, Region: r.Subject.Region, Epoch: r.Subject.SessionEpoch, Authorization: r.Subject.AuthorizationVersion, Watermark: p.ProjectionWatermark, FilterHash: filter, From: q.From, To: q.To, BeforeAt: p.LastAt, BeforeTurnID: p.LastTurnID, ExpiresAt: time.Now().Add(30 * time.Minute)})
				if e != nil {
					return e
				}
			}
			value = p
			def = "InteractionEvidencePageV1"
		} else {
			v, e := a.store.ReadInteractionEvidence(tx, o, r.Parameters["turnId"])
			if e != nil {
				return e
			}
			var detail map[string]json.RawMessage
			var issuedText, untilText string
			if json.Unmarshal(v, &detail) != nil || json.Unmarshal(detail["bodyIssuedAt"], &issuedText) != nil || json.Unmarshal(detail["bodyReadableUntil"], &untilText) != nil {
				return ErrInconsistent
			}
			issued, e := time.Parse(time.RFC3339Nano, issuedText)
			if e != nil {
				return ErrInconsistent
			}
			until, e := time.Parse(time.RFC3339Nano, untilText)
			if e != nil || until.Sub(issued) > 15*time.Second {
				return ErrInconsistent
			}
			authorityUntil, e := a.identity.AuthorizedUntilInTransaction(tx, r.Subject, "OPERATOR", time.Now())
			if e != nil {
				return e
			}
			if authorityUntil.Before(until) {
				until = authorityUntil
			}
			if !time.Now().Before(until) || !issued.Before(until) {
				return ErrAuthority
			}
			detail["bodyReadableUntil"], e = json.Marshal(until.UTC().Format(time.RFC3339Nano))
			if e != nil {
				return e
			}
			value = detail
		}
		var e error
		body, e = json.Marshal(value)
		if e != nil || len(body) > 1048576 || a.validator.Validate("#/$defs/"+def, body) != nil {
			return unavailable()
		}
		if e = a.identity.AuthorizeInTransaction(tx, r.Subject, "OPERATOR", time.Now()); e != nil {
			return e
		}
		// The real writer/history/attachment witness is checked after bodies and
		// output validation, while the original transaction still owns its locks.
		return a.authorityCheck(tx, o.Scope)
	})
	if err != nil {
		return PublicResponse{}, publicError(err)
	}
	if k != domain.Committed {
		return PublicResponse{}, unavailable()
	}
	return PublicResponse{Status: 200, Body: body, Headers: map[string]string{"Cache-Control": "no-store", "Pragma": "no-cache"}}, nil
}
