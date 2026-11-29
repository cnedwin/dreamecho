package httptransport

import (
	"net/http"
	"time"

	operations "dreamecho.local/core/internal/operations/application/facade"
)

// The wrapper records response status/size only. It neither reads body bytes
// nor retains a URL, session, request ID or actual player identifier.
type metricResponseWriter struct {
	http.ResponseWriter
	status  int
	written uint64
}

func (w *metricResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *metricResponseWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func (w *metricResponseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	n, e := w.ResponseWriter.Write(body)
	if n > 0 {
		w.written += uint64(n)
	}
	return n, e
}

type metricFlushWriter struct {
	*metricResponseWriter
	flusher http.Flusher
}

func (w metricFlushWriter) Flush() {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	w.flusher.Flush()
}

type metricObservation struct {
	sink                            *operations.RuntimeMetrics
	writer                          *metricResponseWriter
	started                         time.Time
	tenant, region, operation, role string
}

func newMetricObservation(w http.ResponseWriter, sink *operations.RuntimeMetrics) (http.ResponseWriter, *metricObservation) {
	if sink == nil {
		return w, nil
	}
	writer := &metricResponseWriter{ResponseWriter: w}
	o := &metricObservation{sink: sink, writer: writer, started: time.Now()}
	if f, ok := w.(http.Flusher); ok {
		return metricFlushWriter{writer, f}, o
	}
	return writer, o
}
func (o *metricObservation) finish() {
	if o == nil || o.tenant == "" {
		return
	}
	status := o.writer.status
	if status == 0 {
		status = 200
	}
	o.sink.Record(o.tenant, o.region, o.operation, o.role, status, o.writer.written, time.Since(o.started), time.Now())
}
