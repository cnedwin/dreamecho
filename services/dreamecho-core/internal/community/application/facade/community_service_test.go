package facade

import (
    "context"
    "errors"
    "strings"
    "testing"
    "time"
    "dreamecho.local/core/internal/community/domain"
    "dreamecho.local/core/internal/community/ports"
)
type communityTestUOW struct { knowledge ports.Knowledge }
func(u communityTestUOW) WithinCommunity(c context.Context, _ domain.Actor, f func(context.Context)error)(ports.Knowledge,error){ return u.knowledge,f(c) }
type communityTestStore struct { calls int }
func(s *communityTestStore) Execute(context.Context,domain.Actor,string,string,string,domain.Command)(domain.Result,error){s.calls++;return domain.Result{},nil}
func(s *communityTestStore) Read(context.Context,domain.Actor,domain.Query,*domain.Position)(domain.ReadPage,error){return domain.ReadPage{},nil}
func(s *communityTestStore) Original(context.Context,domain.Actor,string)(domain.Result,error){return domain.Result{},nil}
type communityTestCursor struct{}
func(communityTestCursor) Encode(domain.Actor,domain.Query,domain.Position)(string,error){return "",nil}
func(communityTestCursor) Decode(domain.Actor,domain.Query,string)(domain.Position,error){return domain.Position{},nil}
func TestCommunityUnknownCommitNeverRetriesAndAuthorityBracketsWrite(t *testing.T){
    store:=&communityTestStore{};checks:=0
    s,e:=NewService(Config{Enabled:true,UnitOfWork:communityTestUOW{ports.Reconciling},Store:store,Cursors:communityTestCursor{},Authority:func(context.Context,domain.Actor,string)error{checks++;return nil}});if e!=nil{t.Fatal(e)}
    a:=domain.Actor{TenantID:"de_tenant_"+strings.Repeat("0",26),PrincipalID:"de_principal_"+strings.Repeat("1",26),Region:"ap",Role:"PLAYER",SessionEpoch:1,AuthorizationVersion:1,SubjectUntil:time.Now().Add(time.Minute)}
    kind:="post";c:=domain.Command{SchemaVersion:"1",Action:"create",Kind:&kind,Body:&domain.Body{Text:"draft"}}
    _,e=s.Execute(context.Background(),a,"community_original_123456",c)
    if !errors.Is(e,domain.ErrUnknown)||store.calls!=1||checks!=2 { t.Fatalf("want unknown, one write, two authority checks: %v %d %d",e,store.calls,checks) }
}
