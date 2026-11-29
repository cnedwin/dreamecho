package facade

import (
 "context"
 "time"
 identity "dreamecho.local/core/internal/identity/application/facade"
)
// BIAsyncSubjectSource must return a real, currently validated service subject.
// The caller owns startup, cancellation and credential refresh; nil never starts.
type BIAsyncSubjectSource func(context.Context)(identity.Subject,error)
func(p *PublicCore) RunBIAsyncWorker(ctx context.Context,source BIAsyncSubjectSource,interval time.Duration,budget int)error{
 if p==nil||source==nil||interval<time.Second||interval>time.Hour||budget<1||budget>128{return ErrBIAsyncUnavailable}
 tick:=time.NewTicker(interval);defer tick.Stop()
 for{select{case <-ctx.Done():return ctx.Err();case <-tick.C:
  subject,e:=source(ctx);if e!=nil{return e};if _,e=p.BIAsync(ctx,subject,"process","","","",budget);e!=nil{return e}
 }}
}
