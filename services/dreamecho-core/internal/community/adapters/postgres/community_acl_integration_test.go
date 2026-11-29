//go:build integration

package postgres

import (
    "context"
    "os"
    "testing"
    "github.com/jackc/pgx/v5/pgxpool"
)

// Requires a disposable database on which the complete migration chain was applied.
func TestCommunityRealDatabaseClosedPrivileges(t *testing.T) {
    dsn:=os.Getenv("DREAMECHO_CORE_TEST_DATABASE_URL");if dsn=="" { t.Fatal("real disposable Core test database is required") }
    pool,e:=pgxpool.New(context.Background(),dsn);if e!=nil { t.Fatal(e) };defer pool.Close()
    rows,e:=pool.Query(context.Background(),`SELECT c.relname,has_table_privilege('dreamecho_core',c.oid,'SELECT,INSERT,UPDATE,DELETE'),c.relrowsecurity,c.relforcerowsecurity FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='dreamecho_community' AND c.relkind='r'`);if e!=nil {t.Fatal(e)}
    count:=0;for rows.Next(){var name string;var core,r,force bool;if e=rows.Scan(&name,&core,&r,&force);e!=nil{t.Fatal(e)};count++;if core||!r||!force{t.Fatalf("unclosed table %s core=%v rls=%v forced=%v",name,core,r,force)}};if e=rows.Err();e!=nil{t.Fatal(e)};rows.Close();if count!=13{t.Fatalf("expected 13 community tables, got %d",count)}
    for _,f:=range []string{"gate_v1(text,text,text,text,bigint,bigint,text,boolean)","item_view_v1(text,text,text,text)","public_visible_v1(text,text,text,text)"}{var public,core bool;e=pool.QueryRow(context.Background(),`SELECT has_function_privilege('dreamecho_runtime',to_regprocedure($1),'EXECUTE'),has_function_privilege('dreamecho_core',to_regprocedure($1),'EXECUTE')`,"dreamecho_community."+f).Scan(&public,&core);if e!=nil||public||core{t.Fatalf("helper %s publicly callable: %v %v %v",f,public,core,e)}}
    for _,f:=range []string{"execute_v1(text,text,text,text,bigint,bigint,timestamp with time zone,text,text,text,jsonb)","read_v1(text,text,text,text,bigint,bigint,timestamp with time zone,jsonb,jsonb)","original_v1(text,text,text,text,bigint,bigint,timestamp with time zone,text)"}{var ok bool;e=pool.QueryRow(context.Background(),`SELECT has_function_privilege('dreamecho_core',to_regprocedure($1),'EXECUTE')`,"dreamecho_community."+f).Scan(&ok);if e!=nil||!ok{t.Fatalf("closed entry %s missing: %v %v",f,ok,e)}}
}
