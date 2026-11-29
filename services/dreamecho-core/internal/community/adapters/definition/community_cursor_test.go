package definition

import (
    "strings"
    "testing"
    "time"
    "dreamecho.local/core/internal/community/domain"
)

func TestCommunityCursorBoundToActorQueryAndExpiry(t *testing.T) {
    now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
    codec, err := NewCursorCodec("active", make([]byte, 32), func() time.Time { return now })
    if err != nil { t.Fatal(err) }
    actor := domain.Actor{TenantID:"de_tenant_"+strings.Repeat("0",26), PrincipalID:"de_principal_"+strings.Repeat("1",26), Region:"ap", Role:"PLAYER", SessionEpoch:1, AuthorizationVersion:1, SubjectUntil:now.Add(time.Minute)}
    q := domain.Query{SchemaVersion:"1", View:"feed", Filter:"all", Limit:32}
    pos := domain.Position{Watermark:100, LastOrdinal:42, VisibilityRevision:2, PrivacyEpoch:1, ExpiresAt:now.Add(15*time.Second)}
    token, err := codec.Encode(actor,q,pos); if err != nil { t.Fatal(err) }
    got,err:=codec.Decode(actor,q,token); if err!=nil || got!=pos { t.Fatalf("round trip: %#v %v",got,err) }
    other:=actor;other.PrincipalID="de_principal_"+strings.Repeat("2",26)
    if _,err=codec.Decode(other,q,token);err==nil { t.Fatal("accepted another principal") }
    other=actor;other.SessionEpoch++
    if _,err=codec.Decode(other,q,token);err==nil { t.Fatal("accepted another session") }
    q.Filter="following";if _,err=codec.Decode(actor,q,token);err==nil { t.Fatal("accepted different query") };q.Filter="all"
    parts:=strings.Split(token,"."); if parts[1][0]=='A' { parts[1]="B"+parts[1][1:] } else { parts[1]="A"+parts[1][1:] }
    if _,err=codec.Decode(actor,q,strings.Join(parts,"."));err==nil { t.Fatal("accepted modified ciphertext") }
    now=now.Add(15*time.Second);if _,err=codec.Decode(actor,q,token);err==nil { t.Fatal("accepted expired cursor") }
}
