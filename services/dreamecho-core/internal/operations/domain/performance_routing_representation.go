package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var routingScalarRules = map[string]string{"RoutingDeploymentID": "id=deployment", "RoutingAttemptID": "id=routeattempt", "RoutingProbeID": "id=probe", "RoutingDispatchID": "id=dispatch", "RoutingProviderCallID": "id=providercall", "RoutingAuthorCapability": "enum=ugc_text|ugc_tags", "RoutingBudgetKind": "enum=normal|extra", "RoutingHealthLockSet": "minlen=1,maxlen=3"}

var routingS1Rules = map[string]map[string]string{"PerformanceModelV1": {"Key": "minlen=1,maxlen=64,key", "Capability": "enum=chat_text|chat_tts|story_image|story_video|ugc_text|ugc_tags|ugc_image|ugc_video|voice_clone|director_text|memory_extract|memory_consolidate|embedding|moderation", "Label": "", "ProviderProfileKey": "minlen=1,maxlen=64,key", "ProviderModelKey": "minlen=1,maxlen=256", "Enabled": "", "ProviderCostUpperBound": "units", "ProviderCostCurrency": "minlen=2,maxlen=16,currency", "MaxInputTokens": "min=0,max=65536", "MaxOutputTokens": "min=0,max=32768", "RequestTimeoutMs": "min=1000,max=120000"}, "PerformanceRouteV1": {"Key": "minlen=1,maxlen=64,key", "Capability": "enum=chat_text|chat_tts|story_image|story_video|ugc_text|ugc_tags|ugc_image|ugc_video|voice_clone|director_text|memory_extract|memory_consolidate|embedding|moderation", "PrimaryModelKey": "minlen=1,maxlen=64,key", "BackupModelKeys": "minlen=0,maxlen=2,unique", "KnownFailureMaxAttempts": "min=1,max=2", "FailureThreshold": "min=1,max=10", "FailureWindowSeconds": "min=1,max=3600", "CooldownSeconds": "min=1,max=3600", "HalfOpenLeaseSeconds": "min=1,max=120", "RetryBackoffMs": "min=0,max=30000", "OperationDeadlineMs": "min=1000,max=300000"}}

