package httptransport

import (
 "encoding/json"
 "io"
 "net/http"
 "strings"
 operations "dreamecho.local/core/internal/operations/application/facade"
 "github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
)
const BIAsyncPrefix="/api/dreamecho/v1/bi-async/v1/"
type BIAsyncHandlerConfig struct{Enabled bool; Admission *AdmissionBudget; Authorizer Authorizer; Core *operations.PublicCore}
type BIAsyncHandler struct{config BIAsyncHandlerConfig}
func NewBIAsyncHandler(c BIAsyncHandlerConfig)(*BIAsyncHandler,error){if c.Enabled&&(c.Admission==nil||c.Authorizer==nil||c.Core==nil){return nil,operations.ErrBIAsyncUnavailable};return &BIAsyncHandler{c},nil}
func(h *BIAsyncHandler)ServeHTTP(w http.ResponseWriter,r *http.Request){
 w.Header().Set("X-DreamEcho-Request-Id",newRequestID());w.Header().Set("Cache-Control","no-store, max-age=0");w.Header().Set("Content-Type","application/problem+json");w.Header().Set("Vary","Authorization");w.Header().Set("X-Content-Type-Options","nosniff")
 fail:=func(status int,code string){retailError(w,status,code)}
 if h==nil||!h.config.Enabled{fail(503,"DREAMECHO_SERVICE_UNAVAILABLE");return};release,ok:=h.config.Admission.enter();if !ok{fail(429,"DREAMECHO_REQUEST_RATE_LIMITED");return};defer release()
 if r.URL.RawPath!=""||r.URL.RawQuery!=""||r.Method!="POST"||r.Header.Get("Content-Type")!="application/json"||!strings.HasPrefix(r.URL.Path,BIAsyncPrefix){fail(400,"DREAMECHO_REQUEST_INVALID");return}
 path:=strings.TrimPrefix(r.URL.Path,BIAsyncPrefix);role:="OPERATOR";if path=="erase"{role="PLAYER"};if path!="erase"&&path!="report"{fail(404,"DREAMECHO_RESOURCE_NOT_FOUND");return}
 subject,e:=authenticateHTTPBearer(h.config.Authorizer,r,role);if e!=nil{communityProblem(w,e);return}
 if r.Body==nil{fail(400,"DREAMECHO_REQUEST_INVALID");return};raw,e:=io.ReadAll(io.LimitReader(r.Body,2049));if e!=nil||len(raw)>2048{fail(400,"DREAMECHO_REQUEST_INVALID");return}
 canonical,e:=jsoncanonicalizer.Transform(raw);var fields map[string]json.RawMessage;if e!=nil||json.Unmarshal(canonical,&fields)!=nil{fail(400,"DREAMECHO_REQUEST_INVALID");return}
 action:="read";purpose,from,to:="","","";if path=="erase"{if len(fields)!=1||string(fields["schemaVersion"])!=`"1"`{fail(400,"DREAMECHO_REQUEST_INVALID");return};action="erase"}else{
 if len(fields)!=4||string(fields["schemaVersion"])!=`"1"`||json.Unmarshal(fields["purpose"],&purpose)!=nil||json.Unmarshal(fields["fromDay"],&from)!=nil||json.Unmarshal(fields["toDay"],&to)!=nil{fail(400,"DREAMECHO_REQUEST_INVALID");return}}
 value,e:=h.config.Core.BIAsync(r.Context(),subject,action,purpose,from,to,0);if e!=nil{fail(503,"DREAMECHO_SERVICE_UNAVAILABLE");return};w.Header().Set("Content-Type","application/json");w.WriteHeader(200);_,_=w.Write(value)
}
