//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
)

type a14QueryStat struct {
	Hash    string  `json:"sha256"`
	Prefix  string  `json:"prefix"`
	Count   int64   `json:"count"`
	TotalMS float64 `json:"total_ms"`
	MaxMS   float64 `json:"max_ms"`
	Errors  int64   `json:"errors"`
}

type a14QueryTraceState struct {
	sync.Mutex
	generation uint64
	entries    map[string]a14QueryStat
	dropped    int64
}

var a14Queries = a14QueryTraceState{entries: make(map[string]a14QueryStat)}

type a14TraceContextKey struct{}
type a14TraceStart struct {
	started      time.Time
	hash, prefix string
	generation   uint64
}
type a14TraceCollector struct{}

func a14QueryTracer() pgx.QueryTracer {
	if os.Getenv("DREAMECHO_A14_PROFILE") != "1" {
		return nil
	}
	return a14TraceCollector{}
}

func a14ResetQueryTrace() {
	a14Queries.Lock()
	defer a14Queries.Unlock()
	a14Queries.generation++
	a14Queries.entries = make(map[string]a14QueryStat)
	a14Queries.dropped = 0
}

func a14QueryTraceSnapshot() []a14QueryStat {
	a14Queries.Lock()
	defer a14Queries.Unlock()
	out := make([]a14QueryStat, 0, len(a14Queries.entries)+1)
	for _, v := range a14Queries.entries {
		out = append(out, v)
	}
	if a14Queries.dropped > 0 {
		out = append(out, a14QueryStat{Prefix: "[additional query keys omitted]", Count: a14Queries.dropped})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalMS != out[j].TotalMS {
			return out[i].TotalMS > out[j].TotalMS
		}
		return out[i].Hash < out[j].Hash
	})
	return out
}

// Only leading SQL keywords are emitted: arbitrary identifiers, literal text,
// comments and parameters are excluded even when present in the SQL itself.
func a14SafeQueryPrefix(sql string) string {
	fields := strings.FieldsFunc(strings.TrimSpace(sql), func(r rune) bool { return !unicode.IsLetter(r) })
	allowed := map[string]bool{"SELECT": true, "INSERT": true, "INTO": true, "UPDATE": true, "DELETE": true, "FROM": true, "WITH": true, "RECURSIVE": true, "CALL": true, "SET": true, "SHOW": true, "BEGIN": true, "COMMIT": true, "ROLLBACK": true, "SAVEPOINT": true, "RELEASE": true, "VALUES": true, "EXPLAIN": true}
	var words []string
	for _, word := range fields {
		upper := strings.ToUpper(word)
		if !allowed[upper] {
			break
		}
		words = append(words, upper)
		if len(strings.Join(words, " ")) >= 40 {
			break
		}
	}
	if len(words) == 0 {
		return "[other]"
	}
	return strings.Join(words, " ")
}
func (a14TraceCollector) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	sum := sha256.Sum256([]byte(data.SQL))
	a14Queries.Lock()
	generation := a14Queries.generation
	a14Queries.Unlock()
	return context.WithValue(ctx, a14TraceContextKey{}, a14TraceStart{started: time.Now(), hash: hex.EncodeToString(sum[:]), prefix: a14SafeQueryPrefix(data.SQL), generation: generation})
}
func (a14TraceCollector) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	start, ok := ctx.Value(a14TraceContextKey{}).(a14TraceStart)
	if !ok {
		return
	}
	elapsed := float64(time.Since(start.started)) / float64(time.Millisecond)
	a14Queries.Lock()
	defer a14Queries.Unlock()
	if start.generation != a14Queries.generation {
		return
	}
	stat, exists := a14Queries.entries[start.hash]
	if !exists && len(a14Queries.entries) >= 1024 {
		a14Queries.dropped++
		return
	}
	if !exists {
		stat.Hash = start.hash
		stat.Prefix = start.prefix
	}
	stat.Count++
	stat.TotalMS += elapsed
	if elapsed > stat.MaxMS {
		stat.MaxMS = elapsed
	}
	if data.Err != nil {
		stat.Errors++
	}
	a14Queries.entries[start.hash] = stat
}
