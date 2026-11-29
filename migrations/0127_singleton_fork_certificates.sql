-- Singleton fast path; canonical 0122 multi-ID path and authority checks retained.
-- Source 0122 SHA-256 834b6f80a456843edcf1ac06d0e8c439925361ac11460e3482f49a757a1a0579
SET ROLE dreamecho_migration_owner;
CREATE OR REPLACE FUNCTION dreamecho_memory.branch_fork_certificates(t text,p text,r text,i text,b text,ids text[]) RETURNS TABLE(source_id text,certificate text)
LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE result_json jsonb;earliest_expiry timestamptz;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false) OR ids IS NULL OR cardinality(ids)>256 OR(cardinality(ids)>0 AND array_ndims(ids) IS DISTINCT FROM 1) THEN RAISE EXCEPTION 'Fork certificate scope or inputs denied' USING ERRCODE='42501';END IF;
 IF array_position(ids,NULL) IS NOT NULL OR cardinality(ids)<>(SELECT count(DISTINCT id) FROM unnest(ids)id) THEN RAISE EXCEPTION 'Fork certificate source identities denied' USING ERRCODE='42501';END IF;
 IF cardinality(ids)=0 THEN RETURN;END IF;
 IF dreamecho_memory.sources_readable(t,p,r,i,b,ids) IS NOT TRUE THEN RAISE EXCEPTION 'Fork certificate source unavailable' USING ERRCODE='42501';END IF;
 IF cardinality(ids)=1 THEN
  WITH RECURSIVE ancestry(id) AS (
   SELECT x.id FROM unnest(ids) AS x(id)
   UNION SELECT d.parent_source_id::text FROM ancestry a JOIN dreamecho_memory.dependencies d ON d.child_source_id=a.id
    WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(t,p,r,i,b)
  ), ancestor_ids AS MATERIALIZED (SELECT id FROM ancestry),
  source_rows AS MATERIALIZED (
   SELECT s.source_id::text AS id,to_jsonb(s) AS payload FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id IN(SELECT id FROM ancestor_ids)
  ), change_rows AS MATERIALIZED (
   SELECT c.sequence,to_jsonb(c) AS payload FROM dreamecho_memory.source_changes c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(t,p,r,i,b)AND c.source_id IN(SELECT id FROM ancestor_ids)AND c.change_kind IN('PERMISSION','CORRECTION','BLOCKED','ERASED')
  ), permission_rows AS MATERIALIZED (
   SELECT g.record_id,g.valid_until,to_jsonb(g)||jsonb_build_object('currentlyValid',g.valid_until>clock_timestamp()) AS payload FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.source_id IN(SELECT id FROM ancestor_ids)
  ), disclosure_rows AS MATERIALIZED (
   SELECT g.record_id,g.valid_until,to_jsonb(g)||jsonb_build_object('currentlyValid',g.valid_until>clock_timestamp()) AS payload FROM dreamecho_memory.disclosure_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.source_id IN(SELECT id FROM ancestor_ids)
  ), record_facets AS MATERIALIZED (
   SELECT m.projection#>>'{body,fact,facet}' AS facet,m.projection#>>'{body,fact,purpose}' AS purpose FROM dreamecho_memory.records m WHERE(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id)=(t,p,r,i,b)AND m.source_id IN(SELECT id FROM ancestor_ids)
  ), fork_record_facets AS MATERIALIZED (
   SELECT m.facet,m.purpose FROM dreamecho_memory.branch_fork_records m WHERE(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id)=(t,p,r,i,b)AND m.primary_source_id IN(SELECT id FROM ancestor_ids)
  ), relevant_suppressions AS MATERIALIZED (
   SELECT x.suppression_epoch,to_jsonb(x) AS payload FROM dreamecho_memory.profile_suppressions x
   WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.active
    AND (x.source_id IN(SELECT id FROM ancestor_ids) OR x.facet='*'
     OR EXISTS(SELECT 1 FROM record_facets m WHERE m.facet=x.facet AND m.purpose=x.purpose)
     OR EXISTS(SELECT 1 FROM fork_record_facets m WHERE m.facet=x.facet AND m.purpose=x.purpose))
  ), result_body AS MATERIALIZED (
   SELECT jsonb_build_object(
    'sources',(SELECT coalesce(jsonb_agg(s.payload ORDER BY s.id),'[]'::jsonb) FROM source_rows s),
    'changes',(SELECT coalesce(jsonb_agg(c.payload ORDER BY c.sequence),'[]'::jsonb) FROM change_rows c),
    'permissions',(SELECT coalesce(jsonb_agg(g.payload ORDER BY g.record_id),'[]'::jsonb) FROM permission_rows g),
    'disclosures',(SELECT coalesce(jsonb_agg(g.payload ORDER BY g.record_id),'[]'::jsonb) FROM disclosure_rows g),
    'suppressions',(SELECT coalesce(jsonb_agg(x.payload ORDER BY x.suppression_epoch),'[]'::jsonb) FROM relevant_suppressions x)
   ) AS body
  )
  SELECT jsonb_build_array(jsonb_build_object('source_id',(SELECT id FROM unnest(ids) AS x(id)),
    'certificate',CASE WHEN EXISTS(SELECT 1 FROM relevant_suppressions x GROUP BY x.suppression_epoch HAVING count(*)>1)
     THEN dreamecho_memory.branch_fork_certificate(t,p,r,i,b,(SELECT id FROM unnest(ids) AS x(id)))
     ELSE 'sha256:'||encode(sha256(convert_to(result_body.body::text,'UTF8')),'hex') END)),
   (SELECT min(v.valid_until) FROM (SELECT g.valid_until FROM permission_rows g WHERE g.payload->>'currentlyValid'='true' UNION ALL SELECT g.valid_until FROM disclosure_rows g WHERE g.payload->>'currentlyValid'='true') v)
  INTO result_json,earliest_expiry FROM result_body;
 ELSE
 WITH RECURSIVE roots(root_id,ordinality) AS MATERIALIZED (SELECT x.id,x.ord FROM unnest(ids) WITH ORDINALITY AS x(id,ord)),
 ancestry(root_id,id) AS (
  SELECT x.root_id,x.root_id FROM roots x
  UNION SELECT a.root_id,d.parent_source_id::text FROM ancestry a JOIN dreamecho_memory.dependencies d ON d.child_source_id=a.id WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(t,p,r,i,b)
 ), union_ids(id) AS MATERIALIZED (SELECT DISTINCT a.id FROM ancestry a),
 source_rows AS MATERIALIZED (
  SELECT s.source_id::text AS id,to_jsonb(s) AS payload FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id IN(SELECT u.id FROM union_ids u)
 ), change_rows AS MATERIALIZED (
  SELECT c.source_id::text AS id,c.sequence,to_jsonb(c) AS payload FROM dreamecho_memory.source_changes c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(t,p,r,i,b)AND c.source_id IN(SELECT u.id FROM union_ids u)AND c.change_kind IN('PERMISSION','CORRECTION','BLOCKED','ERASED')
 ), permission_rows AS MATERIALIZED (
  SELECT g.source_id::text AS id,g.record_id,g.valid_until,to_jsonb(g)||jsonb_build_object('currentlyValid',g.valid_until>clock_timestamp()) AS payload FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.source_id IN(SELECT u.id FROM union_ids u)
 ), disclosure_rows AS MATERIALIZED (
  SELECT g.source_id::text AS id,g.record_id,g.valid_until,to_jsonb(g)||jsonb_build_object('currentlyValid',g.valid_until>clock_timestamp()) AS payload FROM dreamecho_memory.disclosure_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.source_id IN(SELECT u.id FROM union_ids u)
 ), suppression_rows AS MATERIALIZED (
  SELECT x.source_id::text AS id,x.facet,x.purpose,x.suppression_epoch,to_jsonb(x) AS payload FROM dreamecho_memory.profile_suppressions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.active
 ), record_facets AS MATERIALIZED (
  SELECT m.source_id::text AS id,m.projection#>>'{body,fact,facet}' AS facet,m.projection#>>'{body,fact,purpose}' AS purpose FROM dreamecho_memory.records m WHERE(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id)=(t,p,r,i,b)AND m.source_id IN(SELECT u.id FROM union_ids u)
 ), fork_record_facets AS MATERIALIZED (
  SELECT m.primary_source_id::text AS id,m.facet,m.purpose FROM dreamecho_memory.branch_fork_records m WHERE(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id)=(t,p,r,i,b)AND m.primary_source_id IN(SELECT u.id FROM union_ids u)
 ), relevant_suppressions AS MATERIALIZED (
  SELECT rt.root_id,x.suppression_epoch,x.payload FROM roots rt CROSS JOIN suppression_rows x WHERE
   EXISTS(SELECT 1 FROM ancestry a WHERE a.root_id=rt.root_id AND a.id=x.id) OR x.facet='*'
   OR EXISTS(SELECT 1 FROM record_facets m JOIN ancestry a ON a.id=m.id WHERE a.root_id=rt.root_id AND m.facet=x.facet AND m.purpose=x.purpose)
   OR EXISTS(SELECT 1 FROM fork_record_facets m JOIN ancestry a ON a.id=m.id WHERE a.root_id=rt.root_id AND m.facet=x.facet AND m.purpose=x.purpose)
 ), tied_suppression_roots AS MATERIALIZED (
  SELECT DISTINCT q.root_id FROM (SELECT x.root_id,x.suppression_epoch FROM relevant_suppressions x GROUP BY x.root_id,x.suppression_epoch HAVING count(*)>1) q
 ), per_root AS MATERIALIZED (
  SELECT rt.root_id,rt.ordinality,jsonb_build_object(
   'sources',(SELECT coalesce(jsonb_agg(s.payload ORDER BY s.id),'[]'::jsonb) FROM source_rows s WHERE EXISTS(SELECT 1 FROM ancestry a WHERE a.root_id=rt.root_id AND a.id=s.id)),
   'changes',(SELECT coalesce(jsonb_agg(c.payload ORDER BY c.sequence),'[]'::jsonb) FROM change_rows c WHERE EXISTS(SELECT 1 FROM ancestry a WHERE a.root_id=rt.root_id AND a.id=c.id)),
   'permissions',(SELECT coalesce(jsonb_agg(g.payload ORDER BY g.record_id),'[]'::jsonb) FROM permission_rows g WHERE EXISTS(SELECT 1 FROM ancestry a WHERE a.root_id=rt.root_id AND a.id=g.id)),
   'disclosures',(SELECT coalesce(jsonb_agg(g.payload ORDER BY g.record_id),'[]'::jsonb) FROM disclosure_rows g WHERE EXISTS(SELECT 1 FROM ancestry a WHERE a.root_id=rt.root_id AND a.id=g.id)),
   'suppressions',(SELECT coalesce(jsonb_agg(x.payload ORDER BY x.suppression_epoch),'[]'::jsonb) FROM relevant_suppressions x WHERE x.root_id=rt.root_id)
  ) AS body FROM roots rt
 )
 SELECT (SELECT coalesce(jsonb_agg(jsonb_build_object('source_id',q.root_id,'certificate',CASE WHEN EXISTS(SELECT 1 FROM tied_suppression_roots z WHERE z.root_id=q.root_id) THEN dreamecho_memory.branch_fork_certificate(t,p,r,i,b,q.root_id) ELSE 'sha256:'||encode(sha256(convert_to(q.body::text,'UTF8')),'hex') END) ORDER BY q.ordinality),'[]'::jsonb) FROM per_root q),
        (SELECT min(v.valid_until) FROM (SELECT g.valid_until FROM permission_rows g WHERE g.payload->>'currentlyValid'='true' UNION ALL SELECT g.valid_until FROM disclosure_rows g WHERE g.payload->>'currentlyValid'='true') v)
 INTO result_json,earliest_expiry;
 END IF;
 IF EXISTS(SELECT 1 FROM jsonb_array_elements(result_json) x WHERE x->>'certificate' IS NULL) THEN RAISE EXCEPTION 'Fork certificate source unavailable' USING ERRCODE='42501';END IF;
 IF earliest_expiry IS NOT NULL AND earliest_expiry<=clock_timestamp() THEN RAISE EXCEPTION 'Fork certificate authorization expired during batch' USING ERRCODE='42501';END IF;
 RETURN QUERY SELECT v.source_id,v.certificate FROM jsonb_to_recordset(result_json) AS v(source_id text,certificate text);
END $$;
RESET ROLE;
