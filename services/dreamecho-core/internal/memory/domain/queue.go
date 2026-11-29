package domain

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"time"
	"unicode/utf8"
)

const LearningJobSchemaVersion = "1"

type LearningOriginalIdentity struct {
	TurnID           string `json:"turnId"`
	RunID            string `json:"runId"`
	CommitKey        string `json:"commitKey"`
	InputFingerprint string `json:"inputFingerprint"`
}
type LearningCandidateBinding struct {
	Identity            LearningOriginalIdentity `json:"identity"`
	CandidateID         string                   `json:"candidateId"`
	CommitAttemptID     string                   `json:"commitAttemptId"`
	ContextReceiptID    string                   `json:"contextReceiptId"`
	ContextHash         string                   `json:"contextHash"`
	SourceManifestHash  string                   `json:"sourceManifestHash"`
	ExpectedRevision    uint64                   `json:"expectedRevision"`
	Fence               uint64                   `json:"fence"`
	AuthorityGeneration uint64                   `json:"authorityGeneration"`
	PlanRevision        uint64                   `json:"planRevision"`
}

type LearningJobCommand struct {
	SchemaVersion                string                           `json:"schemaVersion"`
	PolicyVersion                string                           `json:"policyVersion"`
	JobID                        string                           `json:"jobId"`
	OriginalJobID                string                           `json:"originalJobId"`
	TurnID                       string                           `json:"turnId"`
	RunID                        string                           `json:"runId"`
	CommitKey                    string                           `json:"commitKey"`
	InputFingerprint             string                           `json:"inputFingerprint"`
	ServiceLogin                 string                           `json:"serviceLogin"`
	SceneID                      string                           `json:"sceneId"`
	WorldEventID                 string                           `json:"worldEventId"`
	CandidateSourceID            string                           `json:"candidateSourceId"`
	DeliverySourceID             string                           `json:"deliverySourceId"`
	AcceptedSessionEpoch         uint64                           `json:"acceptedSessionEpoch"`
	AcceptedAuthorizationVersion uint64                           `json:"acceptedAuthorizationVersion"`
	Binding                      LearningCandidateBinding         `json:"binding"`
	Experiences                  []CommittedExperienceCertificate `json:"experiences"`
}