// Representation checks are pure and intentionally grant no execution authority.
// Raw JSON is validated before encoding/json can repair Unicode or lose keys.
var routingKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
var routingIDPattern = regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{26}$`)
var routingHashPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var routingTimePattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)
var routingUnitsPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,17})$`)
var routingIdempotencyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
var routingCurrencyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,15}$`)
var ErrRoutingBudget = errors.New("routing metadata budget exceeded")

const MaxRoutingJSONDepth = 64
const MaxRoutingJSONValues = 20000

func ParseRoutingTimestamp(v string) (time.Time, error) {
	if !routingTimePattern.MatchString(v) {
		return time.Time{}, ErrRoutingInvalid
	}
	at, e := time.Parse(time.RFC3339Nano, v)
	if e != nil {
		return time.Time{}, ErrRoutingInvalid
	}
	return at, nil
}
func routingText(v string) bool {
	if !utf8.ValidString(v) {
		return false
	}
	for _, r := range v {
		if r < 32 || r == 127 {
			return false
		}
	}
	return true
}
func routingUnicode(raw []byte) bool {
	if !utf8.Valid(raw) {
		return false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] != '"' {
			continue
		}
		i++
		for ; i < len(raw) && raw[i] != '"'; i++ {
			if raw[i] < 32 {
				return false
			}
			if raw[i] != '\\' {
				continue
			}
			i++
			if i >= len(raw) {
				return false
			}
			if raw[i] != 'u' {
				if !strings.ContainsRune(`"\/bfnrt`, rune(raw[i])) {
					return false
				}
				continue
			}
			if i+4 >= len(raw) {
				return false
			}
			v, e := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
			if e != nil {
				return false
			}
			i += 4
			if v >= 0xDC00 && v <= 0xDFFF {
				return false
			}
			if v >= 0xD800 && v <= 0xDBFF {
				if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
					return false
				}
				lo, e := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
				if e != nil || lo < 0xDC00 || lo > 0xDFFF {
					return false
				}
				i += 6
			}
		}
		if i >= len(raw) {
			return false
		}
	}
	return true
}
func routingTree(raw []byte) (any, error) {
	if len(raw) > MaxRoutingAdmissionBytes {
		return nil, ErrRoutingBudget
	}
	if len(raw) == 0 || !routingUnicode(raw) {
		return nil, ErrRoutingInvalid
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	nodes := 0
	var read func(int) (any, error)
	read = func(depth int) (any, error) {
		nodes++
		if depth > MaxRoutingJSONDepth || nodes > MaxRoutingJSONValues {
			return nil, ErrRoutingBudget
		}
		token, e := dec.Token()
		if e != nil {
			return nil, ErrRoutingInvalid
		}
		switch v := token.(type) {
		case json.Delim:
			if v == '{' {
				m := map[string]any{}
				for dec.More() {
					k, e := dec.Token()
					if e != nil {
						return nil, ErrRoutingInvalid
					}
					key, ok := k.(string)
					if !ok {
						return nil, ErrRoutingInvalid
					}
					if _, found := m[key]; found {
						return nil, ErrRoutingInvalid
					}
					value, e := read(depth + 1)
					if e != nil {
						return nil, e
					}
					m[key] = value
				}
				end, e := dec.Token()
				if e != nil || end != json.Delim('}') {
					return nil, ErrRoutingInvalid
				}
				return m, nil
			}
			if v == '[' {
				a := []any{}
				for dec.More() {
					value, e := read(depth + 1)
					if e != nil {
						return nil, e
					}
					a = append(a, value)
				}
				end, e := dec.Token()
				if e != nil || end != json.Delim(']') {
					return nil, ErrRoutingInvalid
				}
				return a, nil
			}
			return nil, ErrRoutingInvalid
		case json.Number:
			n, e := strconv.ParseUint(string(v), 10, 64)
			if e != nil || n > MaxRoutingCounter {
				return nil, ErrRoutingInvalid
			}
			return v, nil
		case string:
			if !utf8.ValidString(v) {
				return nil, ErrRoutingInvalid
			}
			return v, nil
		case bool, nil:
			return v, nil
		default:
			return nil, ErrRoutingInvalid
		}
	}
	tree, e := read(0)
	if e != nil {
		return nil, e
	}
	if _, e = dec.Token(); e != io.EOF {
		return nil, ErrRoutingInvalid
	}
	return tree, nil
}
func routingTypeName(t reflect.Type) string {
	n := strings.TrimPrefix(t.Name(), "routingPlain")
	if n == "Observation" {
		return "RoutingExecutionObservation"
	}
	return n
}
func routingUnionKeys(n string, m map[string]any) ([]string, error) {
	switch n {
	case "RoutingAttemptOriginalResult":
		switch m["kind"] {
		case "not_located":
			return []string{"kind"}, nil
		case "located":
			return []string{"kind", "original"}, nil
		}
	case "RoutingAdmissionResult":
		switch m["knowledge"] {
		case "committed":
			if m["kind"] == "located" {
				return []string{"knowledge", "kind", "original"}, nil
			}
		case "known_not_committed":
			if m["kind"] == "rejected" {
				return []string{"knowledge", "kind", "problem"}, nil
			}
		case "unknown":
			if m["kind"] == "reconciling" && m["code"] == "DREAMECHO_OPERATION_UNKNOWN_OUTCOME" {
				return []string{"knowledge", "kind", "originalQuery", "code"}, nil
			}
		}
	case "RoutingReadinessFact":
		switch m["available"] {
		case false:
			return []string{"available", "reason", "evaluatedAt"}, nil
		case true:
			return []string{"available", "deployment", "healthRevision", "circuitGeneration", "configurationHash", "evaluatedAt", "validUntil"}, nil
		}
	default:
		return nil, nil
	}
	return nil, ErrRoutingInvalid
}
func routingShape(value any, t reflect.Type) error {
	if t.Kind() == reflect.Pointer {
		if value == nil {
			return nil
		}
		return routingShape(value, t.Elem())
	}
	if value == nil {
		return ErrRoutingInvalid
	}
	if routingTypeName(t) == "RoutingExecutionProof" {
		m, ok := value.(map[string]any)
		if !ok {
			return ErrRoutingInvalid
		}
		switch m["kind"] {
		case "core_zero_send_exclusion":
			return routingShape(value, reflect.TypeOf(RoutingCoreZeroSendProof{}))
		case "provider_original_receipt":
			return routingShape(value, reflect.TypeOf(RoutingProviderReceiptProof{}))
		default:
			return ErrRoutingInvalid
		}
	}
	switch t.Kind() {
	case reflect.Struct:
		m, ok := value.(map[string]any)
		if !ok {
			return ErrRoutingInvalid
		}
		keys, e := routingUnionKeys(routingTypeName(t), m)
		if e != nil {
			return e
		}
		if keys != nil {
			if len(m) != len(keys) {
				return ErrRoutingInvalid
			}
			for _, k := range keys {
				if _, ok := m[k]; !ok {
					return ErrRoutingInvalid
				}
			}
		}
		known := map[string]bool{}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")
			if tag[0] == "-" {
				continue
			}
			k := tag[0]
			if k == "" {
				k = f.Name
			}
			known[k] = true
			v, found := m[k]
			optional := len(tag) > 1 && tag[1] == "omitempty"
			if !found {
				if optional {
					continue
				}
				return ErrRoutingInvalid
			}
			if e := routingShape(v, f.Type); e != nil {
				return e
			}
		}
		for k := range m {
			if !known[k] {
				return ErrRoutingInvalid
			}
		}
		return nil
	case reflect.Slice, reflect.Array:
		a, ok := value.([]any)
		if !ok {
			return ErrRoutingInvalid
		}
		for _, v := range a {
			if e := routingShape(v, t.Elem()); e != nil {
				return e
			}
		}
		return nil
	case reflect.String:
		if _, ok := value.(string); !ok {
			return ErrRoutingInvalid
		}
	case reflect.Bool:
		if _, ok := value.(bool); !ok {
			return ErrRoutingInvalid
		}
	case reflect.Uint64:
		if _, ok := value.(json.Number); !ok {
			return ErrRoutingInvalid
		}
	default:
		return ErrRoutingInvalid
	}
	return nil
}
func routingDecode(raw []byte, destination any) error {
	tree, e := routingTree(raw)
	if e != nil {
		return e
	}
	t := reflect.TypeOf(destination)
	if t == nil || t.Kind() != reflect.Pointer || reflect.ValueOf(destination).IsNil() {
		return ErrRoutingInvalid
	}
	if e = routingShape(tree, t.Elem()); e != nil {
		return e
	}
	return json.Unmarshal(raw, destination)
}
func routingRule(v reflect.Value, rule string) error {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	for _, part := range strings.Split(rule, ",") {
		if part == "" {
			continue
		}
		key, value, _ := strings.Cut(part, "=")
		switch key {
		case "hash":
			if v.Kind() != reflect.String || !routingHashPattern.MatchString(v.String()) {
				return ErrRoutingInvalid
			}
		case "id":
			s := v.String()
			prefix := "de_" + value + "_"
			if !strings.HasPrefix(s, prefix) || !routingIDPattern.MatchString(strings.TrimPrefix(s, prefix)) {
				return ErrRoutingInvalid
			}
		case "key":
			if !routingKeyPattern.MatchString(v.String()) {
				return ErrRoutingInvalid
			}
		case "currency":
			if !routingCurrencyPattern.MatchString(v.String()) {
				return ErrRoutingInvalid
			}
		case "nonblank":
			if strings.TrimSpace(v.String()) == "" {
				return ErrRoutingInvalid
			}
		case "idem":
			if !routingIdempotencyPattern.MatchString(v.String()) {
				return ErrRoutingInvalid
			}
		case "units":
			if !routingUnitsPattern.MatchString(v.String()) {
				return ErrRoutingInvalid
			}
		case "time":
			if _, e := ParseRoutingTimestamp(v.String()); e != nil {
				return e
			}
		case "null":
			return ErrRoutingInvalid
		case "enum":
			if v.Kind() == reflect.String {
				found := false
				for _, member := range strings.Split(value, "|") {
					if v.String() == member {
						found = true
						break
					}
				}
				if !found {
					return ErrRoutingInvalid
				}
			}
		case "const":
			if v.Kind() == reflect.String && v.String() != value {
				return ErrRoutingInvalid
			}
			if v.Kind() == reflect.Bool && strconv.FormatBool(v.Bool()) != value {
				return ErrRoutingInvalid
			}
			if v.Kind() == reflect.Uint64 && strconv.FormatUint(v.Uint(), 10) != value {
				return ErrRoutingInvalid
			}
		case "min", "max":
			n, e := strconv.ParseUint(value, 10, 64)
			if e != nil || v.Kind() != reflect.Uint64 {
				return ErrRoutingInvalid
			}
			if (key == "min" && v.Uint() < n) || (key == "max" && v.Uint() > n) {
				return ErrRoutingInvalid
			}
		case "minlen", "maxlen":
			n, e := strconv.Atoi(value)
			if e != nil {
				return ErrRoutingInvalid
			}
			size := v.Len()
			if v.Kind() == reflect.String {
				size = utf8.RuneCountInString(v.String())
			}
			if (key == "minlen" && size < n) || (key == "maxlen" && size > n) {
				return ErrRoutingInvalid
			}
		case "unique":
			for i := 0; i < v.Len(); i++ {
				for j := 0; j < i; j++ {
					if reflect.DeepEqual(v.Index(i).Interface(), v.Index(j).Interface()) {
						return ErrRoutingInvalid
					}
				}
			}
		}
	}
	return nil
}
func routingBranch(v reflect.Value) error {
	n := routingTypeName(v.Type())
	field := func(k string) reflect.Value { return v.FieldByName(k) }
	switch n {
	case "RoutingHealthRecord":
		state := field("State").String()
		incident, probe := field("Incident"), field("Probe")
		switch state {
		case "closed":
			if !incident.IsNil() || !probe.IsNil() {
				return ErrRoutingInvalid
			}
		case "open":
			if incident.IsNil() || !probe.IsNil() {
				return ErrRoutingInvalid
			}
		case "half_open", "probe_resolution_pending":
			if incident.IsNil() || probe.IsNil() {
				return ErrRoutingInvalid
			}
		default:
			return ErrRoutingInvalid
		}
	case "RoutingExecutionEvidence":
		kind, output := field("Kind").String(), field("OutputState").String()
		p := field("Proof")
		if kind == "unknown" {
			if output != "none" && output != "partial" && output != "unknown" {
				return ErrRoutingInvalid
			}
			if !p.IsNil() && !p.Elem().FieldByName("CoreZeroSend").IsNil() {
				return ErrRoutingInvalid
			}
			return nil
		}
		if p.IsNil() {
			return ErrRoutingInvalid
		}
		core, provider := p.Elem().FieldByName("CoreZeroSend"), p.Elem().FieldByName("ProviderReceipt")
		switch kind {
		case "not_sent":
			if output != "none" || core.IsNil() || !provider.IsNil() {
				return ErrRoutingInvalid
			}
		case "rejected_not_executed":
			if output != "none" || provider.IsNil() || !core.IsNil() {
				return ErrRoutingInvalid
			}
		case "executed":
			if (output != "none" && output != "partial" && output != "complete") || provider.IsNil() || !core.IsNil() {
				return ErrRoutingInvalid
			}
		default:
			return ErrRoutingInvalid
		}
	case "RoutingProviderCostObservation":
		s := field("State").String()
		a, b := field("ActualUnits"), field("FinalityReceiptHash")
		if s == "known" {
			if a.IsNil() || b.IsNil() {
				return ErrRoutingInvalid
			}
		} else if (s != "unknown" && s != "reconciling" && s != "disputed") || !a.IsNil() || !b.IsNil() {
			return ErrRoutingInvalid
		}
	case "RoutingExecutionObservation":
		s := field("Kind").String()
		p := field("LatestEvidence")
		if (s == "not_observed" && !p.IsNil()) || (s == "observed" && p.IsNil()) || (s != "not_observed" && s != "observed") {
			return ErrRoutingInvalid
		}
	}
	if n == "RoutingAttemptOriginalResult" || n == "RoutingAdmissionResult" || n == "RoutingReadinessFact" {
		m := map[string]any{}
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			k := strings.Split(f.Tag.Get("json"), ",")[0]
			if k != "-" {
				m[k] = v.Field(i).Interface()
			}
		}
		keys, e := routingUnionKeys(n, m)
		if e != nil {
			return e
		}
		allowed := map[string]bool{}
		for _, k := range keys {
			allowed[k] = true
		}
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			k := strings.Split(f.Tag.Get("json"), ",")[0]
			x := v.Field(i)
			if !allowed[k] && !x.IsZero() {
				return ErrRoutingInvalid
			}
			if allowed[k] && ((x.Kind() == reflect.Pointer && x.IsNil()) || (strings.Contains(f.Tag.Get("json"), ",omitempty") && x.IsZero())) {
				return ErrRoutingInvalid
			}
		}
	}
	return nil
}
func validateRoutingRepresentation(value any) error { return routingValue(reflect.ValueOf(value)) }
func routingValue(v reflect.Value) error {
	if !v.IsValid() {
		return ErrRoutingInvalid
	}
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		return routingValue(v.Elem())
	}
	if v.Type() == reflect.TypeOf(time.Time{}) {
		return nil
	}
	n := routingTypeName(v.Type())
	if n == "PerformanceLabelV1" && !validPerformanceLabel(v.Interface().(PerformanceLabelV1)) {
		return ErrRoutingInvalid
	}
	if rule, ok := routingScalarRules[n]; ok {
		if e := routingRule(v, rule); e != nil {
			return e
		}
	}
	if n == "RoutingExecutionProof" {
		a, b := v.FieldByName("CoreZeroSend"), v.FieldByName("ProviderReceipt")
		if a.IsNil() == b.IsNil() {
			return ErrRoutingInvalid
		}
		if !a.IsNil() {
			return routingValue(a)
		}
		return routingValue(b)
	}
	switch v.Kind() {
	case reflect.String:
		if !routingText(v.String()) {
			return ErrRoutingInvalid
		}
	case reflect.Uint64:
		if v.Uint() > MaxRoutingCounter {
			return ErrRoutingInvalid
		}
	case reflect.Bool:
	case reflect.Struct:
		if e := routingBranch(v); e != nil {
			return e
		}
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			if f.Tag.Get("json") == "-" {
				continue
			}
			x := v.Field(i)
			if strings.Contains(f.Tag.Get("json"), ",omitempty") && x.IsZero() {
				continue
			}
			rule := f.Tag.Get("routing")
			if s1, ok := routingS1Rules[n]; ok {
				rule = s1[f.Name]
			}
			if e := routingRule(x, rule); e != nil {
				return e
			}
			if e := routingValue(x); e != nil {
				return e
			}
		}
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.IsNil() {
			return ErrRoutingInvalid
		}
		for i := 0; i < v.Len(); i++ {
			if e := routingValue(v.Index(i)); e != nil {
				return e
			}
		}
	default:
		return ErrRoutingInvalid
	}
	return nil
}
func routingClone[T any](value T) T { return routingCloneValue(reflect.ValueOf(value)).Interface().(T) }
func routingCloneValue(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		out := reflect.New(v.Type().Elem())
		out.Elem().Set(routingCloneValue(v.Elem()))
		return out
	case reflect.Slice:
		if v.IsNil() {
			return reflect.Zero(v.Type())
		}
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			out.Index(i).Set(routingCloneValue(v.Index(i)))
		}
		return out
	case reflect.Struct:
		if v.Type() == reflect.TypeOf(time.Time{}) {
			return v
		}
		out := reflect.New(v.Type()).Elem()
		for i := 0; i < v.NumField(); i++ {
			out.Field(i).Set(routingCloneValue(v.Field(i)))
		}
		return out
	case reflect.Array:
		out := reflect.New(v.Type()).Elem()
		for i := 0; i < v.Len(); i++ {
			out.Index(i).Set(routingCloneValue(v.Index(i)))
		}
		return out
	default:
		return v
	}
}
