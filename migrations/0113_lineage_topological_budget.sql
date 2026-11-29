-- Rebuild complete lineage_graph plus ACTIVE reservations/extra on every call.
-- Preserve BEFORE-row rejection and exact hard limits, without authorization or topology caches.
SET ROLE dreamecho_migration_owner;
CREATE OR REPLACE FUNCTION dreamecho_memory.check_lineage_budget(t text,p text,r text,i text,b text,extra jsonb DEFAULT '[]') RETURNS void
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE
 parents text[];children text[];vertices text[];idx jsonb;
 nodes bigint:=0;edges bigint:=0;fanout bigint:=0;depth integer:=0;
 indegree integer[];outdegree integer[];firstedge integer[];nextedge integer[];target integer[];longest integer[];queue integer[]:='{}';
 n integer;m integer;j integer;u integer;v integer;edge_no integer;head integer:=1;visited integer:=0;cur integer;pending_depth integer;
BEGIN
 -- LIMIT bounds the working arrays; upstream UNION/sort retains its prior input cost.
 WITH graph AS MATERIALIZED (
  SELECT g.parent_id,g.child_id FROM dreamecho_memory.lineage_graph(t,p,r,i,b,extra) g ORDER BY g.parent_id NULLS FIRST,g.child_id NULLS FIRST LIMIT 1025
 )
 SELECT coalesce(array_agg(g.parent_id ORDER BY g.parent_id NULLS FIRST,g.child_id NULLS FIRST),'{}'::text[]),
        coalesce(array_agg(g.child_id ORDER BY g.parent_id NULLS FIRST,g.child_id NULLS FIRST),'{}'::text[]),count(*)
 INTO parents,children,edges FROM graph g;
 m:=edges::integer;
 IF m=0 THEN RETURN;END IF;
 SELECT coalesce(array_agg(q.id ORDER BY q.id NULLS FIRST),'{}'::text[]),count(*) INTO vertices,nodes
 FROM (SELECT unnest(parents) AS id UNION SELECT unnest(children) AS id) q;
 n:=nodes::integer;
 -- Error includes the same fields and code; when edges exceed 1024 these are
 -- bounded-prefix diagnostics, not necessarily the total full-graph counts.
 IF edges>1024 OR nodes>256 THEN
  SELECT coalesce(max(q.n),0) INTO fanout FROM (SELECT count(*) AS n FROM unnest(parents) AS p(id) GROUP BY p.id) q;
  RAISE EXCEPTION 'Complete lineage capacity exceeded (nodes %, edges %, fanout %, depth %)',nodes,edges,fanout,depth USING ERRCODE='23514',CONSTRAINT='dreamecho_lineage_capacity';
 END IF;
 SELECT jsonb_object_agg(coalesce(to_jsonb(q.id)::text,'null'),q.pos) INTO idx
 FROM (SELECT v.id,v.pos FROM unnest(vertices) WITH ORDINALITY AS v(id,pos)) q;
 indegree:=array_fill(0,ARRAY[n]);outdegree:=array_fill(0,ARRAY[n]);firstedge:=array_fill(0,ARRAY[n]);longest:=array_fill(0,ARRAY[n]);
 nextedge:=array_fill(0,ARRAY[m]);target:=array_fill(0,ARRAY[m]);
 FOR j IN 1..m LOOP
  u:=(idx->>coalesce(to_jsonb(parents[j])::text,'null'))::integer;
  v:=(idx->>coalesce(to_jsonb(children[j])::text,'null'))::integer;
  outdegree[u]:=outdegree[u]+1;fanout:=greatest(fanout,outdegree[u]);
  -- SQL recursion joins with =, so NULL parent never connects to NULL child.
  IF parents[j] IS NULL THEN
   depth:=greatest(depth,1);
   IF children[j] IS NOT NULL THEN longest[v]:=greatest(longest[v],1);END IF;
  ELSE
   IF children[j] IS NOT NULL THEN indegree[v]:=indegree[v]+1;target[j]:=v;ELSE target[j]:=0;END IF;
   nextedge[j]:=firstedge[u];firstedge[u]:=j;
  END IF;
 END LOOP;
 IF fanout>32 THEN
  RAISE EXCEPTION 'Complete lineage capacity exceeded (nodes %, edges %, fanout %, depth %)',nodes,edges,fanout,depth USING ERRCODE='23514',CONSTRAINT='dreamecho_lineage_capacity';
 END IF;
 FOR j IN 1..n LOOP IF indegree[j]=0 THEN queue:=array_append(queue,j);END IF;END LOOP;
 WHILE head<=cardinality(queue) LOOP
  cur:=queue[head];head:=head+1;visited:=visited+1;edge_no:=firstedge[cur];
  WHILE edge_no<>0 LOOP
   v:=target[edge_no];pending_depth:=longest[cur]+1;depth:=greatest(depth,pending_depth);
   IF v<>0 THEN
    longest[v]:=greatest(longest[v],pending_depth);indegree[v]:=indegree[v]-1;
    IF indegree[v]=0 THEN queue:=array_append(queue,v);END IF;
   END IF;
   edge_no:=nextedge[edge_no];
  END LOOP;
 END LOOP;
 IF visited<n THEN depth:=33;END IF;
 IF depth>32 THEN
  RAISE EXCEPTION 'Complete lineage capacity exceeded (nodes %, edges %, fanout %, depth %)',nodes,edges,fanout,depth USING ERRCODE='23514',CONSTRAINT='dreamecho_lineage_capacity';
 END IF;
END $$;
RESET ROLE;