var learningServiceLogin = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,62}$`)

// Wire metadata is closed and versioned; none of these fields is authority by
// itself. The repository separately verifies the original committed sources.
func ValidLearningJobCommand(c LearningJobCommand) bool {
	if c.SchemaVersion != LearningJobSchemaVersion || c.PolicyVersion != DefaultLearningPolicy().Version ||
		!PreferenceID(c.JobID, "job") || !PreferenceID(c.OriginalJobID, "job") || !PreferenceID(c.TurnID, "turn") || !PreferenceID(c.RunID, "run") || !PreferenceID(c.CommitKey, "commit") || !preferenceHash.MatchString(c.InputFingerprint) ||
		!PreferenceID(c.SceneID, "scene") || !PreferenceID(c.WorldEventID, "event") || !PreferenceID(c.CandidateSourceID, "source") || !PreferenceID(c.DeliverySourceID, "source") || c.CandidateSourceID == c.DeliverySourceID ||
		!learningServiceLogin.MatchString(c.ServiceLogin) || c.AcceptedSessionEpoch > PreferenceMaxCounter || c.AcceptedAuthorizationVersion < 1 || c.AcceptedAuthorizationVersion > PreferenceMaxCounter || c.Experiences == nil || len(c.Experiences) > 64 {
		return false
	}
	b := c.Binding
	if b.Identity != (LearningOriginalIdentity{TurnID: c.TurnID, RunID: c.RunID, CommitKey: c.CommitKey, InputFingerprint: c.InputFingerprint}) || !PreferenceID(b.CandidateID, "candidate") || !PreferenceID(b.CommitAttemptID, "commitattempt") || !PreferenceID(b.ContextReceiptID, "context") || !preferenceHash.MatchString(b.ContextHash) || !preferenceHash.MatchString(b.SourceManifestHash) ||
		b.ExpectedRevision > PreferenceMaxCounter || b.Fence < 1 || b.Fence > PreferenceMaxCounter || b.AuthorityGeneration < 1 || b.AuthorityGeneration > PreferenceMaxCounter || b.PlanRevision < 1 || b.PlanRevision > PreferenceMaxCounter {
		return false
	}
	seen := map[string]bool{}
	for _, cert := range c.Experiences {
		key := cert.ObservationID + "\x00" + cert.ObserverID
		if !ValidCommittedExperience(cert, cert.ObserverID) || cert.TurnID != c.TurnID || cert.RunID != c.RunID || cert.EventID != c.WorldEventID || cert.Source.SourceID == c.CandidateSourceID || (cert.Kind == "approved_delivery" && cert.Source.SourceID != c.DeliverySourceID) || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}

func DecodeLearningJobCommand(raw []byte) (LearningJobCommand, error) {
	var c LearningJobCommand
	if len(raw) < 2 || len(raw) > 262144 || !utf8.Valid(raw) || !closedLearningJobJSON(raw) {
		return c, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF || !ValidLearningJobCommand(c) {
		return LearningJobCommand{}, ErrInvalid
	}
	return c, nil
}

// encoding/json alone accepts duplicate members and absent zero-valued fields.
// Persistent commands must have exactly the canonical shape, including counters
// whose legitimate value is zero. This checks structure, never authorization.
func closedLearningJobJSON(raw []byte) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var walk func(int) (any, bool)
	walk = func(depth int) (any, bool) {
		if depth > 8 {
			return nil, false
		}
		token, err := d.Token()
		if err != nil || token == nil {
			return nil, false
		}
		if delimiter, ok := token.(json.Delim); ok {
			switch delimiter {
			case '{':
				object := map[string]any{}
				for d.More() {
					keyToken, err := d.Token()
					key, ok := keyToken.(string)
					if err != nil || !ok || len(object) >= 32 {
						return nil, false
					}
					if _, duplicate := object[key]; duplicate {
						return nil, false
					}
					value, ok := walk(depth + 1)
					if !ok {
						return nil, false
					}
					object[key] = value
				}
				end, err := d.Token()
				return object, err == nil && end == json.Delim('}')
			case '[':
				array := []any{}
				for d.More() {
					if len(array) >= 64 {
						return nil, false
					}
					value, ok := walk(depth + 1)
					if !ok {
						return nil, false
					}
					array = append(array, value)
				}
				end, err := d.Token()
				return array, err == nil && end == json.Delim(']')
			}
			return nil, false
		}
		return token, true
	}
	value, ok := walk(0)
	if !ok {
		return false
	}
	if _, err := d.Token(); err != io.EOF {
		return false
	}
	object, ok := value.(map[string]any)
	if !ok || len(object) != 17 {
		return false
	}
	binding, ok := object["binding"].(map[string]any)
	if !ok || len(binding) != 10 {
		return false
	}
	identity, ok := binding["identity"].(map[string]any)
	if !ok || len(identity) != 4 {
		return false
	}
	experiences, ok := object["experiences"].([]any)
	if !ok {
		return false
	}
	for _, value := range experiences {
		certificate, ok := value.(map[string]any)
		if !ok || len(certificate) != 11 {
			return false
		}
		source, ok := certificate["source"].(map[string]any)
		if !ok || len(source) != 3 {
			return false
		}
	}
	return true
}

type LearningJobLocator struct {
	Scope                                             Scope
	JobID, TurnID, RunID, CommitKey, InputFingerprint string
}
type LearningJob struct {
	Command                                   LearningJobCommand
	State, Reason, LeaseOwner, ClaimID        string
	NextCandidate, NextExperience, RetryCount int
	LeaseGeneration, LeaseServiceVersion      uint64
	LeaseUntil, CreatedAt, ClockAt            time.Time
}
type LearningJobClaim struct {
	JobID, ServiceLogin, WorkerID, ClaimID  string
	ExpectedLeaseGeneration, ServiceVersion uint64
	LeaseDuration                           time.Duration
}
type LearningJobAdvance struct {
	JobID, ServiceLogin, WorkerID, ClaimID, State, Reason string
	LeaseGeneration, ServiceVersion                       uint64
	NextCandidate                                         int
	NextExperience                                        int
}
