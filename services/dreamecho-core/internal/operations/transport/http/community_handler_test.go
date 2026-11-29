package httptransport

import (
    "encoding/json"
    "net/http"
    "net/http/httptest"
    "net/url"
    "testing"
)

func TestCommunityDisabledIsNoStoreProblem(t *testing.T){
    h,e:=NewCommunityHandler(CommunityHandlerConfig{});if e!=nil{t.Fatal(e)}
    w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest(http.MethodGet,CommunityPrefix+"feed",nil))
    if w.Code!=http.StatusServiceUnavailable||w.Header().Get("Cache-Control")!="no-store, max-age=0"||w.Header().Get("Content-Type")!="application/problem+json"{t.Fatalf("unexpected disabled response: %d %#v",w.Code,w.Header())}
    var p map[string]any;if json.Unmarshal(w.Body.Bytes(),&p)!=nil||p["errorCode"]!="DREAMECHO_SERVICE_UNAVAILABLE"||p["requestId"]==""{t.Fatal("missing problem or request id")}
}
func TestCommunityQueryRejectsExtraAndDuplicateControls(t *testing.T){
    for _,values:=range []url.Values{{"tenantId":{"other"}},{"limit":{"1","2"}},{"limit":{"65"}},{"filter":{"following"}}}{
        if _,e:=communityQuery(values,"own");e==nil{t.Fatalf("accepted unexpected query %#v",values)}
    }
    q,e:=communityQuery(url.Values{"limit":{"64"},"filter":{"following"}},"feed");if e!=nil||q.Limit!=64||q.Filter!="following"{t.Fatalf("valid bounded query rejected: %#v %v",q,e)}
}
