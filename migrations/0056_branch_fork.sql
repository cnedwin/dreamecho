-- Exact historical World baselines and governed prefix inheritance. No wallets,
-- reservations, runs, model jobs, or provider calls are duplicated by a fork.
SET ROLE dreamecho_migration_owner;
CREATE TABLE dreamecho_world.branch_fork_snapshots(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 event_sequence dreamecho_identity.safe_counter NOT NULL,state_hash dreamecho_identity.digest NOT NULL,
 runtime_state jsonb NOT NULL CHECK(jsonb_typeof(runtime_state)='object' AND octet_length(runtime_state::text)<=2097152),
 captured_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,event_sequence),
 UNIQUE(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,state_hash),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches
);
CREATE TABLE dreamecho_world.branch_fork_commands(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,
 instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 parent_branch_id dreamecho_identity.opaque_id NOT NULL,fork_sequence dreamecho_identity.safe_counter NOT NULL,
 snapshot_hash dreamecho_identity.digest NOT NULL,snapshot_captured_at timestamptz NOT NULL,
 idempotency_key text NOT NULL CHECK(idempotency_key ~ '^[A-Za-z0-9_-]{16,128}$'),
 request_fingerprint dreamecho_identity.digest NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id),
 UNIQUE(tenant_id,principal_id,idempotency_key),CHECK(branch_id<>parent_branch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id) REFERENCES dreamecho_world.branches DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,parent_branch_id,fork_sequence,snapshot_hash) REFERENCES dreamecho_world.branch_fork_snapshots(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,state_hash)
);
DO $rls$ DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['branch_fork_snapshots','branch_fork_commands'] LOOP
  EXECUTE format('ALTER TABLE dreamecho_world.%I ENABLE ROW LEVEL SECURITY',n);
  EXECUTE format('ALTER TABLE dreamecho_world.%I FORCE ROW LEVEL SECURITY',n);
  EXECUTE format('CREATE POLICY own_fork ON dreamecho_world.%I TO dreamecho_core,dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)) WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region) AND dreamecho_operations.object_matches(instance_id,branch_id))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_world.%I FROM PUBLIC,dreamecho_runtime',n);
  EXECUTE format('GRANT SELECT,INSERT ON dreamecho_world.%I TO dreamecho_core',n);
  EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_world.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);
 END LOOP;
END $rls$;

-- Preserve the exact ancestral metric revision without forging an event/run in
-- the child. The original event remains at its actual branch and sequence.
ALTER TABLE dreamecho_world.runtime_relationship_metrics
 ADD COLUMN inherited_revision dreamecho_identity.safe_counter NOT NULL DEFAULT 0,
 ADD COLUMN inherited_rule_event_branch_id dreamecho_identity.opaque_id,
 ADD COLUMN inherited_rule_event_id dreamecho_identity.opaque_id;
DO $metric_basis$DECLARE c record;found_count integer=0;BEGIN
 FOR c IN SELECT conname FROM pg_constraint WHERE conrelid='dreamecho_world.runtime_relationship_metrics'::regclass AND contype='c'AND pg_get_constraintdef(oid)='CHECK ((((revision)::bigint = 0) OR (rule_event_id IS NOT NULL)))' LOOP
  found_count=found_count+1;EXECUTE format('ALTER TABLE dreamecho_world.runtime_relationship_metrics DROP CONSTRAINT %I',c.conname);
 END LOOP;
 IF found_count<>1 THEN RAISE EXCEPTION 'Exact original metric-event check unavailable';END IF;
END $metric_basis$;
ALTER TABLE dreamecho_world.runtime_relationship_metrics
 ADD CHECK(inherited_revision<=revision),
 ADD CHECK((inherited_rule_event_id IS NULL)=(inherited_rule_event_branch_id IS NULL)),
 ADD CHECK(inherited_revision=0 OR inherited_rule_event_id IS NOT NULL),
 ADD CHECK(revision=0 OR rule_event_id IS NOT NULL OR(revision=inherited_revision AND inherited_rule_event_id IS NOT NULL)),
 ADD FOREIGN KEY(tenant_id,principal_id,region,instance_id,inherited_rule_event_branch_id,inherited_rule_event_id)REFERENCES dreamecho_world.events(tenant_id,principal_id,region,instance_id,branch_id,event_id);

-- World facts only. Static tables are reviewed here rather than accepting table
-- names or SQL from a request. Snapshot entries retain original metric revisions.
CREATE FUNCTION dreamecho_world.capture_branch_fork_snapshot(t text,p text,r text,i text,b text) RETURNS void
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE w dreamecho_world.branches%ROWTYPE; n text; rows_json jsonb; body jsonb='{}';
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r) AND dreamecho_operations.object_matches(i,b),false) THEN RAISE EXCEPTION 'Fork snapshot scope denied' USING ERRCODE='42501';END IF;
 SELECT * INTO w FROM dreamecho_world.branches x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b) FOR UPDATE;
 IF w.branch_id IS NULL THEN RAISE EXCEPTION 'Fork parent missing' USING ERRCODE='P0002';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_snapshots x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.event_sequence)=(t,p,r,i,b,w.revision)) THEN RETURN;END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_scenes x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)) THEN RETURN;END IF;
 FOREACH n IN ARRAY ARRAY['runtime_scenes','runtime_characters','runtime_inventory','runtime_decisions','runtime_options','runtime_hotspots','runtime_rules','runtime_relationship_metrics','public_scene_catalog','private_scene_transition_rules','private_playtest_choice_bindings','story_scene_catalog','story_decision_scenes','story_transition_rules'] LOOP
  EXECUTE format('SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text),''[]'') FROM dreamecho_world.%I x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=($1,$2,$3,$4,$5)',n) INTO rows_json USING t,p,r,i,b;
  body=body||jsonb_build_object(n,rows_json);
 END LOOP;
 INSERT INTO dreamecho_world.branch_fork_snapshots(tenant_id,principal_id,region,instance_id,branch_id,event_sequence,state_hash,runtime_state)
 VALUES(t,p,r,i,b,w.revision,'sha256:'||encode(sha256(convert_to(body::text,'UTF8')),'hex'),body);
END $$;

-- Deferred capture sees the complete final World projection, including setup
-- performed after branch insertion and effects performed after revision CAS.
CREATE FUNCTION dreamecho_world.close_branch_fork_snapshot() RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE old_i text=current_setting('dreamecho.instance_id',true);old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region),false) THEN RAISE EXCEPTION 'Snapshot owner denied' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.instance_id',NEW.instance_id,true),set_config('dreamecho.branch_id',NEW.branch_id,true);
 PERFORM dreamecho_world.capture_branch_fork_snapshot(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id);
 PERFORM set_config('dreamecho.instance_id',coalesce(old_i,''),true),set_config('dreamecho.branch_id',coalesce(old_b,''),true);RETURN NEW;
END $$;
CREATE CONSTRAINT TRIGGER branch_fork_snapshot_closed AFTER INSERT OR UPDATE ON dreamecho_world.branches DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION dreamecho_world.close_branch_fork_snapshot();

CREATE FUNCTION dreamecho_world.create_branch_fork(t text,p text,r text,i text,parent text,child text,expected bigint,cutoff bigint,snapshot_digest text,request_key text,fingerprint text) RETURNS jsonb
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE original dreamecho_world.branch_fork_commands%ROWTYPE;snap dreamecho_world.branch_fork_snapshots%ROWTYPE;w dreamecho_world.branches%ROWTYPE;n text;row_data jsonb;rewritten jsonb;depth integer;stamp timestamptz=clock_timestamp();
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r) AND dreamecho_operations.object_matches(i,parent),false) OR child !~ '^de_branch_[0-9a-hjkmnp-tv-z]{26}$' OR parent=child OR cutoff>expected THEN RAISE EXCEPTION 'Fork command scope denied' USING ERRCODE='42501';END IF;
 -- Serialize the ORIGINAL operation key before any branch insert. The unique
 -- index remains authoritative; hash collisions only serialize, never alias.
 PERFORM pg_advisory_xact_lock(hashtextextended(t||':'||p||':timeline.branch.create:'||request_key,0));
 SELECT * INTO original FROM dreamecho_world.branch_fork_commands x WHERE x.tenant_id=t AND x.principal_id=p AND x.idempotency_key=request_key;
 IF FOUND THEN
  IF original.request_fingerprint<>fingerprint THEN RAISE EXCEPTION 'Fork idempotency conflict' USING ERRCODE='23505';END IF;
  RETURN jsonb_build_object('InstanceID',original.instance_id,'BranchID',original.branch_id,'ParentBranchID',original.parent_branch_id,'IdempotencyKey',original.idempotency_key,'RequestFingerprint',original.request_fingerprint,'ForkEventSequence',original.fork_sequence,'WorldRevision',original.fork_sequence,'CreatedAt',original.created_at,'Replayed',true);
 END IF;
 SELECT * INTO w FROM dreamecho_world.branches x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,parent) FOR UPDATE;
 IF w.branch_id IS NULL OR w.revision<>expected OR w.active_turn_id IS NOT NULL THEN RAISE EXCEPTION 'Fork revision or active turn conflict' USING ERRCODE='23505';END IF;
 WITH RECURSIVE ancestry(branch_id,level)AS(SELECT parent,0 UNION ALL SELECT x.parent_branch_id,a.level+1 FROM dreamecho_world.branch_fork_commands x JOIN ancestry a ON x.branch_id=a.branch_id WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id)=(t,p,r,i)AND x.parent_branch_id IS NOT NULL AND a.level<17) SELECT max(level)INTO depth FROM ancestry;
 IF (SELECT count(*)FROM dreamecho_world.branch_fork_commands x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id)=(t,p,r,i))>=128 THEN RAISE EXCEPTION 'Fork branch count budget exceeded' USING ERRCODE='23514';END IF;
 IF depth>=16 THEN RAISE EXCEPTION 'Fork lineage depth budget exceeded' USING ERRCODE='23514';END IF;
 SELECT * INTO snap FROM dreamecho_world.branch_fork_snapshots x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.event_sequence,x.state_hash)=(t,p,r,i,parent,cutoff,snapshot_digest);
 IF snap.branch_id IS NULL OR snap.state_hash<>'sha256:'||encode(sha256(convert_to(snap.runtime_state::text,'UTF8')),'hex') THEN RAISE EXCEPTION 'Exact historical fork snapshot unavailable' USING ERRCODE='23514';END IF;
 PERFORM set_config('dreamecho.branch_id',child,true);
 INSERT INTO dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id,revision,parent_branch_id,fork_sequence)VALUES(t,p,r,i,child,cutoff,parent,cutoff);
 INSERT INTO dreamecho_world.branch_fork_commands(tenant_id,principal_id,region,instance_id,branch_id,parent_branch_id,fork_sequence,snapshot_hash,snapshot_captured_at,idempotency_key,request_fingerprint,created_at)VALUES(t,p,r,i,child,parent,cutoff,snap.state_hash,snap.captured_at,request_key,fingerprint,stamp);
 -- The inherited revision/value stay exact. An explicit ancestral event basis
 -- replaces only the impossible child-local event FK; no parent event is copied.
 FOREACH n IN ARRAY ARRAY['runtime_scenes','runtime_characters','runtime_inventory','runtime_decisions','runtime_options','runtime_hotspots','runtime_rules','runtime_relationship_metrics','public_scene_catalog','private_scene_transition_rules','private_playtest_choice_bindings','story_scene_catalog','story_decision_scenes','story_transition_rules'] LOOP
  rewritten='[]';
  FOR row_data IN SELECT value FROM jsonb_array_elements(snap.runtime_state->n) LOOP
   row_data=row_data||jsonb_build_object('branch_id',child);
   IF n='runtime_relationship_metrics' THEN row_data=row_data||jsonb_build_object('inherited_revision',row_data->'revision','inherited_rule_event_branch_id',CASE WHEN row_data->>'rule_event_id'IS NOT NULL THEN parent ELSE row_data->>'inherited_rule_event_branch_id'END,'inherited_rule_event_id',coalesce(row_data->>'rule_event_id',row_data->>'inherited_rule_event_id'),'rule_event_id',null);END IF;
   rewritten=rewritten||jsonb_build_array(row_data);
  END LOOP;
  EXECUTE format('INSERT INTO dreamecho_world.%I SELECT * FROM jsonb_populate_recordset(NULL::dreamecho_world.%I,$1)',n,n) USING rewritten;
 END LOOP;
 -- Child discovery uses the immutable fork command; no root catalog is fabricated.
 PERFORM set_config('dreamecho.branch_id',parent,true);
 RETURN jsonb_build_object('InstanceID',i,'BranchID',child,'ParentBranchID',parent,'IdempotencyKey',request_key,'RequestFingerprint',fingerprint,'ForkEventSequence',cutoff,'WorldRevision',cutoff,'CreatedAt',stamp,'Replayed',false);
END $$;

-- Entry remains the ORIGINAL immutable Content adoption. No duplicate grant
-- consumption, fake creation receipt, or second world is introduced for a child.
CREATE FUNCTION dreamecho_world.branch_fork_entry_binding(t text,p text,r text,i text,b text) RETURNS jsonb
LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE out dreamecho_world.instance_entry_bindings%ROWTYPE;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r) AND dreamecho_operations.object_matches(i,b),false) THEN RETURN NULL;END IF;
 WITH RECURSIVE path(branch_id,level)AS(SELECT b,0 UNION ALL SELECT x.parent_branch_id,a.level+1 FROM dreamecho_world.branch_fork_commands x JOIN path a ON x.branch_id=a.branch_id WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id)=(t,p,r,i)AND a.level<16)
 SELECT e.* INTO out FROM path a JOIN dreamecho_world.instance_entry_bindings e ON e.branch_id=a.branch_id WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id)=(t,p,r,i)ORDER BY a.level LIMIT 1;
 IF out.branch_id IS NULL THEN RETURN NULL;END IF;
 RETURN jsonb_build_object('Kind',out.entry_kind,'ContentVersion',out.content_version,'BindingHash',coalesce(out.binding_hash,''),'OriginJSON',encode(convert_to(coalesce(out.origin_json::text,''),'UTF8'),'base64'),'JSON',encode(coalesce(out.binding_json,''::bytea),'base64'),'IngressSourceID',coalesce(out.ingress_source_id,''),'IngressContentHash',coalesce(out.projection_hash,''));
END $$;
REVOKE ALL ON FUNCTION dreamecho_world.capture_branch_fork_snapshot(text,text,text,text,text),dreamecho_world.close_branch_fork_snapshot(),dreamecho_world.create_branch_fork(text,text,text,text,text,text,bigint,bigint,text,text,text),dreamecho_world.branch_fork_entry_binding(text,text,text,text,text)FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_world.capture_branch_fork_snapshot(text,text,text,text,text),dreamecho_world.close_branch_fork_snapshot(),dreamecho_world.create_branch_fork(text,text,text,text,text,text,bigint,bigint,text,text,text),dreamecho_world.branch_fork_entry_binding(text,text,text,text,text)TO dreamecho_core;

-- Fork metadata contains provenance, never a new actual observation. Source
-- aliases retain the same opaque ID and bytes inside a different branch scope.
CREATE TABLE dreamecho_memory.branch_fork_sources(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,parent_branch_id dreamecho_identity.opaque_id NOT NULL,observer_id dreamecho_identity.opaque_id,
 parent_certificates jsonb NOT NULL CHECK(jsonb_typeof(parent_certificates)='object'),origin_source jsonb NOT NULL,origin_scope jsonb NOT NULL,lineage jsonb NOT NULL CHECK(jsonb_typeof(lineage)='array' AND jsonb_array_length(lineage)BETWEEN 1 AND 16),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id)REFERENCES dreamecho_world.branch_fork_commands,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id)REFERENCES dreamecho_memory.sources DEFERRABLE INITIALLY DEFERRED,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,parent_branch_id,source_id)REFERENCES dreamecho_memory.sources
);
CREATE TABLE dreamecho_memory.branch_fork_acquisitions(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 record_id dreamecho_identity.opaque_id NOT NULL,source_id dreamecho_identity.opaque_id NOT NULL,source_revision dreamecho_identity.safe_counter NOT NULL,
 observer_id dreamecho_identity.opaque_id NOT NULL,purpose text NOT NULL,
 origin_acquisition jsonb NOT NULL,origin_scope jsonb NOT NULL,lineage jsonb NOT NULL CHECK(jsonb_typeof(lineage)='array' AND jsonb_array_length(lineage)BETWEEN 1 AND 16),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,record_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id)REFERENCES dreamecho_memory.branch_fork_sources
);
CREATE TABLE dreamecho_memory.branch_fork_ingresses(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 source_id dreamecho_identity.opaque_id NOT NULL,origin_row jsonb NOT NULL,actor_bindings jsonb NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,source_id)REFERENCES dreamecho_memory.branch_fork_sources
);
CREATE TABLE dreamecho_memory.branch_fork_bootstraps(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 observer_id dreamecho_identity.opaque_id NOT NULL,bootstrap_row jsonb NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,observer_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id)REFERENCES dreamecho_world.branch_fork_commands
);
CREATE TABLE dreamecho_memory.branch_fork_groups(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 group_id dreamecho_identity.opaque_id NOT NULL,origin_scope jsonb NOT NULL,origin_branch_id dreamecho_identity.opaque_id NOT NULL,components_hash dreamecho_identity.digest NOT NULL,source_ids text[]NOT NULL CHECK(cardinality(source_ids)BETWEEN 1 AND 256),observer_id dreamecho_identity.opaque_id,public boolean NOT NULL,purpose text NOT NULL,
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,group_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,origin_branch_id,group_id)REFERENCES dreamecho_memory.evidence_groups
);
DO $rls$DECLARE n text;predicate text;BEGIN
 FOREACH n IN ARRAY ARRAY['branch_fork_sources','branch_fork_acquisitions','branch_fork_ingresses','branch_fork_bootstraps','branch_fork_groups']LOOP
  EXECUTE format('ALTER TABLE dreamecho_memory.%I ENABLE ROW LEVEL SECURITY',n);EXECUTE format('ALTER TABLE dreamecho_memory.%I FORCE ROW LEVEL SECURITY',n);
  predicate='dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)';
  IF n IN('branch_fork_sources','branch_fork_acquisitions','branch_fork_bootstraps','branch_fork_groups')THEN predicate=predicate||'AND dreamecho_operations.observer_matches(observer_id)';END IF;
  EXECUTE format('CREATE POLICY own_fork_metadata ON dreamecho_memory.%I TO dreamecho_core USING(%s)WITH CHECK(%s)',n,predicate,predicate);
  EXECUTE format('CREATE POLICY owner_fork_metadata ON dreamecho_memory.%I FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region))',n);
  EXECUTE format('REVOKE ALL ON dreamecho_memory.%I FROM PUBLIC,dreamecho_runtime',n);EXECUTE format('GRANT SELECT,INSERT ON dreamecho_memory.%I TO dreamecho_core',n);
  EXECUTE format('CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.%I FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row()',n);
 END LOOP;
END $rls$;
CREATE POLICY public_acquisition_prefix ON dreamecho_memory.branch_fork_acquisitions FOR SELECT TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)AND EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)=(branch_fork_acquisitions.tenant_id,branch_fork_acquisitions.principal_id,branch_fork_acquisitions.region,branch_fork_acquisitions.instance_id,branch_fork_acquisitions.branch_id,branch_fork_acquisitions.source_id)AND s.observer_id IS NULL));

-- Relevant ancestry and permissions only. Adding unrelated memory never changes
-- this certificate; revocation, expiry, correction and suppression do change it.
CREATE FUNCTION dreamecho_memory.branch_fork_certificate(t text,p text,r text,i text,b text,id text)RETURNS text
LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE body jsonb;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)OR NOT dreamecho_memory.source_readable(t,p,r,i,b,id)THEN RETURN NULL;END IF;
 WITH RECURSIVE ancestors(id)AS(SELECT id UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(t,p,r,i,b))
 SELECT jsonb_build_object(
 'sources',(SELECT coalesce(jsonb_agg(to_jsonb(s)ORDER BY s.source_id),'[]')FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id IN(SELECT a.id FROM ancestors a)),
 'changes',(SELECT coalesce(jsonb_agg(to_jsonb(c)ORDER BY c.sequence),'[]')FROM dreamecho_memory.source_changes c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(t,p,r,i,b)AND c.source_id IN(SELECT a.id FROM ancestors a)AND c.change_kind IN('PERMISSION','CORRECTION','BLOCKED','ERASED')),
 'permissions',(SELECT coalesce(jsonb_agg(to_jsonb(g)||jsonb_build_object('currentlyValid',g.valid_until>clock_timestamp())ORDER BY g.record_id),'[]')FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.source_id IN(SELECT a.id FROM ancestors a)),
 'disclosures',(SELECT coalesce(jsonb_agg(to_jsonb(g)||jsonb_build_object('currentlyValid',g.valid_until>clock_timestamp())ORDER BY g.record_id),'[]')FROM dreamecho_memory.disclosure_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.source_id IN(SELECT a.id FROM ancestors a)),
 'suppressions',(SELECT coalesce(jsonb_agg(to_jsonb(x)ORDER BY x.suppression_epoch),'[]')FROM dreamecho_memory.profile_suppressions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.active AND(x.source_id IN(SELECT a.id FROM ancestors a)OR x.facet='*'OR EXISTS(SELECT 1 FROM dreamecho_memory.records m WHERE(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id)=(t,p,r,i,b)AND m.source_id IN(SELECT a.id FROM ancestors a)AND m.projection#>>'{body,fact,facet}'=x.facet AND m.projection#>>'{body,fact,purpose}'=x.purpose)OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_records m WHERE(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id)=(t,p,r,i,b)AND m.primary_source_id IN(SELECT a.id FROM ancestors a)AND m.facet=x.facet AND m.purpose=x.purpose)))
 )INTO body;
 RETURN 'sha256:'||encode(sha256(convert_to(body::text,'UTF8')),'hex');
END $$;

CREATE FUNCTION dreamecho_memory.branch_fork_copy_current(t text,p text,r text,i text,b text,id text)RETURNS boolean
LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE link dreamecho_memory.branch_fork_sources%ROWTYPE;cert text;old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RETURN false;END IF;
 SELECT * INTO link FROM dreamecho_memory.branch_fork_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(t,p,r,i,b,id);
 IF NOT FOUND THEN RETURN true;END IF;
 PERFORM set_config('dreamecho.branch_id',link.parent_branch_id,true);
 cert=dreamecho_memory.branch_fork_certificate(t,p,r,i,link.parent_branch_id,id);
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
 RETURN cert IS NOT NULL AND cert=link.parent_certificates->>coalesce(current_setting('dreamecho.observer_id',true),'');
END $$;

-- Preserve every prior local/external check and require ALL inherited ancestors
-- to remain the same current source authority. A dead sibling is never traversed.
CREATE OR REPLACE FUNCTION dreamecho_memory.source_readable(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 WITH RECURSIVE ancestors(id)AS(SELECT $6 UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE d.tenant_id=$1 AND d.principal_id=$2 AND d.region=$3 AND d.instance_id=$4 AND d.branch_id=$5),
 external_ancestors(id)AS(SELECT $6 UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph($1,$2,$3,$4,$5)e JOIN external_ancestors a ON e.child_id=a.id)
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND instance_id=$4 AND branch_id=$5 AND read_ready)
 AND NOT dreamecho_memory.playtest_source_retired($1,$2,$3,$4,$5,$6)
 AND NOT EXISTS(SELECT 1 FROM ancestors a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id AND s.lifecycle='ACTIVE'))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a JOIN dreamecho_memory.sources s ON s.tenant_id=$1 AND s.principal_id=$2 AND s.region=$3 AND s.instance_id=$4 AND s.branch_id=$5 AND s.source_id=a.id WHERE s.source_kind='content_playtest_projection'AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=s.tenant_id AND o.principal_id=s.principal_id AND o.region=s.region AND o.instance_id=s.instance_id AND o.branch_id=s.branch_id AND o.source_id=s.source_id AND o.source_revision=s.revision AND o.projection_hash=s.content_hash AND o.expires_at>clock_timestamp()AND dreamecho_content.private_playtest_active(o.tenant_id,o.grant_author_principal_id,o.region,o.grant_id,o.principal_id)))
 AND NOT EXISTS(SELECT 1 FROM external_ancestors a WHERE NOT dreamecho_memory.branch_fork_copy_current($1,$2,$3,$4,$5,a.id))
$$;

CREATE FUNCTION dreamecho_memory.branch_fork_acquired(t text,p text,r text,i text,b text,s text,rev bigint,o text,purpose_name text,required_kind text DEFAULT NULL)RETURNS boolean
LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)
 AND EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id,a.source_revision,a.observer_id,a.purpose)=(t,p,r,i,b,s,rev,o,purpose_name)AND a.origin_acquisition->>'observation_id'IS NOT NULL AND(a.origin_acquisition->>'acquired_at')::timestamptz<=clock_timestamp()AND(required_kind IS NULL OR a.origin_acquisition->>'acquisition_kind'=required_kind))
 AND dreamecho_memory.branch_fork_copy_current(t,p,r,i,b,s)
$$;

CREATE FUNCTION dreamecho_memory.export_branch_fork(t text,p text,r text,i text,b text,cutoff bigint,at_time timestamptz)RETURNS jsonb
LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE ids text[];body_ids text[];grant_ids text[];records_json jsonb;body jsonb; n text;rows_json jsonb;groups_json jsonb;source_rows jsonb;link_rows jsonb;acquisition_rows jsonb;origin jsonb;bindings jsonb;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RAISE EXCEPTION 'Fork Memory parent denied' USING ERRCODE='42501';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_snapshots x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.event_sequence,x.captured_at)=(t,p,r,i,b,cutoff,at_time))THEN RAISE EXCEPTION 'Fork exact cutoff unavailable' USING ERRCODE='23514';END IF;
 records_json=dreamecho_memory.export_branch_fork_records(t,p,r,i,b,cutoff,at_time);
 WITH RECURSIVE initial(id)AS(
  SELECT a.source_id::text FROM dreamecho_memory.acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)=(t,p,r,i,b)AND a.event_sequence<=cutoff AND a.acquired_at<=at_time AND a.observation_id IS NOT NULL
  UNION SELECT a.source_id::text FROM dreamecho_memory.branch_fork_acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)=(t,p,r,i,b)
  UNION SELECT x.source_id::text FROM dreamecho_memory.content_ingress_origins x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.imported_at<=at_time
  UNION SELECT x.source_id::text FROM dreamecho_memory.branch_fork_ingresses x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)
  UNION SELECT x.configuration_source_id::text FROM dreamecho_memory.character_bootstrap_bindings x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)
  UNION SELECT x.bootstrap_row->>'configuration_source_id'FROM dreamecho_memory.branch_fork_bootstraps x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)
  UNION SELECT jsonb_array_elements_text(x->'source_ids')FROM jsonb_array_elements(records_json)x
 ),closure(id)AS(SELECT id FROM initial UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN closure c ON d.child_source_id=c.id WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(t,p,r,i,b))
 SELECT coalesce(array_agg(s.source_id::text ORDER BY s.source_id),'{}')INTO ids FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id IN(SELECT c.id FROM closure c)AND(s.recorded_at<=at_time OR s.source_id IN(SELECT jsonb_array_elements_text(x->'source_ids')FROM jsonb_array_elements(records_json)x))AND s.lifecycle='ACTIVE'AND dreamecho_memory.source_readable(t,p,r,i,b,s.source_id)AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_changes c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.source_id)=(t,p,r,i,b,s.source_id)AND c.recorded_at>at_time AND c.change_kind IN('CORRECTION','BLOCKED','ERASED'));
 IF cardinality(ids)>256 THEN RAISE EXCEPTION 'Fork complete source budget exceeded' USING ERRCODE='23514';END IF;
 -- Never flatten a partially readable ancestry into an independent new source.
 IF EXISTS(SELECT 1 FROM dreamecho_memory.dependencies d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(t,p,r,i,b)AND d.child_source_id=ANY(ids)AND NOT d.parent_source_id=ANY(ids))THEN RAISE EXCEPTION 'Fork complete source lineage unavailable' USING ERRCODE='42501';END IF;
 -- Keep candidate/context/private behavior ancestry as hashes and origin links.
 -- Only actual known prefix statements and the public authored ingress have
 -- copied bodies or inherited grants. Private configurations stay at origin.
 SELECT coalesce(array_agg(s.source_id::text ORDER BY s.source_id),'{}')INTO body_ids FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id=ANY(ids)AND(
  (s.source_kind IN('message','event','delivery','memory')AND(EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id)=(t,p,r,i,b,s.source_id)AND a.event_sequence<=cutoff AND a.acquired_at<=at_time AND a.observation_id IS NOT NULL)OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id)=(t,p,r,i,b,s.source_id))))
  OR s.source_kind='content_playtest_projection'OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_ingresses f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.source_id)=(t,p,r,i,b,s.source_id)));
 -- Actual acquisition alone does not restore revoked reuse/body authority.
 SELECT coalesce(array_agg(s.source_id::text ORDER BY s.source_id),'{}')INTO body_ids FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id=ANY(body_ids)AND(s.source_kind='content_playtest_projection'OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_ingresses f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.source_id)=(t,p,r,i,b,s.source_id))OR EXISTS(
 SELECT 1 FROM(SELECT a.observer_id,a.purpose FROM dreamecho_memory.acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id)=(t,p,r,i,b,s.source_id)AND a.event_sequence<=cutoff AND a.acquired_at<=at_time AND a.observation_id IS NOT NULL UNION SELECT a.observer_id,a.purpose FROM dreamecho_memory.branch_fork_acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id)=(t,p,r,i,b,s.source_id))known
 WHERE 2=(SELECT count(DISTINCT g.permission)FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.observer_id,g.purpose)=(t,p,r,i,b,s.source_id,known.observer_id,known.purpose)AND g.permission IN('metadata.read','generation.use')AND g.valid_until>clock_timestamp())AND(EXISTS(SELECT 1 FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.observer_id,g.purpose,g.permission)=(t,p,r,i,b,s.source_id,known.observer_id,known.purpose,'private_body.read')AND g.valid_until>clock_timestamp())OR(s.observer_id IS NULL AND EXISTS(SELECT 1 FROM dreamecho_memory.disclosure_grants d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.source_id,d.observer_id,d.purpose,d.audience_kind)=(t,p,r,i,b,s.source_id,known.observer_id,known.purpose,'PUBLIC')AND d.valid_until>clock_timestamp())))));
 IF EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id=ANY(body_ids)AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.source_bodies bytes WHERE(bytes.tenant_id,bytes.principal_id,bytes.region,bytes.instance_id,bytes.branch_id,bytes.source_id,bytes.source_revision)=(t,p,r,i,b,s.source_id,s.revision)AND 'sha256:'||encode(sha256(convert_to(bytes.body,'UTF8')),'hex')=s.content_hash))THEN RAISE EXCEPTION 'Exact inherited source bytes unavailable' USING ERRCODE='42501';END IF;
 IF EXISTS(SELECT 1 FROM jsonb_array_elements(records_json)m CROSS JOIN LATERAL jsonb_array_elements_text(m->'source_ids')s WHERE NOT s=ANY(ids))THEN RAISE EXCEPTION 'Exact historical cognition lineage unavailable' USING ERRCODE='42501';END IF;
 SELECT coalesce(jsonb_agg(to_jsonb(s)ORDER BY s.source_id),'[]')INTO source_rows FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id=ANY(ids);
 SELECT coalesce(jsonb_agg(jsonb_build_object('source_id',s.source_id,'observer_id',s.observer_id,'parent_certificates',jsonb_build_object(coalesce(current_setting('dreamecho.observer_id',true),''),dreamecho_memory.branch_fork_certificate(t,p,r,i,b,s.source_id)),'origin_source',coalesce(x.origin_source,jsonb_build_object('sourceId',s.source_id,'sourceRevision',s.revision,'contentHash',s.content_hash,'sourceKind',s.source_kind,'origin',coalesce((SELECT jsonb_build_object('turnId',o.turn_id,'runId',o.run_id)FROM dreamecho_memory.source_origins o WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.source_id)=(t,p,r,i,b,s.source_id)),'{}'))),'origin_scope',coalesce(x.origin_scope,jsonb_build_object('tenantId',t,'instanceId',i,'branchId',b)),'lineage',coalesce(x.lineage,'[]'))ORDER BY s.source_id),'[]')INTO link_rows FROM dreamecho_memory.sources s LEFT JOIN dreamecho_memory.branch_fork_sources x USING(tenant_id,principal_id,region,instance_id,branch_id,source_id)WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b)AND s.source_id=ANY(ids);
 SELECT coalesce(jsonb_agg(v ORDER BY v->>'record_id'),'[]')INTO acquisition_rows FROM(
 SELECT jsonb_build_object('record_id',a.record_id,'source_id',a.source_id,'source_revision',a.source_revision,'observer_id',a.observer_id,'purpose',a.purpose,'origin_acquisition',to_jsonb(a),'origin_scope',jsonb_build_object('tenantId',t,'instanceId',i,'branchId',b),'lineage','[]'::jsonb)v FROM dreamecho_memory.acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)=(t,p,r,i,b)AND a.source_id=ANY(body_ids)AND a.event_sequence<=cutoff AND a.acquired_at<=at_time AND a.observation_id IS NOT NULL
 UNION ALL SELECT to_jsonb(a)-'tenant_id'-'principal_id'-'region'-'instance_id'-'branch_id'FROM dreamecho_memory.branch_fork_acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)=(t,p,r,i,b)AND a.source_id=ANY(body_ids))q;
 SELECT jsonb_build_object('learning_enabled',g.learning_enabled)INTO body FROM dreamecho_memory.governance_controls g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b);
 body=jsonb_build_object('sources',source_rows,'links',link_rows,'inheritedAcquisitions',acquisition_rows,'records',records_json,'governance',body);
 -- An accepted cognition primary has explicit reuse authority but no copied
 -- prose or acquisition. Preserve only its exact grants as alias metadata.
 SELECT array_agg(DISTINCT source_id ORDER BY source_id)INTO grant_ids FROM(SELECT unnest(body_ids)AS source_id UNION SELECT x->>'primary_source_id'FROM jsonb_array_elements(records_json)x)q;
 FOREACH n IN ARRAY ARRAY['source_bodies','source_grants','disclosure_grants']LOOP
  EXECUTE format('SELECT coalesce(jsonb_agg(to_jsonb(x)ORDER BY to_jsonb(x)::text),''[]'')FROM dreamecho_memory.%I x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=($1,$2,$3,$4,$5)AND x.source_id=ANY($6)',n)INTO rows_json USING t,p,r,i,b,CASE WHEN n='source_grants'THEN grant_ids ELSE body_ids END;body=body||jsonb_build_object(n,rows_json);
 END LOOP;
 SELECT coalesce(jsonb_agg(to_jsonb(d)ORDER BY d.parent_source_id,d.child_source_id),'[]')INTO rows_json FROM dreamecho_memory.dependencies d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(t,p,r,i,b)AND d.child_source_id=ANY(ids)AND d.parent_source_id=ANY(ids);body=body||jsonb_build_object('dependencies',rows_json);
 SELECT coalesce(jsonb_agg(v ORDER BY v->>'group_id'),'[]')INTO groups_json FROM(
  SELECT jsonb_build_object('group_id',g.group_id,'observer_id',g.observer_id,'public',g.public,'purpose',g.purpose,'origin_branch_id',b,'origin_scope',jsonb_build_object('tenantId',t,'instanceId',i,'branchId',b),'components_hash','sha256:'||encode(sha256(convert_to(g.components::text,'UTF8')),'hex'),'source_ids',(SELECT jsonb_agg(a.source_id ORDER BY a.source_id)FROM dreamecho_memory.evidence_group_sources a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.group_id)=(t,p,r,i,b,g.group_id)))v FROM dreamecho_memory.evidence_groups g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.valid_from<=at_time AND(g.valid_until IS NULL OR g.valid_until>clock_timestamp())AND EXISTS(SELECT 1 FROM dreamecho_memory.evidence_group_sources a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.group_id)=(t,p,r,i,b,g.group_id))AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.evidence_group_sources a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.group_id)=(t,p,r,i,b,g.group_id)AND NOT a.source_id=ANY(body_ids))
  UNION ALL SELECT to_jsonb(g)-'tenant_id'-'principal_id'-'region'-'instance_id'-'branch_id'FROM dreamecho_memory.branch_fork_groups g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.source_ids<@body_ids
 )q;body=body||jsonb_build_object('evidence_groups',groups_json);
 SELECT to_jsonb(x)INTO origin FROM dreamecho_memory.content_ingress_origins x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.source_id=ANY(ids);
 IF origin IS NULL THEN SELECT x.origin_row INTO origin FROM dreamecho_memory.branch_fork_ingresses x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.source_id=ANY(ids);END IF;
 SELECT coalesce(jsonb_agg(to_jsonb(x)ORDER BY x.observer_id),'[]')INTO bindings FROM dreamecho_memory.content_ingress_actor_bindings x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.source_id=ANY(ids);
 IF bindings='[]'THEN SELECT coalesce(x.actor_bindings,'[]')INTO bindings FROM dreamecho_memory.branch_fork_ingresses x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b);END IF;
 SELECT coalesce(jsonb_agg(v ORDER BY v->>'observer_id'),'[]')INTO rows_json FROM(SELECT to_jsonb(x)v FROM dreamecho_memory.character_bootstrap_bindings x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.configuration_source_id=ANY(ids)UNION ALL SELECT x.bootstrap_row FROM dreamecho_memory.branch_fork_bootstraps x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.bootstrap_row->>'configuration_source_id'=ANY(ids))q;
 body=body||jsonb_build_object('ingress',origin,'actorBindings',coalesce(bindings,'[]'),'bootstraps',rows_json);
 IF octet_length(body::text)>4194304 THEN RAISE EXCEPTION 'Fork Memory transaction byte budget exceeded' USING ERRCODE='23514';END IF;
 RETURN body;
END $$;

-- Accepted cognition is referenced at its real origin, never copied into a new
-- observed event, receipt, record body or independent evidence count.
CREATE TABLE dreamecho_memory.branch_fork_records(
 tenant_id dreamecho_identity.opaque_id NOT NULL,principal_id dreamecho_identity.opaque_id NOT NULL,region text NOT NULL,instance_id dreamecho_identity.opaque_id NOT NULL,branch_id dreamecho_identity.opaque_id NOT NULL,
 memory_id dreamecho_identity.opaque_id NOT NULL,observer_id dreamecho_identity.opaque_id NOT NULL,
 origin_branch_id dreamecho_identity.opaque_id NOT NULL,origin_scope jsonb NOT NULL,
 primary_source_id dreamecho_identity.opaque_id NOT NULL,source_ids text[]NOT NULL CHECK(cardinality(source_ids)BETWEEN 1 AND 256),
 projection_hash dreamecho_identity.digest NOT NULL,layer text NOT NULL CHECK(layer IN('L2','L3','L4','L5')),
 purpose text NOT NULL CHECK(purpose IN('story_generation','character_response')),facet text CHECK(length(facet)BETWEEN 1 AND 128),evidence_status text NOT NULL CHECK(evidence_status IN('claimed','confirmed','inferred','believed','disputed')),
 lineage jsonb NOT NULL CHECK(jsonb_typeof(lineage)='array'AND jsonb_array_length(lineage)BETWEEN 1 AND 16),
 PRIMARY KEY(tenant_id,principal_id,region,instance_id,branch_id,memory_id),
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id)REFERENCES dreamecho_world.branch_fork_commands,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,origin_branch_id,memory_id)REFERENCES dreamecho_memory.records,
 FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id,primary_source_id)REFERENCES dreamecho_memory.branch_fork_sources
);
ALTER TABLE dreamecho_memory.branch_fork_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE dreamecho_memory.branch_fork_records FORCE ROW LEVEL SECURITY;
CREATE POLICY own_fork_record ON dreamecho_memory.branch_fork_records TO dreamecho_core USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)AND dreamecho_operations.observer_matches(observer_id))WITH CHECK(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id)AND dreamecho_operations.observer_matches(observer_id));
REVOKE ALL ON dreamecho_memory.branch_fork_records FROM PUBLIC,dreamecho_runtime;
GRANT SELECT,INSERT ON dreamecho_memory.branch_fork_records TO dreamecho_core;
CREATE TRIGGER immutable_row BEFORE UPDATE OR DELETE ON dreamecho_memory.branch_fork_records FOR EACH ROW EXECUTE FUNCTION dreamecho_operations.immutable_row();

CREATE FUNCTION dreamecho_memory.branch_fork_prefix_known(t text,p text,r text,i text,b text,s text,o text,purpose_name text,cutoff bigint,at_time timestamptz)RETURNS boolean LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM dreamecho_memory.acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id,a.observer_id,a.purpose)=(t,p,r,i,b,s,o,purpose_name)AND a.event_sequence<=cutoff AND a.acquired_at<=at_time AND a.observation_id IS NOT NULL)
 OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_acquisitions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.source_id,a.observer_id,a.purpose)=(t,p,r,i,b,s,o,purpose_name))
$$;
-- Match Repository.readSource exactly at the original record scope, including
-- related permission history and expired grants. Regranting is not a reset.
CREATE FUNCTION dreamecho_memory.branch_fork_original_manifest_current(t text,p text,r text,i text,b text,manifest jsonb)RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE ref jsonb;src dreamecho_memory.sources%ROWTYPE;ids text[];permission bigint;correction bigint;suppression bigint;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RETURN false;END IF;
 IF jsonb_typeof(manifest->'sources')IS DISTINCT FROM 'array'OR jsonb_array_length(manifest->'sources')NOT BETWEEN 1 AND 256 THEN RETURN false;END IF;
 FOR ref IN SELECT value FROM jsonb_array_elements(manifest->'sources')LOOP
  SELECT x.*INTO src FROM dreamecho_memory.sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(t,p,r,i,b,ref->>'sourceId')FOR SHARE;
  IF NOT FOUND OR src.revision IS DISTINCT FROM(ref->>'sourceRevision')::bigint OR src.content_hash IS DISTINCT FROM ref->>'contentHash'OR NOT dreamecho_memory.source_readable(t,p,r,i,b,src.source_id)THEN RETURN false;END IF;
  WITH RECURSIVE ancestors(id)AS(SELECT src.source_id::text UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN ancestors a ON d.child_source_id=a.id WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(t,p,r,i,b))SELECT array_agg(id)INTO ids FROM ancestors;
  SELECT coalesce(max(x.sequence)FILTER(WHERE x.change_kind='PERMISSION'),0)+(SELECT count(*)FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.source_id=ANY(ids)AND g.valid_until<=statement_timestamp())+(SELECT count(*)FROM dreamecho_memory.disclosure_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id)=(t,p,r,i,b)AND g.source_id=ANY(ids)AND g.valid_until<=statement_timestamp()),greatest(coalesce(max(x.sequence)FILTER(WHERE x.change_kind='CORRECTION'),0),src.revision)INTO permission,correction FROM dreamecho_memory.source_changes x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.source_id=ANY(ids);
  SELECT coalesce(max(x.suppression_epoch),0)INTO suppression FROM dreamecho_memory.profile_suppressions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.active AND(x.source_id=src.source_id OR x.facet='*'OR EXISTS(SELECT 1 FROM dreamecho_memory.records m WHERE(m.tenant_id,m.principal_id,m.region,m.instance_id,m.branch_id,m.source_id)=(t,p,r,i,b,src.source_id)AND m.projection#>>'{body,fact,facet}'=x.facet AND m.projection#>>'{body,fact,purpose}'=x.purpose));
  IF ref->'governanceRevision'IS DISTINCT FROM jsonb_build_object('scopeRevision',src.revision,'sourceEpoch',correction,'deletionEpoch',src.deletion_epoch,'suppressionEpoch',suppression,'purposeControlRevision',0,'permissionRevision',permission)THEN RETURN false;END IF;
 END LOOP;RETURN true;
END $$;
-- Evaluate the real record registration and current local/ancestral controls at
-- the source scope; a child wrapper is never a substitute for these authorities.
CREATE FUNCTION dreamecho_memory.branch_fork_record_profile_current(t text,p text,r text,i text,b text,o text,layer_name text,body jsonb,primary_source text,refs text[],facet_hint text DEFAULT NULL,purpose_hint text DEFAULT NULL)RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE facet_name text;purpose_name text;view_name text;metadata record;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b)AND dreamecho_operations.observer_matches(o),false)THEN RAISE EXCEPTION 'Fork record controls require actual observer' USING ERRCODE='42501';END IF;
 IF layer_name NOT IN('L4','L5')THEN RETURN true;END IF;
 SELECT x.facet,x.purpose,x.view_kind INTO metadata FROM dreamecho_memory.learning_receipts x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.memory_id,x.observer_id,x.layer,x.disposition)=(t,p,r,i,b,body->>'memoryId',o,layer_name,'accepted')ORDER BY x.recorded_at LIMIT 1;
 facet_name=coalesce(body#>>'{fact,facet}',metadata.facet,facet_hint);purpose_name=coalesce(body#>>'{fact,purpose}',metadata.purpose,purpose_hint);view_name=CASE WHEN layer_name='L4'AND body#>>'{fact,subjectKind}'='player_persona'THEN 'STORY_PERSONA'ELSE 'CHARACTER_PERSPECTIVE'END;
 IF facet_name IS NULL OR purpose_name NOT IN('story_generation','character_response')THEN RETURN false;END IF;
 IF layer_name='L4'AND body#>>'{scope,branchId}'=b AND(body#>>'{fact,subjectKind}'NOT IN('player_persona','character_perspective')OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.profile_facts x JOIN dreamecho_memory.sources s ON(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id,s.revision)=(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id,x.source_revision)WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.memory_id,x.observer_id,x.purpose,x.fact_id,x.view_kind,x.facet,x.source_id,x.revision)=(t,p,r,i,b,body->>'memoryId',o,purpose_name,body#>>'{fact,factId}',view_name,facet_name,primary_source,(body#>>'{fact,revision}')::bigint)))THEN RETURN false;END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_memory.profile_suppressions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.purpose)=(t,p,r,i,b,purpose_name)AND x.active AND(x.observer_id IS NULL OR x.observer_id=o)AND(x.facet IN('*','all',facet_name)OR x.source_id=ANY(refs)))OR EXISTS(SELECT 1 FROM dreamecho_memory.profile_conclusion_suppressions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.observer_id,x.layer,x.view_kind,x.facet,x.purpose)=(t,p,r,i,b,o,layer_name,view_name,facet_name,purpose_name)AND x.evidence_source_id=ANY(refs))THEN RETURN false;END IF;
 RETURN NOT dreamecho_memory.branch_fork_conclusion_suppressed(t,p,r,i,b,o,layer_name,view_name,facet_name,purpose_name,refs);
END $$;
CREATE FUNCTION dreamecho_memory.export_branch_fork_records(t text,p text,r text,i text,b text,cutoff bigint,at_time timestamptz)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE result jsonb='[]';m record;refs text[];source_name text;source_kind text;known_count integer;ok boolean;leaf boolean;configuration boolean;origin_scope jsonb;candidate jsonb;purpose_name text;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RAISE EXCEPTION 'Fork cognition scope denied' USING ERRCODE='42501';END IF;
 FOR m IN SELECT x.*FROM dreamecho_memory.records x JOIN dreamecho_memory.committed_memory_provenance cp USING(tenant_id,principal_id,region,instance_id,branch_id,memory_id)WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.layer IN('L2','L3','L4','L5')AND x.subject_kind IN('STORY_PERSONA','CHARACTER')AND x.lifecycle='ACTIVE'AND x.observer_id IS NOT NULL AND x.valid_from<=clock_timestamp()AND(x.valid_until IS NULL OR x.valid_until>clock_timestamp())ORDER BY x.memory_id LOOP
  purpose_name=coalesce(m.projection#>>'{body,fact,purpose}',(SELECT g.purpose FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.observer_id)=(t,p,r,i,b,m.source_id,m.observer_id)AND g.permission='generation.use'AND g.valid_until>clock_timestamp()ORDER BY g.purpose LIMIT 1));
  IF purpose_name NOT IN('story_generation','character_response')OR NOT dreamecho_memory.source_readable(t,p,r,i,b,m.source_id)THEN CONTINUE;END IF;
  IF NOT dreamecho_memory.branch_fork_original_manifest_current(t,p,r,i,b,m.projection#>'{body,sourceManifest}')THEN CONTINUE;END IF;
  WITH RECURSIVE seed(id)AS(SELECT m.source_id::text UNION SELECT x->>'sourceId'FROM jsonb_array_elements(m.projection#>'{body,sourceManifest,sources}')x),closure(id)AS(SELECT id FROM seed UNION SELECT d.parent_source_id::text FROM dreamecho_memory.dependencies d JOIN closure x ON d.child_source_id=x.id WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id)=(t,p,r,i,b))SELECT array_agg(id ORDER BY id)INTO refs FROM closure;
  IF cardinality(refs)>256 THEN RAISE EXCEPTION 'Fork cognition closure budget exceeded' USING ERRCODE='23514';END IF;
  ok=true;known_count=0;
  FOREACH source_name IN ARRAY refs LOOP
   IF NOT dreamecho_memory.source_readable(t,p,r,i,b,source_name)THEN ok=false;EXIT;END IF;
   IF dreamecho_memory.branch_fork_prefix_known(t,p,r,i,b,source_name,m.observer_id,purpose_name,cutoff,at_time)THEN known_count=known_count+1;CONTINUE;END IF;
   SELECT NOT EXISTS(SELECT 1 FROM dreamecho_memory.dependencies d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.child_source_id)=(t,p,r,i,b,source_name))INTO leaf;
   SELECT s.source_kind INTO source_kind FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id)=(t,p,r,i,b,source_name);
   IF NOT leaf AND source_kind IN('memory','context','checkpoint')THEN CONTINUE;END IF;
   SELECT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(t,p,r,i,b,source_name))OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_ingresses x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(t,p,r,i,b,source_name))OR EXISTS(SELECT 1 FROM dreamecho_memory.character_bootstrap_bindings x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.configuration_source_id,x.observer_id)=(t,p,r,i,b,source_name,m.observer_id))OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_bootstraps x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.observer_id)=(t,p,r,i,b,m.observer_id)AND x.bootstrap_row->>'configuration_source_id'=source_name)INTO configuration;
   IF NOT configuration THEN ok=false;EXIT;END IF;
  END LOOP;
  IF NOT ok OR known_count=0 THEN CONTINUE;END IF;
  IF NOT dreamecho_memory.branch_fork_record_profile_current(t,p,r,i,b,m.observer_id,m.layer,m.projection->'body',m.source_id,refs)THEN CONTINUE;END IF;
  origin_scope=jsonb_build_object('tenantId',t,'instanceId',i,'branchId',b);
  candidate=jsonb_build_object('memory_id',m.memory_id,'observer_id',m.observer_id,'origin_branch_id',b,'origin_scope',origin_scope,'primary_source_id',m.source_id,'source_ids',to_jsonb(refs),'projection_hash','sha256:'||encode(sha256(convert_to((m.projection->'body')::text,'UTF8')),'hex'),'layer',m.layer,'purpose',purpose_name,'facet',coalesce(m.projection#>>'{body,fact,facet}',(SELECT l.facet FROM dreamecho_memory.learning_receipts l WHERE(l.tenant_id,l.principal_id,l.region,l.instance_id,l.branch_id,l.memory_id,l.observer_id,l.disposition)=(t,p,r,i,b,m.memory_id,m.observer_id,'accepted')ORDER BY l.recorded_at LIMIT 1)),'evidence_status',m.evidence_status,'lineage','[]'::jsonb);result=result||jsonb_build_array(candidate);
 END LOOP;
 FOR candidate IN SELECT to_jsonb(x)-'tenant_id'-'principal_id'-'region'-'instance_id'-'branch_id'FROM dreamecho_memory.branch_fork_records x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)ORDER BY x.memory_id LOOP
  IF EXISTS(SELECT 1 FROM jsonb_array_elements_text(candidate->'source_ids')s WHERE NOT dreamecho_memory.source_readable(t,p,r,i,b,s))THEN CONTINUE;END IF;result=result||jsonb_build_array(candidate);
 END LOOP;
 RETURN result;
END $$;

CREATE FUNCTION dreamecho_memory.read_branch_fork_records(t text,p text,r text,i text,b text,o text,purpose_name text)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE link dreamecho_memory.branch_fork_records%ROWTYPE;body jsonb;result jsonb='[]';old_b text=current_setting('dreamecho.branch_id',true);allowed boolean;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b)AND dreamecho_operations.observer_matches(o),false)THEN RAISE EXCEPTION 'Fork cognition observer denied' USING ERRCODE='42501';END IF;
 FOR link IN SELECT x.*FROM dreamecho_memory.branch_fork_records x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.observer_id,x.purpose)=(t,p,r,i,b,o,purpose_name)ORDER BY x.layer,x.memory_id LOOP
  IF EXISTS(SELECT 1 FROM unnest(link.source_ids)s WHERE NOT dreamecho_memory.source_readable(t,p,r,i,b,s))THEN CONTINUE;END IF;
  SELECT count(DISTINCT g.permission)=3 INTO allowed FROM dreamecho_memory.source_grants g JOIN dreamecho_memory.sources s ON(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.source_id,s.revision)=(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.source_revision)WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.observer_id,g.purpose)=(t,p,r,i,b,link.primary_source_id,o,purpose_name)AND g.permission IN('metadata.read','private_body.read','generation.use')AND g.valid_until>clock_timestamp();IF NOT allowed THEN CONTINUE;END IF;
  PERFORM set_config('dreamecho.branch_id',link.origin_branch_id,true);
  SELECT x.projection->'body'INTO body FROM dreamecho_memory.records x JOIN dreamecho_memory.committed_memory_provenance cp USING(tenant_id,principal_id,region,instance_id,branch_id,memory_id)WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.memory_id,x.observer_id,x.layer,x.source_id,x.evidence_status)=(t,p,r,i,link.origin_branch_id,link.memory_id,o,link.layer,link.primary_source_id,link.evidence_status)AND x.subject_kind IN('STORY_PERSONA','CHARACTER')AND x.lifecycle='ACTIVE'AND x.valid_from<=clock_timestamp()AND(x.valid_until IS NULL OR x.valid_until>clock_timestamp())AND 'sha256:'||encode(sha256(convert_to((x.projection->'body')::text,'UTF8')),'hex')=link.projection_hash AND dreamecho_memory.source_readable(t,p,r,i,link.origin_branch_id,x.source_id)AND dreamecho_memory.branch_fork_original_manifest_current(t,p,r,i,link.origin_branch_id,x.projection#>'{body,sourceManifest}')AND dreamecho_memory.branch_fork_record_profile_current(t,p,r,i,link.origin_branch_id,o,x.layer,x.projection->'body',x.source_id,link.source_ids);
  SELECT count(DISTINCT g.permission)=3 INTO allowed FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.observer_id,g.purpose)=(t,p,r,i,link.origin_branch_id,link.primary_source_id,o,purpose_name)AND g.permission IN('metadata.read','private_body.read','generation.use')AND g.valid_until>clock_timestamp();
  PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
  IF body IS NOT NULL AND NOT dreamecho_memory.branch_fork_record_profile_current(t,p,r,i,b,o,link.layer,body,link.primary_source_id,link.source_ids,link.facet,link.purpose)THEN CONTINUE;END IF;
  IF body IS NOT NULL AND allowed THEN result=result||jsonb_build_array(jsonb_build_object('memory',body,'originScope',link.origin_scope,'inheritedVia',link.lineage,'originalRecordHash',link.projection_hash,'primarySourceId',link.primary_source_id,'evidenceStatus',link.evidence_status));END IF;
 END LOOP;
 RETURN result;
END $$;
REVOKE ALL ON FUNCTION dreamecho_memory.branch_fork_record_profile_current(text,text,text,text,text,text,text,jsonb,text,text[],text,text),dreamecho_memory.branch_fork_prefix_known(text,text,text,text,text,text,text,text,bigint,timestamptz),dreamecho_memory.export_branch_fork_records(text,text,text,text,text,bigint,timestamptz),dreamecho_memory.read_branch_fork_records(text,text,text,text,text,text,text)FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.branch_fork_record_profile_current(text,text,text,text,text,text,text,jsonb,text,text[],text,text),dreamecho_memory.branch_fork_prefix_known(text,text,text,text,text,text,text,text,bigint,timestamptz),dreamecho_memory.export_branch_fork_records(text,text,text,text,text,bigint,timestamptz),dreamecho_memory.read_branch_fork_records(text,text,text,text,text,text,text)TO dreamecho_core;
REVOKE ALL ON FUNCTION dreamecho_memory.branch_fork_original_manifest_current(text,text,text,text,text,jsonb)FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.branch_fork_original_manifest_current(text,text,text,text,text,jsonb)TO dreamecho_core;

CREATE FUNCTION dreamecho_memory.mount_branch_fork(t text,p text,r text,i text,child text,parent text,cutoff bigint,at_time timestamptz,payload jsonb)RETURNS void
LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE command dreamecho_world.branch_fork_commands%ROWTYPE;expected jsonb;scope_row jsonb;edge jsonb;x jsonb;rows_json jsonb;n text;actor_scope text;prior_observer text=coalesce(current_setting('dreamecho.observer_id',true),'');old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,parent),false)THEN RAISE EXCEPTION 'Fork Memory parent scope denied' USING ERRCODE='42501';END IF;
 SELECT * INTO command FROM dreamecho_world.branch_fork_commands c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id,c.parent_branch_id,c.fork_sequence,c.snapshot_captured_at)=(t,p,r,i,child,parent,cutoff,at_time);
 IF command.branch_id IS NULL THEN RAISE EXCEPTION 'Fork Memory requires exact World command' USING ERRCODE='23514';END IF;
 expected=dreamecho_memory.export_branch_fork_all(t,p,r,i,parent,cutoff,at_time);
 IF payload IS DISTINCT FROM expected THEN RAISE EXCEPTION 'Fork Memory source payload changed or incomplete' USING ERRCODE='23514';END IF;
 edge=jsonb_build_object('fromBranchId',parent,'toBranchId',child,'forkAtEventSequence',cutoff,'snapshotHash',command.snapshot_hash,'snapshotCapturedAt',at_time);
 scope_row=jsonb_build_object('tenant_id',t,'principal_id',p,'region',r,'instance_id',i,'branch_id',child);
 PERFORM set_config('dreamecho.branch_id',child,true);
 INSERT INTO dreamecho_memory.governance_controls(tenant_id,principal_id,region,instance_id,branch_id,learning_enabled,read_ready,generation_ready,journal_digest)VALUES(t,p,r,i,child,(payload#>>'{governance,learning_enabled}')::boolean,true,true,'sha256:'||repeat('0',64));
 -- Bind every alias before inserting its bytes; the deferred FK permits this
 -- ordering while the live origin gate already applies to the body INSERT.
 FOR x IN SELECT value FROM jsonb_array_elements(payload->'links')LOOP
  PERFORM set_config('dreamecho.observer_id',coalesce(x->>'observer_id',''),true);
  INSERT INTO dreamecho_memory.branch_fork_sources SELECT * FROM jsonb_populate_record(NULL::dreamecho_memory.branch_fork_sources,x||scope_row||jsonb_build_object('parent_branch_id',parent,'lineage',(x->'lineage')||jsonb_build_array(edge)));
 END LOOP;
 FOR x IN SELECT value FROM jsonb_array_elements(payload->'sources')LOOP
  x=x||scope_row;
  -- The alias is a checkpoint of the original ingress, not a second ingress.
  IF x->>'source_kind'='content_playtest_projection'THEN x=x||jsonb_build_object('source_kind','checkpoint');END IF;
  PERFORM set_config('dreamecho.observer_id',coalesce(x->>'observer_id',''),true);
  INSERT INTO dreamecho_memory.sources SELECT * FROM jsonb_populate_record(NULL::dreamecho_memory.sources,x);
 END LOOP;
 FOREACH n IN ARRAY ARRAY['source_bodies','dependencies','source_grants','disclosure_grants']LOOP
  FOR x IN SELECT value FROM jsonb_array_elements(payload->n)LOOP
   IF n='dependencies'THEN SELECT coalesce(s->>'observer_id','')INTO actor_scope FROM jsonb_array_elements(payload->'sources')s WHERE s->>'source_id'=x->>'child_source_id';ELSE actor_scope=coalesce(x->>'observer_id','');END IF;
   PERFORM set_config('dreamecho.observer_id',actor_scope,true);
   EXECUTE format('INSERT INTO dreamecho_memory.%I SELECT * FROM jsonb_populate_record(NULL::dreamecho_memory.%I,$1)',n,n)USING x||scope_row;
  END LOOP;
 END LOOP;
 -- These records preserve original acquisitions without creating observations,
 -- acquisition rows, independent evidence counts, events or committed turns.
 FOR x IN SELECT value FROM jsonb_array_elements(payload->'inheritedAcquisitions')LOOP
  PERFORM set_config('dreamecho.observer_id',x->>'observer_id',true);
  INSERT INTO dreamecho_memory.branch_fork_acquisitions SELECT * FROM jsonb_populate_record(NULL::dreamecho_memory.branch_fork_acquisitions,x||scope_row||jsonb_build_object('lineage',(x->'lineage')||jsonb_build_array(edge)));
 END LOOP;
 IF payload->'ingress'<>'null'::jsonb THEN
  PERFORM set_config('dreamecho.observer_id','',true);
  INSERT INTO dreamecho_memory.branch_fork_ingresses(tenant_id,principal_id,region,instance_id,branch_id,source_id,origin_row,actor_bindings)VALUES(t,p,r,i,child,payload#>>'{ingress,source_id}',payload->'ingress',payload->'actorBindings');
 END IF;
 FOR x IN SELECT value FROM jsonb_array_elements(payload->'bootstraps')LOOP
  PERFORM set_config('dreamecho.observer_id',x->>'observer_id',true);
  INSERT INTO dreamecho_memory.branch_fork_bootstraps(tenant_id,principal_id,region,instance_id,branch_id,observer_id,bootstrap_row)VALUES(t,p,r,i,child,x->>'observer_id',x);
 END LOOP;
 FOR x IN SELECT value FROM jsonb_array_elements(payload->'evidence_groups')LOOP
  PERFORM set_config('dreamecho.observer_id',coalesce(x->>'observer_id',''),true);
  INSERT INTO dreamecho_memory.branch_fork_groups(tenant_id,principal_id,region,instance_id,branch_id,group_id,origin_scope,origin_branch_id,components_hash,source_ids,observer_id,public,purpose)VALUES(t,p,r,i,child,x->>'group_id',x->'origin_scope',x->>'origin_branch_id',x->>'components_hash',ARRAY(SELECT jsonb_array_elements_text(x->'source_ids')),x->>'observer_id',(x->>'public')::boolean,x->>'purpose');
 END LOOP;
 FOR x IN SELECT value FROM jsonb_array_elements(payload->'records')LOOP
  PERFORM set_config('dreamecho.observer_id',x->>'observer_id',true);
  INSERT INTO dreamecho_memory.branch_fork_records SELECT *FROM jsonb_populate_record(NULL::dreamecho_memory.branch_fork_records,x||scope_row||jsonb_build_object('lineage',(x->'lineage')||jsonb_build_array(edge)));
 END LOOP;
 PERFORM set_config('dreamecho.observer_id',prior_observer,true);
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
END $$;

CREATE FUNCTION dreamecho_memory.branch_fork_scene_current(t text,p text,r text,i text,b text,s text,scene text,rev bigint,actors text[])RETURNS boolean
LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)
 AND EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_ingresses f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.source_id)=(t,p,r,i,b,s))
 AND dreamecho_memory.branch_fork_copy_current(t,p,r,i,b,s)
 AND EXISTS(SELECT 1 FROM dreamecho_world.branches w JOIN dreamecho_world.runtime_scenes x USING(tenant_id,principal_id,region,instance_id,branch_id)JOIN dreamecho_world.story_scene_catalog c USING(tenant_id,principal_id,region,instance_id,branch_id,scene_id)WHERE(w.tenant_id,w.principal_id,w.region,w.instance_id,w.branch_id,w.revision,x.scene_id)=(t,p,r,i,b,rev,scene)AND (SELECT array_agg(z ORDER BY z COLLATE "C")FROM unnest(c.character_ids)z)=(SELECT array_agg(z ORDER BY z COLLATE "C")FROM unnest(actors)z)AND(SELECT array_agg(q.character_id::text ORDER BY q.character_id COLLATE "C")FROM dreamecho_world.runtime_characters q WHERE(q.tenant_id,q.principal_id,q.region,q.instance_id,q.branch_id)=(t,p,r,i,b)AND q.present)=(SELECT array_agg(z ORDER BY z COLLATE "C")FROM unnest(actors)z))
$$;
CREATE FUNCTION dreamecho_memory.branch_fork_ingress_actor(t text,p text,r text,i text,b text,s text,o text)RETURNS boolean
LANGUAGE sql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)
 AND EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_ingresses f CROSS JOIN LATERAL jsonb_array_elements(f.actor_bindings)a WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id,f.source_id)=(t,p,r,i,b,s)AND a->>'observer_id'=o)
 AND dreamecho_memory.branch_fork_copy_current(t,p,r,i,b,s)
$$;

-- Physical clearing of THIS exact alias is synchronous with parent erasure.
-- The original scoped erase function retains its same ownership checks. This
-- trigger cannot choose arbitrary scopes or sources, or erase a sibling source.
CREATE FUNCTION dreamecho_memory.erase_branch_fork_aliases()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE child record;old_b text=current_setting('dreamecho.branch_id',true);count_rows integer=0;
BEGIN
 IF NEW.lifecycle<>'ERASED'OR OLD.lifecycle='ERASED'THEN RETURN NEW;END IF;
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id),false)THEN RAISE EXCEPTION 'Alias erasure parent scope denied' USING ERRCODE='42501';END IF;
 FOR child IN SELECT x.branch_id,x.source_id FROM dreamecho_memory.branch_fork_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.parent_branch_id,x.source_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id)ORDER BY x.branch_id LOOP
  count_rows=count_rows+1;IF count_rows>128 THEN RAISE EXCEPTION 'Alias erasure fanout budget exceeded' USING ERRCODE='23514';END IF;
  PERFORM set_config('dreamecho.branch_id',child.branch_id,true);
  PERFORM dreamecho_memory.erase_source(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,child.branch_id,child.source_id);
 END LOOP;
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);RETURN NEW;
END $$;
CREATE TRIGGER erase_branch_fork_aliases AFTER UPDATE OF lifecycle ON dreamecho_memory.sources FOR EACH ROW EXECUTE FUNCTION dreamecho_memory.erase_branch_fork_aliases();
-- Fork-enabled instances use one transaction mutex BEFORE governance/branch/
-- source locks. A parent revoke/erase and child compile cannot invert that order.
CREATE FUNCTION dreamecho_memory.lock_branch_fork_instance(t text,p text,r text,i text,b text)RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RAISE EXCEPTION 'Fork instance mutex scope denied' USING ERRCODE='42501';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id)=(t,p,r,i))THEN PERFORM pg_advisory_xact_lock(hashtextextended(t||':'||p||':'||r||':'||i||':branch_fork_memory',0));END IF;
END $$;

-- Called only from the public Core fork command after its authority/Content
-- admission. Narrow one actor at a time; never widen an already actor-scoped
-- transaction or copy its behavior/candidate/context bytes into a child.
CREATE FUNCTION dreamecho_memory.export_branch_fork_all(t text,p text,r text,i text,b text,cutoff bigint,at_time timestamptz)RETURNS jsonb LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE result jsonb;part jsonb;actor text;key_name text;values_json jsonb;prior text=coalesce(current_setting('dreamecho.observer_id',true),'');
BEGIN
 IF prior<>''THEN RAISE EXCEPTION 'Actor-scoped fork cannot widen to another actor' USING ERRCODE='42501';END IF;
 result=dreamecho_memory.export_branch_fork(t,p,r,i,b,cutoff,at_time);
 FOR actor IN SELECT x->>'character_id'FROM dreamecho_world.branch_fork_snapshots s CROSS JOIN LATERAL jsonb_array_elements(s.runtime_state->'runtime_characters')x WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.event_sequence,s.captured_at)=(t,p,r,i,b,cutoff,at_time)ORDER BY x->>'character_id'LOOP
  PERFORM set_config('dreamecho.observer_id',actor,true);
  part=dreamecho_memory.export_branch_fork(t,p,r,i,b,cutoff,at_time);
  FOREACH key_name IN ARRAY ARRAY['sources','inheritedAcquisitions','source_bodies','source_grants','disclosure_grants','dependencies','evidence_groups','bootstraps','records']LOOP
   SELECT coalesce(jsonb_agg(v ORDER BY v::text),'[]')INTO values_json FROM(SELECT DISTINCT value v FROM jsonb_array_elements(coalesce(result->key_name,'[]')||coalesce(part->key_name,'[]')))q;
   result=jsonb_set(result,ARRAY[key_name],values_json,true);
  END LOOP;
  SELECT coalesce(jsonb_agg(v ORDER BY v->>'source_id'),'[]')INTO values_json FROM(
   SELECT base||jsonb_build_object('parent_certificates',jsonb_object_agg(cert.key,cert.value))v FROM(SELECT value-'parent_certificates'base,value->'parent_certificates'certificates FROM jsonb_array_elements(coalesce(result->'links','[]')||coalesce(part->'links','[]')))q CROSS JOIN LATERAL jsonb_each(q.certificates)cert GROUP BY base
  )merged;result=jsonb_set(result,ARRAY['links'],values_json,true);
 END LOOP;
 PERFORM set_config('dreamecho.observer_id',prior,true);
 IF jsonb_array_length(result->'sources')>256 OR octet_length(result::text)>4194304 THEN RAISE EXCEPTION 'Complete actor fork budget exceeded' USING ERRCODE='23514';END IF;
 RETURN result;
END $$;
CREATE FUNCTION dreamecho_memory.branch_fork_write_order()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 PERFORM dreamecho_memory.lock_branch_fork_instance(current_setting('dreamecho.tenant_id',true),current_setting('dreamecho.principal_id',true),current_setting('dreamecho.region',true),current_setting('dreamecho.instance_id',true),current_setting('dreamecho.branch_id',true));RETURN NULL;
END $$;
DO $fork_order$DECLARE n text;BEGIN
 FOREACH n IN ARRAY ARRAY['sources','source_bodies','source_grants','disclosure_grants','acquisitions','records','profile_facts','evidence_groups','evidence_group_sources','dependencies','source_changes','projection_clocks','lineage_plans','governance_controls','profile_suppressions']LOOP
  EXECUTE format('CREATE TRIGGER branch_fork_write_order BEFORE INSERT OR UPDATE OR DELETE ON dreamecho_memory.%I FOR EACH STATEMENT EXECUTE FUNCTION dreamecho_memory.branch_fork_write_order()',n);
 END LOOP;
END $fork_order$;

-- The caller already owns the instance mutex and a child source metadata lock.
-- Recheck and retain the original governing gate and source metadata through the
-- transaction. No general cross-branch source/body read permission is granted.
CREATE OR REPLACE FUNCTION dreamecho_memory.branch_fork_copy_current(t text,p text,r text,i text,b text,id text)RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE link dreamecho_memory.branch_fork_sources%ROWTYPE;cert text;old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RETURN false;END IF;
 SELECT * INTO link FROM dreamecho_memory.branch_fork_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(t,p,r,i,b,id);IF NOT FOUND THEN RETURN true;END IF;
 PERFORM set_config('dreamecho.branch_id',link.parent_branch_id,true);
 PERFORM 1 FROM dreamecho_memory.governance_controls x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,link.parent_branch_id)AND x.read_ready FOR SHARE;
 IF NOT FOUND THEN PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);RETURN false;END IF;
 PERFORM 1 FROM dreamecho_memory.sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(t,p,r,i,link.parent_branch_id,id)FOR SHARE;
 cert=dreamecho_memory.branch_fork_certificate(t,p,r,i,link.parent_branch_id,id);
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);RETURN cert IS NOT NULL AND cert=link.parent_certificates->>coalesce(current_setting('dreamecho.observer_id',true),'');
END $$;

CREATE FUNCTION dreamecho_memory.read_branch_fork_configuration(t text,p text,r text,i text,b text,s text,o text)RETURNS text LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE link dreamecho_memory.branch_fork_sources%ROWTYPE;root_branch text;body text;old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b)AND dreamecho_operations.observer_matches(o),false)OR NOT dreamecho_memory.branch_fork_copy_current(t,p,r,i,b,s)THEN RAISE EXCEPTION 'Original behavior source denied' USING ERRCODE='42501';END IF;
 SELECT *INTO link FROM dreamecho_memory.branch_fork_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(t,p,r,i,b,s);root_branch=link.origin_scope->>'branchId';
 IF root_branch IS NULL OR NOT EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_bootstraps x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.observer_id)=(t,p,r,i,b,o)AND x.bootstrap_row->>'configuration_source_id'=s)THEN RAISE EXCEPTION 'Exact original behavior binding required' USING ERRCODE='42501';END IF;
 PERFORM set_config('dreamecho.branch_id',root_branch,true);
 SELECT bytes.body INTO body FROM dreamecho_memory.character_bootstrap_bindings binding JOIN dreamecho_memory.sources src ON(src.tenant_id,src.principal_id,src.region,src.instance_id,src.branch_id,src.source_id)=(binding.tenant_id,binding.principal_id,binding.region,binding.instance_id,binding.branch_id,binding.configuration_source_id)JOIN dreamecho_memory.source_bodies bytes ON(bytes.tenant_id,bytes.principal_id,bytes.region,bytes.instance_id,bytes.branch_id,bytes.source_id,bytes.source_revision)=(src.tenant_id,src.principal_id,src.region,src.instance_id,src.branch_id,src.source_id,src.revision)WHERE(binding.tenant_id,binding.principal_id,binding.region,binding.instance_id,binding.branch_id,binding.configuration_source_id,binding.observer_id)=(t,p,r,i,root_branch,s,o)AND binding.expires_at>clock_timestamp()AND src.source_kind='profile'AND src.observer_id=o AND dreamecho_memory.source_readable(t,p,r,i,root_branch,s)AND 3=(SELECT count(DISTINCT g.permission)FROM dreamecho_memory.source_grants g WHERE(g.tenant_id,g.principal_id,g.region,g.instance_id,g.branch_id,g.source_id,g.observer_id,g.purpose)=(t,p,r,i,root_branch,s,o,'character_response')AND g.permission IN('metadata.read','generation.use','private_body.read')AND g.valid_until>clock_timestamp());
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);IF body IS NULL THEN RAISE EXCEPTION 'Original behavior is unavailable' USING ERRCODE='42501';END IF;RETURN body;
END $$;

CREATE FUNCTION dreamecho_memory.read_branch_fork_groups(t text,p text,r text,i text,b text,purpose_name text,projection text,o text)RETURNS SETOF dreamecho_memory.evidence_groups LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE link dreamecho_memory.branch_fork_groups%ROWTYPE;g dreamecho_memory.evidence_groups%ROWTYPE;old_b text=current_setting('dreamecho.branch_id',true);n integer=0;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)OR purpose_name NOT IN('story_generation','character_response')OR projection NOT IN('public','private')OR(projection='private'AND NOT coalesce(dreamecho_operations.observer_matches(o),false))THEN RAISE EXCEPTION 'Inherited evidence audience denied' USING ERRCODE='42501';END IF;
 FOR link IN SELECT x.*FROM dreamecho_memory.branch_fork_groups x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)ORDER BY x.group_id LOOP
  IF EXISTS(SELECT 1 FROM unnest(link.source_ids)s WHERE NOT dreamecho_memory.source_readable(t,p,r,i,b,s))THEN CONTINUE;END IF;
  PERFORM set_config('dreamecho.branch_id',link.origin_branch_id,true);
  SELECT *INTO g FROM dreamecho_memory.evidence_groups x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.group_id,x.purpose)=(t,p,r,i,link.origin_branch_id,link.group_id,purpose_name)AND x.valid_from<=clock_timestamp()AND(x.valid_until IS NULL OR x.valid_until>clock_timestamp())AND(x.public OR(projection='private'AND x.observer_id=o))AND 'sha256:'||encode(sha256(convert_to(x.components::text,'UTF8')),'hex')=link.components_hash;
  PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
  IF g.group_id IS NOT NULL THEN n=n+1;IF n>128 THEN RAISE EXCEPTION 'Inherited group budget exceeded' USING ERRCODE='23514';END IF;RETURN NEXT g;END IF;
 END LOOP;
END $$;
-- Private behavior remains classified as behavior on the child. It cannot be
-- selected by source-control as if it were a new acquired story statement.
CREATE OR REPLACE FUNCTION dreamecho_memory.is_character_bootstrap_source(t text,p text,r text,i text,b text,s text)RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT coalesce(dreamecho_operations.context_matches($1,$2,$3)AND dreamecho_operations.object_matches($4,$5),false)
 AND(EXISTS(SELECT 1 FROM dreamecho_memory.character_bootstrap_bindings x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.configuration_source_id)=($1,$2,$3,$4,$5,$6))OR EXISTS(SELECT 1 FROM dreamecho_memory.branch_fork_bootstraps x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=($1,$2,$3,$4,$5)AND x.bootstrap_row->>'configuration_source_id'=$6))
$$;

-- No body and no suppression copy. Source IDs are translated through the real
-- immutable alias path, and every parent check retains the same actor identity.
CREATE FUNCTION dreamecho_memory.branch_fork_conclusion_suppressed(t text,p text,r text,i text,b text,o text,layer_name text,view_name text,facet_name text,purpose_name text,source_ids text[])RETURNS boolean LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE source_name text;current_branch text;link dreamecho_memory.branch_fork_sources%ROWTYPE;hit boolean;steps integer;old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b)AND dreamecho_operations.observer_matches(o),false)THEN RAISE EXCEPTION 'Inherited conclusion observer denied' USING ERRCODE='42501';END IF;
 IF cardinality(source_ids)>256 OR layer_name NOT IN('L4','L5')OR view_name NOT IN('STORY_PERSONA','CHARACTER_PERSPECTIVE')THEN RAISE EXCEPTION 'Inherited conclusion input invalid' USING ERRCODE='23514';END IF;
 IF to_regclass('dreamecho_memory.profile_conclusion_suppressions')IS NULL THEN RETURN false;END IF;
 FOR source_name IN SELECT DISTINCT x FROM unnest(source_ids)x ORDER BY x LOOP
  current_branch=b;steps=0;
  LOOP
   SELECT *INTO link FROM dreamecho_memory.branch_fork_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.source_id)=(t,p,r,i,current_branch,source_name);EXIT WHEN NOT FOUND;
   IF NOT dreamecho_memory.branch_fork_copy_current(t,p,r,i,current_branch,source_name)THEN RAISE EXCEPTION 'Inherited evidence authority is unavailable' USING ERRCODE='42501';END IF;
   steps=steps+1;IF steps>16 THEN RAISE EXCEPTION 'Inherited conclusion lineage limit' USING ERRCODE='23514';END IF;
   current_branch=link.parent_branch_id;PERFORM set_config('dreamecho.branch_id',current_branch,true);
   IF NOT dreamecho_memory.source_readable(t,p,r,i,current_branch,source_name)THEN RAISE EXCEPTION 'Inherited parent evidence is unavailable' USING ERRCODE='42501';END IF;
   EXECUTE 'SELECT EXISTS(SELECT 1 FROM dreamecho_memory.profile_conclusion_suppressions x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.observer_id,x.layer,x.view_kind,x.facet,x.purpose,x.evidence_source_id)=($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11))'INTO hit USING t,p,r,i,current_branch,o,layer_name,view_name,facet_name,purpose_name,source_name;
   IF hit THEN PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);RETURN true;END IF;
  END LOOP;
  PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
 END LOOP;
 RETURN false;
END $$;

-- Exact owned-scope topology metadata only. Existing owner_erasure policies
-- continue to require the SAME observer for source/body writes; no broad body
-- read/delete grant or cross-observer erase authority is introduced here.
CREATE POLICY fork_erasure_topology ON dreamecho_memory.dependencies FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE POLICY fork_erasure_planned_topology ON dreamecho_memory.lineage_plans FOR SELECT TO dreamecho_migration_owner USING(dreamecho_operations.context_matches(tenant_id,principal_id,region)AND dreamecho_operations.object_matches(instance_id,branch_id));
CREATE OR REPLACE FUNCTION dreamecho_memory.erase_branch_fork_aliases()RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
DECLARE child record;source_name text;closure text[];available integer;already_erased integer;total integer=coalesce(nullif(current_setting('dreamecho.fork_erasure_count',true),''),'0')::integer;old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 IF NEW.lifecycle<>'ERASED'OR OLD.lifecycle='ERASED'THEN RETURN NEW;END IF;
 IF NOT coalesce(dreamecho_operations.context_matches(NEW.tenant_id,NEW.principal_id,NEW.region)AND dreamecho_operations.object_matches(NEW.instance_id,NEW.branch_id),false)THEN RAISE EXCEPTION 'Alias erasure parent scope denied' USING ERRCODE='42501';END IF;
 FOR child IN SELECT x.branch_id,x.source_id FROM dreamecho_memory.branch_fork_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.parent_branch_id,x.source_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,NEW.source_id)ORDER BY x.branch_id,x.source_id LOOP
  PERFORM set_config('dreamecho.branch_id',child.branch_id,true);
  WITH RECURSIVE descendants(id)AS(SELECT child.source_id::text UNION SELECT e.child_id FROM dreamecho_memory.lineage_graph(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,child.branch_id)e JOIN descendants d ON e.parent_id=d.id)SELECT array_agg(id ORDER BY id)INTO closure FROM descendants;
  IF cardinality(closure)>256 THEN RAISE EXCEPTION 'Complete fork erasure closure budget exceeded' USING ERRCODE='23514';END IF;
  SELECT count(*),count(*)FILTER(WHERE s.lifecycle='ERASED')INTO available,already_erased FROM dreamecho_memory.sources s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,child.branch_id)AND s.source_id=ANY(closure);
  IF available<>cardinality(closure)THEN RAISE EXCEPTION 'Fork erase requires the complete accessible materialized closure; hidden/missing/reserved nodes cannot be ignored' USING ERRCODE='42501';END IF;
  total=coalesce(nullif(current_setting('dreamecho.fork_erasure_count',true),''),'0')::integer+available-already_erased;
  IF total>256 THEN RAISE EXCEPTION 'Complete cross-branch erase budget exceeded' USING ERRCODE='23514';END IF;
  PERFORM set_config('dreamecho.fork_erasure_count',total::text,true);
  FOREACH source_name IN ARRAY closure LOOP PERFORM dreamecho_memory.erase_source(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,child.branch_id,source_name);END LOOP;
 END LOOP;
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION dreamecho_memory.erase_branch_fork_aliases()FROM PUBLIC,dreamecho_runtime,dreamecho_core;

CREATE FUNCTION dreamecho_memory.player_memory_sources_view_lease_local_v1(t text,p text,r text,i text,b text,source_ids text[])
RETURNS TABLE(issued_at timestamptz,expires_at timestamptz) LANGUAGE plpgsql VOLATILE SET search_path=pg_catalog AS $$
DECLARE started timestamptz:=clock_timestamp();ids text[];frontier text[];next_ids text[];edges jsonb;edge_count integer;depth integer:=0;expiry timestamptz;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r) AND dreamecho_operations.object_matches(i,b),false)
 OR cardinality(source_ids) NOT BETWEEN 1 AND 256 OR array_ndims(source_ids) IS DISTINCT FROM 1
 OR EXISTS(SELECT 1 FROM unnest(source_ids)s WHERE s IS NULL OR s !~ '^de_source_[0-9a-hjkmnp-tv-z]{26}$')
 OR (SELECT count(DISTINCT s) FROM unnest(source_ids)s) IS DISTINCT FROM cardinality(source_ids)::bigint THEN RETURN;END IF;
 ids=source_ids;frontier=source_ids;
 SELECT coalesce(jsonb_agg(jsonb_build_object('parent_id',g.parent_id,'child_id',g.child_id)),'[]'::jsonb),count(*) INTO edges,edge_count FROM (SELECT * FROM dreamecho_memory.lineage_graph(t,p,r,i,b) LIMIT 16385)g;
 IF edge_count>16384 THEN RETURN;END IF;
 LOOP
  SELECT array_agg(DISTINCT e.parent_id) INTO next_ids FROM jsonb_to_recordset(edges)e(parent_id text,child_id text) WHERE e.child_id=ANY(frontier) AND NOT e.parent_id=ANY(ids);
  EXIT WHEN next_ids IS NULL;
  depth=depth+1;IF depth>64 OR cardinality(ids)+cardinality(next_ids)>4096 THEN RETURN;END IF;
  ids=ids||next_ids;frontier=next_ids;
 END LOOP;
 -- Depth is checked independently of shortest-path BFS: a shortcut must not
 -- conceal a path deeper than 64, and a cycle never obtains a display lease.
 IF EXISTS(WITH RECURSIVE walk(id,n) AS(SELECT s,0 FROM unnest(source_ids)s UNION SELECT e.parent_id,w.n+1 FROM walk w JOIN jsonb_to_recordset(edges)e(parent_id text,child_id text) ON e.child_id=w.id WHERE w.n<65) SELECT 1 FROM walk WHERE n=65) THEN RETURN;END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_memory.governance_controls g WHERE g.tenant_id=t AND g.principal_id=p AND g.region=r AND g.instance_id=i AND g.branch_id=b AND g.read_ready)
 OR EXISTS(SELECT 1 FROM unnest(ids)a WHERE NOT EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=t AND s.principal_id=p AND s.region=r AND s.instance_id=i AND s.branch_id=b AND s.source_id=a AND s.lifecycle='ACTIVE') OR dreamecho_memory.playtest_source_retired(t,p,r,i,b,a)) THEN RETURN;END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_memory.sources s WHERE s.tenant_id=t AND s.principal_id=p AND s.region=r AND s.instance_id=i AND s.branch_id=b AND s.source_id=ANY(ids) AND s.source_kind='content_playtest_projection' AND NOT EXISTS(SELECT 1 FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=t AND o.principal_id=p AND o.region=r AND o.instance_id=i AND o.branch_id=b AND o.source_id=s.source_id AND o.source_revision=s.revision AND o.projection_hash=s.content_hash AND o.expires_at>clock_timestamp() AND dreamecho_content.private_playtest_active(t,o.grant_author_principal_id,r,o.grant_id,p))) THEN RETURN;END IF;
 SELECT least(started+interval '30 seconds',
  (SELECT min(o.expires_at) FROM dreamecho_memory.content_ingress_origins o WHERE o.tenant_id=t AND o.principal_id=p AND o.region=r AND o.instance_id=i AND o.branch_id=b AND o.source_id=ANY(ids)),
  (SELECT min(g.valid_until) FROM dreamecho_memory.source_grants g WHERE g.tenant_id=t AND g.principal_id=p AND g.region=r AND g.instance_id=i AND g.branch_id=b AND g.source_id=ANY(ids) AND g.valid_until>started AND dreamecho_operations.observer_matches(g.observer_id)),
  (SELECT min(g.valid_until) FROM dreamecho_memory.disclosure_grants g WHERE g.tenant_id=t AND g.principal_id=p AND g.region=r AND g.instance_id=i AND g.branch_id=b AND g.source_id=ANY(ids) AND g.valid_until>started AND dreamecho_operations.observer_matches(g.observer_id))) INTO expiry;
 IF expiry<=clock_timestamp() THEN RETURN;END IF;
 RETURN QUERY SELECT started,expiry;
END $$;
-- The complete original 0053 local traversal is cloned immediately before this
-- wrapper. Its original identity/budget/RLS checks remain the local prerequisite.
CREATE OR REPLACE FUNCTION dreamecho_memory.player_memory_sources_view_lease(t text,p text,r text,i text,b text,source_ids text[])
RETURNS TABLE(issued_at timestamptz,expires_at timestamptz)LANGUAGE plpgsql VOLATILE SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE started timestamptz=clock_timestamp();expiry timestamptz;parent_expiry timestamptz;scope_group record;ids text[];old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 PERFORM dreamecho_memory.lock_branch_fork_instance(t,p,r,i,b);
 SELECT l.expires_at INTO expiry FROM dreamecho_memory.player_memory_sources_view_lease_local_v1(t,p,r,i,b,source_ids)l;
 IF expiry IS NULL THEN RETURN;END IF;
 IF EXISTS(SELECT 1 FROM unnest(source_ids)s WHERE NOT dreamecho_memory.source_readable(t,p,r,i,b,s))THEN RETURN;END IF;
 WITH RECURSIVE ancestors(id)AS(SELECT unnest(source_ids)UNION SELECT e.parent_id FROM dreamecho_memory.lineage_graph(t,p,r,i,b)e JOIN ancestors a ON e.child_id=a.id)SELECT array_agg(id ORDER BY id)INTO ids FROM ancestors;
 -- Stable actual source-scope ordering, with one bounded union lease per parent
 -- scope rather than extending the expiry for each individual source/roundtrip.
 FOR scope_group IN SELECT x.parent_branch_id,array_agg(x.source_id::text ORDER BY x.source_id)AS sources FROM dreamecho_memory.branch_fork_sources x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)AND x.source_id=ANY(ids)GROUP BY x.parent_branch_id ORDER BY x.parent_branch_id LOOP
  PERFORM set_config('dreamecho.branch_id',scope_group.parent_branch_id,true);
  SELECT l.expires_at INTO parent_expiry FROM dreamecho_memory.player_memory_sources_view_lease(t,p,r,i,scope_group.parent_branch_id,scope_group.sources)l;
  PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);
  IF parent_expiry IS NULL THEN RETURN;END IF;expiry=least(expiry,parent_expiry);
 END LOOP;
 expiry=least(expiry,started+interval '30 seconds');
 IF expiry<=clock_timestamp()THEN RETURN;END IF;
 RETURN QUERY SELECT started,expiry;
END $$;
REVOKE ALL ON FUNCTION dreamecho_memory.player_memory_sources_view_lease_local_v1(text,text,text,text,text,text[])FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.player_memory_sources_view_lease_local_v1(text,text,text,text,text,text[])TO dreamecho_core;

CREATE FUNCTION dreamecho_world.branch_fork_accepted_turn_count(t text,p text,r text,i text,b text)RETURNS bigint LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE branch_name text;total bigint=0;n bigint;old_b text=current_setting('dreamecho.branch_id',true);
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r)AND dreamecho_operations.object_matches(i,b),false)THEN RAISE EXCEPTION 'Fork turn budget scope denied' USING ERRCODE='42501';END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id)=(t,p,r,i))THEN SELECT count(*)INTO total FROM dreamecho_interaction.turns x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b);RETURN total;END IF;
 PERFORM dreamecho_memory.lock_branch_fork_instance(t,p,r,i,b);
 FOR branch_name IN SELECT x.branch_id FROM dreamecho_world.instance_catalog x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id)=(t,p,r,i)UNION SELECT x.branch_id FROM dreamecho_world.branch_fork_commands x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id)=(t,p,r,i)ORDER BY branch_id LOOP
  PERFORM set_config('dreamecho.branch_id',branch_name,true);
  SELECT count(*)INTO n FROM dreamecho_interaction.turns x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,branch_name);total=total+n;
 END LOOP;
 PERFORM set_config('dreamecho.branch_id',coalesce(old_b,''),true);RETURN total;
END $$;
CREATE FUNCTION dreamecho_world.guard_branch_fork_turn_budget()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE entry dreamecho_world.instance_entry_bindings%ROWTYPE;
BEGIN
 IF NOT EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id))THEN RETURN NEW;END IF;
 WITH RECURSIVE path(branch_id,level)AS(SELECT NEW.branch_id::text,0 UNION ALL SELECT f.parent_branch_id::text,x.level+1 FROM dreamecho_world.branch_fork_commands f JOIN path x ON f.branch_id=x.branch_id WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id)AND x.level<16)
 SELECT e.*INTO entry FROM dreamecho_world.instance_entry_bindings e JOIN path x ON e.branch_id=x.branch_id WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id)ORDER BY x.level LIMIT 1;
 IF entry.entry_kind IS DISTINCT FROM 'private_playtest'THEN RETURN NEW;END IF;
 IF NOT dreamecho_content.private_playtest_active(NEW.tenant_id,entry.grant_author_principal_id,NEW.region,entry.grant_id,NEW.principal_id)THEN RAISE EXCEPTION 'Original fork entry grant unavailable' USING ERRCODE='23514',CONSTRAINT='private_playtest_turn_unavailable';END IF;
 IF dreamecho_world.branch_fork_accepted_turn_count(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id)>=16 THEN RAISE EXCEPTION 'Original private-world turn budget exhausted' USING ERRCODE='23514',CONSTRAINT='private_playtest_turn_limit';END IF;RETURN NEW;
END $$;
CREATE TRIGGER branch_fork_turn_order BEFORE INSERT ON dreamecho_interaction.turns FOR EACH STATEMENT EXECUTE FUNCTION dreamecho_memory.branch_fork_write_order();
CREATE TRIGGER branch_fork_turn_budget BEFORE INSERT ON dreamecho_interaction.turns FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_branch_fork_turn_budget();
REVOKE ALL ON FUNCTION dreamecho_world.branch_fork_accepted_turn_count(text,text,text,text,text),dreamecho_world.guard_branch_fork_turn_budget()FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_world.branch_fork_accepted_turn_count(text,text,text,text,text)TO dreamecho_core;

-- An entry may now be either the original immutable adoption or an exact fork
-- command. The immutable root creation/catalog/grant constraints are untouched.
DO $fork_fks$DECLARE c record;BEGIN
 FOR c IN SELECT x.conrelid::regclass AS rel,x.conname FROM pg_constraint x WHERE x.contype='f'AND(
  (x.conrelid='dreamecho_world.branch_locators'::regclass AND x.confrelid='dreamecho_world.instance_catalog'::regclass)
  OR(x.conrelid IN('dreamecho_world.private_playtest_choice_bindings'::regclass,'dreamecho_world.public_scene_catalog'::regclass,'dreamecho_world.story_scene_catalog'::regclass)AND x.confrelid='dreamecho_world.instance_entry_bindings'::regclass))LOOP
  EXECUTE format('ALTER TABLE %s DROP CONSTRAINT %I',c.rel,c.conname);
  EXECUTE format('ALTER TABLE %s ADD CONSTRAINT %I FOREIGN KEY(tenant_id,principal_id,region,instance_id,branch_id)REFERENCES dreamecho_world.branches(tenant_id,principal_id,region,instance_id,branch_id)DEFERRABLE INITIALLY DEFERRED',c.rel,c.conname);
 END LOOP;
END $fork_fks$;

CREATE FUNCTION dreamecho_world.guard_branch_fork_fact(row_data jsonb,table_name text,operation text,old_data jsonb)RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE f dreamecho_world.branch_fork_commands%ROWTYPE;snap jsonb;expected jsonb;found_exact boolean;creation_xid xid;
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(row_data->>'tenant_id',row_data->>'principal_id',row_data->>'region')AND dreamecho_operations.object_matches(row_data->>'instance_id',row_data->>'branch_id'),false)THEN RAISE EXCEPTION 'Actual fork fact scope required' USING ERRCODE='42501';END IF;
 SELECT x.* INTO f FROM dreamecho_world.branch_fork_commands x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(row_data->>'tenant_id',row_data->>'principal_id',row_data->>'region',row_data->>'instance_id',row_data->>'branch_id');
 SELECT x.xmin INTO creation_xid FROM dreamecho_world.branch_fork_commands x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(row_data->>'tenant_id',row_data->>'principal_id',row_data->>'region',row_data->>'instance_id',row_data->>'branch_id');
 IF f.branch_id IS NULL THEN RAISE EXCEPTION 'Real fork command required' USING ERRCODE='23514';END IF;
 IF operation='DELETE'THEN RAISE EXCEPTION 'Fork runtime facts cannot be removed' USING ERRCODE='23514';END IF;
 IF operation='INSERT'AND creation_xid=pg_current_xact_id()::text::xid THEN
  SELECT s.runtime_state->table_name INTO snap FROM dreamecho_world.branch_fork_snapshots s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.event_sequence,s.state_hash)=(f.tenant_id,f.principal_id,f.region,f.instance_id,f.parent_branch_id,f.fork_sequence,f.snapshot_hash);
  IF snap IS NULL THEN RAISE EXCEPTION 'No event/action may be fabricated by a fork' USING ERRCODE='23514';END IF;
  found_exact=false;
  FOR expected IN SELECT value FROM jsonb_array_elements(snap)LOOP
   expected=expected||jsonb_build_object('branch_id',f.branch_id);
   IF table_name='runtime_relationship_metrics'THEN expected=expected||jsonb_build_object('inherited_revision',expected->'revision','inherited_rule_event_branch_id',CASE WHEN expected->>'rule_event_id'IS NOT NULL THEN f.parent_branch_id ELSE expected->>'inherited_rule_event_branch_id'END,'inherited_rule_event_id',coalesce(expected->>'rule_event_id',expected->>'inherited_rule_event_id'),'rule_event_id',null);END IF;
   IF row_data=expected THEN found_exact=true;EXIT;END IF;
  END LOOP;
  IF NOT found_exact THEN RAISE EXCEPTION 'Fork facts must be exact frozen World state' USING ERRCODE='23514';END IF;RETURN;
 END IF;
 IF table_name IN('story_scene_catalog','story_decision_scenes','story_transition_rules','public_scene_catalog','private_scene_transition_rules','private_playtest_choice_bindings','runtime_options','runtime_rules','runtime_hotspots')THEN RAISE EXCEPTION 'Frozen fork source metadata is immutable' USING ERRCODE='23514';END IF;
 IF operation='INSERT'AND table_name IN('runtime_characters','runtime_decisions','runtime_inventory','runtime_scenes')THEN RAISE EXCEPTION 'Fork static World facts install only once' USING ERRCODE='23514';END IF;
 IF table_name='runtime_decisions'AND((row_data-'resolved')IS DISTINCT FROM(old_data-'resolved')OR(old_data->>'resolved')::boolean AND NOT(row_data->>'resolved')::boolean)THEN RAISE EXCEPTION 'Fork decision cannot revive' USING ERRCODE='23514';END IF;
 IF table_name='runtime_relationship_metrics'AND operation='UPDATE'AND(row_data-ARRAY['value','revision','rule_event_id'])IS DISTINCT FROM(old_data-ARRAY['value','revision','rule_event_id'])THEN RAISE EXCEPTION 'Fork metric identity and inherited basis are immutable' USING ERRCODE='23514';END IF;
END $$;

-- Additive inherited columns must never weaken the original root contract.
CREATE FUNCTION dreamecho_world.guard_branch_fork_metric_basis()RETURNS trigger LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id))THEN
  PERFORM dreamecho_world.guard_branch_fork_fact(to_jsonb(NEW),TG_TABLE_NAME,TG_OP,to_jsonb(OLD));
 ELSIF NEW.inherited_revision<>0 OR NEW.inherited_rule_event_branch_id IS NOT NULL OR NEW.inherited_rule_event_id IS NOT NULL THEN RAISE EXCEPTION 'Root metrics cannot claim a fork event basis' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER branch_fork_metric_basis_guard BEFORE INSERT OR UPDATE ON dreamecho_world.runtime_relationship_metrics FOR EACH ROW EXECUTE FUNCTION dreamecho_world.guard_branch_fork_metric_basis();

-- Validate the child against its exact baseline plus ONLY child commits. Parent
-- post-cutoff actions, sibling private messages and parent active turns cannot
-- supply any part of this replay. This complements the unchanged root checks.
CREATE FUNCTION dreamecho_world.assert_branch_fork_state(t text,p text,r text,i text,b text)RETURNS void LANGUAGE plpgsql SECURITY INVOKER SET search_path=pg_catalog AS $$
DECLARE f dreamecho_world.branch_fork_commands%ROWTYPE;snap jsonb;w dreamecho_world.branches%ROWTYPE;n bigint;table_name text;expected_rows jsonb;actual_rows jsonb;v jsonb;base_scene text;wanted_scene text;display_scene text;ev record;metric record;before_value bigint;after_value bigint;metric_rev bigint;last_event text;rule record;expected_effect_count bigint=0;expected_metric_count bigint=0;baseline_revision bigint;baseline_event text;baseline_event_branch text;old_b text=current_setting('dreamecho.branch_id',true);old_i text=current_setting('dreamecho.instance_id',true);
BEGIN
 IF NOT coalesce(dreamecho_operations.context_matches(t,p,r),false)THEN RAISE EXCEPTION 'Fork replay owner denied' USING ERRCODE='42501';END IF;
 SELECT * INTO f FROM dreamecho_world.branch_fork_commands x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b);IF f.branch_id IS NULL THEN RAISE EXCEPTION 'Fork replay command missing' USING ERRCODE='23514';END IF;
 PERFORM set_config('dreamecho.instance_id',i,true),set_config('dreamecho.branch_id',b,true);
 SELECT * INTO w FROM dreamecho_world.branches x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b);
 SELECT x.runtime_state INTO snap FROM dreamecho_world.branch_fork_snapshots x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.event_sequence,x.state_hash)=(t,p,r,i,f.parent_branch_id,f.fork_sequence,f.snapshot_hash);
 IF snap IS NULL OR w.revision<f.fork_sequence OR(w.parent_branch_id,w.fork_sequence)IS DISTINCT FROM(f.parent_branch_id,f.fork_sequence)THEN RAISE EXCEPTION 'Fork replay baseline mismatch' USING ERRCODE='23514';END IF;
 FOREACH table_name IN ARRAY ARRAY['runtime_options','runtime_rules','runtime_hotspots','public_scene_catalog','private_scene_transition_rules','private_playtest_choice_bindings','story_scene_catalog','story_decision_scenes','story_transition_rules']LOOP
  SELECT coalesce(jsonb_agg(x||jsonb_build_object('branch_id',b)ORDER BY(x||jsonb_build_object('branch_id',b))::text),'[]')INTO expected_rows FROM jsonb_array_elements(snap->table_name)x;
  EXECUTE format('SELECT coalesce(jsonb_agg(to_jsonb(x)ORDER BY to_jsonb(x)::text),''[]'')FROM dreamecho_world.%I x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=($1,$2,$3,$4,$5)',table_name)INTO actual_rows USING t,p,r,i,b;
  IF actual_rows IS DISTINCT FROM expected_rows THEN RAISE EXCEPTION 'Fork static catalog/rule replay mismatch in %',table_name USING ERRCODE='23514';END IF;
 END LOOP;
 SELECT count(*)INTO n FROM dreamecho_world.events e WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b);
 IF n<>w.revision-f.fork_sequence OR EXISTS(SELECT 1 FROM dreamecho_world.events e LEFT JOIN dreamecho_interaction.commit_receipts c USING(tenant_id,principal_id,region,instance_id,branch_id,turn_id,run_id)WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b)AND(e.world_revision<=f.fork_sequence OR e.world_revision>w.revision OR e.event_sequence<>e.world_revision OR c.turn_id IS NULL OR c.world_revision_after<>e.world_revision))THEN RAISE EXCEPTION 'Fork replay requires contiguous actual local commits' USING ERRCODE='23514';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_world.events e LEFT JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b)AND a.event_id IS NULL)THEN RAISE EXCEPTION 'Fork event action missing' USING ERRCODE='23514';END IF;
 base_scene=snap#>>'{runtime_scenes,0,scene_id}';wanted_scene=base_scene;display_scene=coalesce(snap#>>'{runtime_scenes,0,last_presentation_scene_id}',base_scene);
 FOR ev IN SELECT e.*,a.action_kind,a.object_id,a.character_id FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b)ORDER BY e.event_sequence LOOP
  display_scene=wanted_scene;
  IF ev.action_kind='chose'THEN
   IF NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_options o JOIN dreamecho_world.runtime_decisions d USING(tenant_id,principal_id,region,instance_id,branch_id,decision_id)WHERE(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.option_id)=(t,p,r,i,b,ev.object_id)AND o.available AND(o.required_item_id IS NULL OR coalesce((SELECT(v->>'quantity')::bigint FROM jsonb_array_elements(snap->'runtime_inventory')v WHERE v->>'item_id'=o.required_item_id),0)>(SELECT count(*)FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id,a.action_kind,a.object_id)=(t,p,r,i,b,'used_item',o.required_item_id)AND e.event_sequence<ev.event_sequence))AND NOT EXISTS(SELECT 1 FROM jsonb_array_elements(snap->'runtime_decisions')v WHERE v->>'decision_id'=d.decision_id AND(v->>'resolved')::boolean)AND(NOT EXISTS(SELECT 1 FROM dreamecho_world.story_decision_scenes s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id)=(t,p,r,i,b))OR EXISTS(SELECT 1 FROM dreamecho_world.story_decision_scenes s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.decision_id,s.scene_id)=(t,p,r,i,b,d.decision_id,wanted_scene))))THEN RAISE EXCEPTION 'Fork chose an unavailable baseline decision/scene' USING ERRCODE='23514';END IF;
   SELECT coalesce((SELECT x.to_scene_id FROM dreamecho_world.story_transition_rules x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.option_id,x.from_scene_id)=(t,p,r,i,b,ev.object_id,wanted_scene)),(SELECT x.to_scene_id FROM dreamecho_world.private_scene_transition_rules x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.option_id,x.from_scene_id)=(t,p,r,i,b,ev.object_id,wanted_scene)),wanted_scene)INTO wanted_scene;
  ELSIF ev.action_kind='observed'THEN
   IF NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_hotspots h WHERE(h.tenant_id,h.principal_id,h.region,h.instance_id,h.branch_id,h.hotspot_id,h.scene_id)=(t,p,r,i,b,ev.object_id,wanted_scene)AND h.visible)THEN RAISE EXCEPTION 'Fork observed an unavailable hotspot' USING ERRCODE='23514';END IF;
  ELSIF ev.action_kind='used_item'AND ev.character_id IS NOT NULL THEN
   IF NOT coalesce((SELECT ev.character_id=ANY(s.character_ids)FROM dreamecho_world.story_scene_catalog s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.scene_id)=(t,p,r,i,b,wanted_scene)),(SELECT(c->>'present')::boolean FROM jsonb_array_elements(snap->'runtime_characters')c WHERE c->>'character_id'=ev.character_id),false)THEN RAISE EXCEPTION 'Fork item target absent' USING ERRCODE='23514';END IF;
  END IF;
 END LOOP;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_scenes s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.scene_id)=(t,p,r,i,b,wanted_scene)AND coalesce(s.last_presentation_scene_id,s.scene_id)=display_scene)THEN RAISE EXCEPTION 'Fork scene replay mismatch' USING ERRCODE='23514';END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_world.runtime_characters c WHERE(c.tenant_id,c.principal_id,c.region,c.instance_id,c.branch_id)=(t,p,r,i,b)AND c.present IS DISTINCT FROM coalesce((SELECT c.character_id=ANY(s.character_ids)FROM dreamecho_world.story_scene_catalog s WHERE(s.tenant_id,s.principal_id,s.region,s.instance_id,s.branch_id,s.scene_id)=(t,p,r,i,b,wanted_scene)),(SELECT(v->>'present')::boolean FROM jsonb_array_elements(snap->'runtime_characters')v WHERE v->>'character_id'=c.character_id)))THEN RAISE EXCEPTION 'Fork present cast replay mismatch' USING ERRCODE='23514';END IF;
 FOR v IN SELECT value FROM jsonb_array_elements(snap->'runtime_decisions')LOOP
  SELECT count(*)INTO n FROM dreamecho_world.event_actions a JOIN dreamecho_world.runtime_options o ON(o.tenant_id,o.principal_id,o.region,o.instance_id,o.branch_id,o.option_id)=(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.object_id)WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id)=(t,p,r,i,b)AND a.action_kind='chose'AND o.decision_id=v->>'decision_id';
  IF n>1 OR NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_decisions d WHERE(d.tenant_id,d.principal_id,d.region,d.instance_id,d.branch_id,d.decision_id)=(t,p,r,i,b,v->>'decision_id')AND d.resolved=((v->>'resolved')::boolean OR n=1))THEN RAISE EXCEPTION 'Fork decision replay mismatch' USING ERRCODE='23514';END IF;
 END LOOP;
 FOR v IN SELECT value FROM jsonb_array_elements(snap->'runtime_inventory')LOOP
  SELECT count(*)INTO n FROM dreamecho_world.event_actions a WHERE(a.tenant_id,a.principal_id,a.region,a.instance_id,a.branch_id,a.object_id,a.action_kind)=(t,p,r,i,b,v->>'item_id','used_item');
  IF n>(v->>'quantity')::bigint OR NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_inventory x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.item_id,x.quantity)=(t,p,r,i,b,v->>'item_id',(v->>'quantity')::bigint-n))THEN RAISE EXCEPTION 'Fork inventory replay mismatch' USING ERRCODE='23514';END IF;
 END LOOP;
 -- Replay every applicable rule in its authoritative ordinal, including rules
 -- whose expected effect is missing. A list of supplied effects is not a replay.
 FOR metric IN SELECT x->>'character_id'AS character_id,x->>'metric'AS metric FROM jsonb_array_elements(snap->'runtime_relationship_metrics')x UNION SELECT x.character_id::text,x.metric FROM dreamecho_world.runtime_rules x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b)LOOP
  SELECT x INTO v FROM jsonb_array_elements(snap->'runtime_relationship_metrics')x WHERE x->>'character_id'=metric.character_id AND x->>'metric'=metric.metric;
  before_value=coalesce((v->>'value')::bigint,0);baseline_revision=coalesce((v->>'revision')::bigint,0);metric_rev=baseline_revision;last_event=NULL;
  baseline_event=coalesce(v->>'rule_event_id',v->>'inherited_rule_event_id');baseline_event_branch=CASE WHEN v->>'rule_event_id'IS NOT NULL THEN f.parent_branch_id ELSE v->>'inherited_rule_event_branch_id'END;
  FOR ev IN SELECT e.event_id,e.event_sequence,a.action_kind,a.object_id,a.character_id FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)WHERE(e.tenant_id,e.principal_id,e.region,e.instance_id,e.branch_id)=(t,p,r,i,b)ORDER BY e.event_sequence LOOP
   FOR rule IN SELECT x.*FROM dreamecho_world.runtime_rules x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.character_id,x.metric,x.trigger_kind)=(t,p,r,i,b,metric.character_id,metric.metric,ev.action_kind)AND coalesce(x.trigger_option_id,x.trigger_item_id,x.trigger_hotspot_id)=ev.object_id AND(ev.action_kind<>'used_item'OR ev.character_id=x.character_id)ORDER BY x.rule_ordinal LOOP
    IF before_value<rule.minimum OR before_value>rule.maximum THEN RAISE EXCEPTION 'Fork rule input outside original bounds' USING ERRCODE='23514';END IF;
    after_value=greatest(rule.minimum,least(rule.maximum,before_value+rule.delta));
    IF after_value=before_value THEN CONTINUE;END IF;
    metric_rev=metric_rev+1;last_event=ev.event_id;expected_effect_count=expected_effect_count+1;
    IF NOT EXISTS(SELECT 1 FROM dreamecho_world.relationship_effects x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.event_id,x.rule_id,x.character_id,x.metric,x.before_value,x.after_value,x.delta,x.metric_revision)=(t,p,r,i,b,ev.event_id,rule.rule_id,metric.character_id,metric.metric,before_value,after_value,after_value-before_value,metric_rev))THEN RAISE EXCEPTION 'Fork deterministic metric effect missing or mismatched' USING ERRCODE='23514';END IF;
    before_value=after_value;
   END LOOP;
  END LOOP;
  IF v IS NOT NULL OR metric_rev>0 THEN
   expected_metric_count=expected_metric_count+1;
   IF NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_relationship_metrics x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id,x.character_id,x.metric,x.value,x.revision,x.inherited_revision)=(t,p,r,i,b,metric.character_id,metric.metric,before_value,metric_rev,baseline_revision)AND x.rule_event_id IS NOT DISTINCT FROM last_event AND x.inherited_rule_event_id IS NOT DISTINCT FROM baseline_event AND x.inherited_rule_event_branch_id IS NOT DISTINCT FROM baseline_event_branch)THEN RAISE EXCEPTION 'Fork relationship/basis replay mismatch' USING ERRCODE='23514';END IF;
  END IF;
 END LOOP;
 IF(SELECT count(*)FROM dreamecho_world.relationship_effects x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b))<>expected_effect_count OR(SELECT count(*)FROM dreamecho_world.runtime_relationship_metrics x WHERE(x.tenant_id,x.principal_id,x.region,x.instance_id,x.branch_id)=(t,p,r,i,b))<>expected_metric_count THEN RAISE EXCEPTION 'Fork has unexplained relationship facts' USING ERRCODE='23514';END IF;
 PERFORM set_config('dreamecho.instance_id',coalesce(old_i,''),true),set_config('dreamecho.branch_id',coalesce(old_b,''),true);
END $$;
REVOKE ALL ON FUNCTION dreamecho_world.guard_branch_fork_fact(jsonb,text,text,jsonb),dreamecho_world.guard_branch_fork_metric_basis(),dreamecho_world.assert_branch_fork_state(text,text,text,text,text)FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_world.guard_branch_fork_fact(jsonb,text,text,jsonb),dreamecho_world.guard_branch_fork_metric_basis(),dreamecho_world.assert_branch_fork_state(text,text,text,text,text)TO dreamecho_core;


-- Original root trigger bodies are retained verbatim after this fork-only dispatch.
CREATE OR REPLACE FUNCTION dreamecho_world.guard_story_fact_v5()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE rowdata jsonb;v5 boolean;original_xid xid;
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id'))THEN
  IF TG_WHEN='BEFORE'THEN PERFORM dreamecho_world.guard_branch_fork_fact(coalesce(to_jsonb(NEW),to_jsonb(OLD)),TG_TABLE_NAME,TG_OP,to_jsonb(OLD));ELSE PERFORM dreamecho_world.assert_branch_fork_state(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id');END IF;
  IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
 END IF;

 rowdata=CASE WHEN TG_OP='DELETE'THEN to_jsonb(OLD)ELSE to_jsonb(NEW)END;
 IF dreamecho_operations.context_matches(rowdata->>'tenant_id',rowdata->>'principal_id',rowdata->>'region')IS NOT TRUE OR dreamecho_operations.object_matches(rowdata->>'instance_id',rowdata->>'branch_id')IS NOT TRUE THEN RAISE EXCEPTION 'Actual source fact scope required' USING ERRCODE='42501';END IF;
 SELECT EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings b WHERE b.tenant_id=rowdata->>'tenant_id'AND b.principal_id=rowdata->>'principal_id'AND b.region=rowdata->>'region'AND b.instance_id=rowdata->>'instance_id'AND b.branch_id=rowdata->>'branch_id'AND b.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v5')INTO v5;
 IF TG_TABLE_NAME IN('story_scene_catalog','story_decision_scenes','story_transition_rules','story_scene_transitions')AND NOT v5 THEN RAISE EXCEPTION 'New story facts require actual V5 entry' USING ERRCODE='23514';END IF;
 IF NOT v5 THEN IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;END IF;
 IF TG_OP='DELETE'THEN RAISE EXCEPTION 'Source-bound story facts cannot be deleted' USING ERRCODE='23514';END IF;
 IF TG_OP='UPDATE'THEN
  IF TG_TABLE_NAME='runtime_options'OR TG_TABLE_NAME='runtime_rules'OR TG_TABLE_NAME LIKE 'story_%'THEN RAISE EXCEPTION 'Immutable source story metadata' USING ERRCODE='23514';END IF;
  IF TG_TABLE_NAME='runtime_decisions'AND((to_jsonb(NEW)-'resolved')IS DISTINCT FROM(to_jsonb(OLD)-'resolved')OR OLD.resolved AND NOT NEW.resolved)THEN RAISE EXCEPTION 'Runtime source decision cannot revive' USING ERRCODE='23514';END IF;
 END IF;
 IF TG_OP='INSERT'AND TG_TABLE_NAME IN('story_scene_catalog','story_decision_scenes','story_transition_rules','runtime_decisions','runtime_options','runtime_rules','runtime_characters')THEN
  SELECT r.xmin INTO original_xid FROM dreamecho_world.creation_receipts r WHERE r.tenant_id=rowdata->>'tenant_id'AND r.principal_id=rowdata->>'principal_id'AND r.region=rowdata->>'region'AND r.instance_id=rowdata->>'instance_id'AND r.branch_id=rowdata->>'branch_id';IF original_xid IS DISTINCT FROM pg_current_xact_id()::text::xid THEN RAISE EXCEPTION 'Static story facts install once with the original entry' USING ERRCODE='23514';END IF;
 END IF;RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_world.guard_two_scene_fact()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE v4 boolean;
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id'))THEN
  IF TG_WHEN='BEFORE'THEN PERFORM dreamecho_world.guard_branch_fork_fact(coalesce(to_jsonb(NEW),to_jsonb(OLD)),TG_TABLE_NAME,TG_OP,to_jsonb(OLD));ELSE PERFORM dreamecho_world.assert_branch_fork_state(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id');END IF;
  IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
 END IF;

 IF TG_OP='INSERT' THEN
  SELECT EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.instance_id=NEW.instance_id AND b.branch_id=NEW.branch_id AND b.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v4')INTO v4;
  IF NOT v4 THEN RAISE EXCEPTION 'New scene metadata requires actual V4 entry' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 SELECT EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings b WHERE b.tenant_id=OLD.tenant_id AND b.principal_id=OLD.principal_id AND b.region=OLD.region AND b.instance_id=OLD.instance_id AND b.branch_id=OLD.branch_id AND b.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v4')INTO v4;
 IF v4 THEN
  IF TG_OP='DELETE' OR TG_TABLE_NAME='runtime_options' THEN RAISE EXCEPTION 'Source scene/choice facts cannot be removed or rewritten' USING ERRCODE='23514';END IF;
  IF TG_TABLE_NAME='runtime_decisions'THEN
   IF(to_jsonb(NEW)-'resolved')IS DISTINCT FROM(to_jsonb(OLD)-'resolved')OR OLD.resolved AND NOT NEW.resolved THEN RAISE EXCEPTION 'Source choice cannot revive' USING ERRCODE='23514';END IF;
  END IF;
  IF TG_TABLE_NAME='runtime_scenes'AND(to_jsonb(NEW)-ARRAY['scene_id','last_presentation_scene_id'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['scene_id','last_presentation_scene_id'])THEN RAISE EXCEPTION 'Scene identity is immutable' USING ERRCODE='23514';END IF;
 END IF;
 IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_world.guard_public_choice_fact() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE v3 boolean;
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id'))THEN
  IF TG_WHEN='BEFORE'THEN PERFORM dreamecho_world.guard_branch_fork_fact(coalesce(to_jsonb(NEW),to_jsonb(OLD)),TG_TABLE_NAME,TG_OP,to_jsonb(OLD));ELSE PERFORM dreamecho_world.assert_branch_fork_state(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id');END IF;
  IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
 END IF;

 SELECT EXISTS(SELECT 1 FROM dreamecho_world.instance_entry_bindings b WHERE b.tenant_id=OLD.tenant_id AND b.principal_id=OLD.principal_id AND b.region=OLD.region AND b.instance_id=OLD.instance_id AND b.branch_id=OLD.branch_id AND b.origin_json#>>'{version,compilerPolicy}'IN('dreamecho.private_playtest.public_projection.v3','dreamecho.private_playtest.public_projection.v4'))INTO v3;
 IF v3 THEN
  IF TG_OP='DELETE' OR TG_TABLE_NAME='runtime_rules' THEN RAISE EXCEPTION 'Declared public rule/metric identity is immutable' USING ERRCODE='23514';END IF;
  IF(to_jsonb(NEW)-ARRAY['value','revision','rule_event_id'])IS DISTINCT FROM(to_jsonb(OLD)-ARRAY['value','revision','rule_event_id']) OR OLD.revision<>0 OR OLD.value<>50 OR OLD.rule_event_id IS NOT NULL OR NEW.revision<>1 OR NEW.rule_event_id IS NULL THEN RAISE EXCEPTION 'Public metric can only consume its original source rule once' USING ERRCODE='23514';END IF;
 END IF;
 IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_world.guard_private_choice_fact()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d text;
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id'))THEN
  IF TG_WHEN='BEFORE'THEN PERFORM dreamecho_world.guard_branch_fork_fact(coalesce(to_jsonb(NEW),to_jsonb(OLD)),TG_TABLE_NAME,TG_OP,to_jsonb(OLD));ELSE PERFORM dreamecho_world.assert_branch_fork_state(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id');END IF;
  IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
 END IF;

 IF TG_TABLE_NAME='runtime_decisions'THEN d=OLD.decision_id;ELSE d=OLD.decision_id;END IF;
 IF EXISTS(SELECT 1 FROM dreamecho_world.private_playtest_choice_bindings b WHERE b.tenant_id=OLD.tenant_id AND b.principal_id=OLD.principal_id AND b.region=OLD.region AND b.instance_id=OLD.instance_id AND b.branch_id=OLD.branch_id AND b.decision_id=d)THEN
  IF TG_OP='DELETE' OR TG_TABLE_NAME='runtime_options' THEN RAISE EXCEPTION 'Bound choice identity/options are immutable' USING ERRCODE='23514';END IF;
  IF(to_jsonb(NEW)-'resolved')IS DISTINCT FROM(to_jsonb(OLD)-'resolved') OR OLD.resolved AND NOT NEW.resolved THEN RAISE EXCEPTION 'Bound choice consumption cannot reset' USING ERRCODE='23514';END IF;
 END IF;
 IF TG_OP='DELETE' THEN RETURN OLD;END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_world.close_private_playtest_choice()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE b dreamecho_world.instance_entry_bindings%ROWTYPE;g dreamecho_content.private_playtest_grants%ROWTYPE;r dreamecho_world.creation_receipts%ROWTYPE;
 c jsonb;p jsonb;ch jsonb;cb dreamecho_world.private_playtest_choice_bindings%ROWTYPE;n integer;req jsonb;actual_options jsonb;expected_options jsonb;
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id'))THEN
  IF TG_WHEN='BEFORE'THEN PERFORM dreamecho_world.guard_branch_fork_fact(coalesce(to_jsonb(NEW),to_jsonb(OLD)),TG_TABLE_NAME,TG_OP,to_jsonb(OLD));ELSE PERFORM dreamecho_world.assert_branch_fork_state(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id');END IF;
  IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
 END IF;

 SELECT * INTO b FROM dreamecho_world.instance_entry_bindings WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 SELECT * INTO r FROM dreamecho_world.creation_receipts WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 SELECT * INTO cb FROM dreamecho_world.private_playtest_choice_bindings WHERE tenant_id=NEW.tenant_id AND principal_id=NEW.principal_id AND region=NEW.region AND instance_id=NEW.instance_id AND branch_id=NEW.branch_id;
 IF b.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v5'THEN PERFORM dreamecho_world.assert_story_state_v5(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,true);RETURN NEW;END IF;
 IF b.origin_json#>>'{version,compilerPolicy}'='dreamecho.private_playtest.public_projection.v4' THEN PERFORM dreamecho_world.assert_two_scene_state(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,true);RETURN NEW;END IF;
 IF b.entry_kind IS DISTINCT FROM 'private_playtest' THEN
  IF cb.decision_id IS NOT NULL OR r.client_capabilities_json IS NOT NULL THEN RAISE EXCEPTION 'Choice requires actual private V2 entry' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 SELECT * INTO g FROM dreamecho_content.private_playtest_grants WHERE tenant_id=b.tenant_id AND principal_id=b.grant_author_principal_id AND region=b.region AND grant_id=b.grant_id;
 IF g.compiler_policy='dreamecho.private_playtest.public_projection.v1' THEN
  IF cb.decision_id IS NOT NULL OR r.client_capabilities_json IS NOT NULL THEN RAISE EXCEPTION 'V1 cannot acquire V2 choice metadata' USING ERRCODE='23514';END IF;RETURN NEW;
 END IF;
 IF g.compiler_policy NOT IN('dreamecho.private_playtest.public_projection.v2','dreamecho.private_playtest.public_projection.v3') OR r.operation_type IS DISTINCT FROM 'playtest.world.create' OR r.client_capabilities_json IS NULL OR NOT dreamecho_content.private_playtest_active(g.tenant_id,g.principal_id,g.region,g.grant_id,g.viewer_principal_id) THEN RAISE EXCEPTION 'Actual active V2 grant and captured capabilities required' USING ERRCODE='23514';END IF;
 c=convert_from(r.client_capabilities_json,'UTF8')::jsonb;
 IF NOT(c->'supportedPrivatePlaytestPolicies'@>jsonb_build_array(g.compiler_policy)) OR dreamecho_world.private_choice_caps_valid(c) IS DISTINCT FROM true OR convert_from(r.client_capabilities_json,'UTF8')<>dreamecho_world.entry_canonical_json(c) OR c->>'locale'IS DISTINCT FROM r.locale THEN RAISE EXCEPTION 'Exact captured V2 capabilities required' USING ERRCODE='23514';END IF;
 req=jsonb_build_object('kind','dreamecho.private_playtest.world.create.v1','targetId',r.target_grant_id,'request',jsonb_build_object('locale',r.locale,'clientCapabilities',c));
 IF r.request_fingerprint<>'sha256:'||encode(sha256(convert_to(dreamecho_world.entry_canonical_json(req),'UTF8')),'hex') THEN RAISE EXCEPTION 'Captured capabilities differ from original request fingerprint' USING ERRCODE='23514';END IF;
 SELECT body::jsonb INTO p FROM dreamecho_memory.source_bodies WHERE tenant_id=b.tenant_id AND principal_id=b.principal_id AND region=b.region AND instance_id=b.instance_id AND branch_id=b.branch_id AND source_id=b.ingress_source_id AND source_revision=1;
 IF p IS NULL OR jsonb_typeof(p->'schemaVersion') IS DISTINCT FROM 'string' OR p->>'schemaVersion'IS DISTINCT FROM (CASE WHEN g.compiler_policy='dreamecho.private_playtest.public_projection.v3' THEN '3' ELSE '2' END) OR p->>'compilerPolicy'IS DISTINCT FROM g.compiler_policy OR dreamecho_content.private_choice_template_valid(p->'scene'->'authoredChoices') IS DISTINCT FROM true THEN RAISE EXCEPTION 'Actual governed V2 source template required' USING ERRCODE='23514';END IF;
 ch=p->'scene'->'authoredChoices'->0;
 IF cb.decision_id IS NULL OR cb.decision_id IS DISTINCT FROM ch->>'decisionPointId' OR cb.scene_id IS DISTINCT FROM p->'scene'->>'sceneId'
  OR NOT EXISTS(SELECT 1 FROM dreamecho_world.branches x WHERE x.tenant_id=b.tenant_id AND x.principal_id=b.principal_id AND x.region=b.region AND x.instance_id=b.instance_id AND x.branch_id=b.branch_id AND x.revision=0 AND x.active_turn_id IS NULL)
 THEN RAISE EXCEPTION 'V2 choice must initialize once in its original scene/world creation' USING ERRCODE='23514';END IF;
 SELECT count(*)INTO n FROM dreamecho_world.runtime_decisions WHERE tenant_id=b.tenant_id AND principal_id=b.principal_id AND region=b.region AND instance_id=b.instance_id AND branch_id=b.branch_id;
 IF n<>1 OR NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_decisions d WHERE d.tenant_id=b.tenant_id AND d.principal_id=b.principal_id AND d.region=b.region AND d.instance_id=b.instance_id AND d.branch_id=b.branch_id AND d.decision_id=cb.decision_id AND NOT d.resolved)THEN RAISE EXCEPTION 'V2 creation needs exactly one unresolved decision' USING ERRCODE='23514';END IF;
 SELECT jsonb_agg(jsonb_build_object('optionId',o.option_id,'available',o.available,'requiredItemId',o.required_item_id,'decisionId',o.decision_id)ORDER BY o.option_id)INTO actual_options FROM dreamecho_world.runtime_options o WHERE o.tenant_id=b.tenant_id AND o.principal_id=b.principal_id AND o.region=b.region AND o.instance_id=b.instance_id AND o.branch_id=b.branch_id;
 SELECT jsonb_agg(jsonb_build_object('optionId',o->>'optionId','available',true,'requiredItemId',NULL,'decisionId',cb.decision_id)ORDER BY o->>'optionId')INTO expected_options FROM jsonb_array_elements(ch->'options')o;
 IF actual_options IS DISTINCT FROM expected_options THEN RAISE EXCEPTION 'V2 options must close exact source IDs with no conditions' USING ERRCODE='23514';END IF;
 IF g.compiler_policy='dreamecho.private_playtest.public_projection.v3' THEN PERFORM dreamecho_world.assert_public_choice_state(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,true);END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_world.close_private_choice_consumption()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE d text;n integer;
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id'))THEN
  IF TG_WHEN='BEFORE'THEN PERFORM dreamecho_world.guard_branch_fork_fact(coalesce(to_jsonb(NEW),to_jsonb(OLD)),TG_TABLE_NAME,TG_OP,to_jsonb(OLD));ELSE PERFORM dreamecho_world.assert_branch_fork_state(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id');END IF;
  IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
 END IF;

 IF TG_TABLE_NAME='runtime_decisions' THEN
  IF OLD.resolved OR NOT NEW.resolved THEN RETURN NEW;END IF;
  SELECT b.decision_id INTO d FROM dreamecho_world.private_playtest_choice_bindings b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.instance_id=NEW.instance_id AND b.branch_id=NEW.branch_id AND b.decision_id=NEW.decision_id;
 ELSE
  IF NEW.action_kind<>'chose' THEN RETURN NEW;END IF;
  SELECT b.decision_id INTO d FROM dreamecho_world.private_playtest_choice_bindings b WHERE b.tenant_id=NEW.tenant_id AND b.principal_id=NEW.principal_id AND b.region=NEW.region AND b.instance_id=NEW.instance_id AND b.branch_id=NEW.branch_id;
  IF d IS NOT NULL AND NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_options o WHERE o.tenant_id=NEW.tenant_id AND o.principal_id=NEW.principal_id AND o.region=NEW.region AND o.instance_id=NEW.instance_id AND o.branch_id=NEW.branch_id AND o.decision_id=d AND o.option_id=NEW.object_id)THEN RAISE EXCEPTION 'Bound V2 choice event requires an exact source option' USING ERRCODE='23514';END IF;
 END IF;
 IF d IS NULL THEN RETURN NEW;END IF;
 IF NOT EXISTS(SELECT 1 FROM dreamecho_world.runtime_decisions x WHERE x.tenant_id=NEW.tenant_id AND x.principal_id=NEW.principal_id AND x.region=NEW.region AND x.instance_id=NEW.instance_id AND x.branch_id=NEW.branch_id AND x.decision_id=d AND x.resolved)THEN RAISE EXCEPTION 'Bound chose event requires resolved runtime decision' USING ERRCODE='23514';END IF;
 SELECT count(*) INTO n FROM dreamecho_world.event_actions a JOIN dreamecho_world.runtime_options o ON o.tenant_id=a.tenant_id AND o.principal_id=a.principal_id AND o.region=a.region AND o.instance_id=a.instance_id AND o.branch_id=a.branch_id AND o.option_id=a.object_id WHERE a.tenant_id=NEW.tenant_id AND a.principal_id=NEW.principal_id AND a.region=NEW.region AND a.instance_id=NEW.instance_id AND a.branch_id=NEW.branch_id AND a.action_kind='chose' AND o.decision_id=d;
 IF n<>1 OR NOT EXISTS(
  SELECT 1 FROM dreamecho_world.events e JOIN dreamecho_world.event_actions a USING(tenant_id,principal_id,region,instance_id,branch_id,event_id)
  JOIN dreamecho_world.runtime_options o ON o.tenant_id=a.tenant_id AND o.principal_id=a.principal_id AND o.region=a.region AND o.instance_id=a.instance_id AND o.branch_id=a.branch_id AND o.option_id=a.object_id
  JOIN dreamecho_interaction.commit_receipts c ON c.tenant_id=e.tenant_id AND c.principal_id=e.principal_id AND c.region=e.region AND c.instance_id=e.instance_id AND c.branch_id=e.branch_id AND c.turn_id=e.turn_id AND c.run_id=e.run_id
  JOIN dreamecho_world.branches b ON b.tenant_id=e.tenant_id AND b.principal_id=e.principal_id AND b.region=e.region AND b.instance_id=e.instance_id AND b.branch_id=e.branch_id
  WHERE e.tenant_id=NEW.tenant_id AND e.principal_id=NEW.principal_id AND e.region=NEW.region AND e.instance_id=NEW.instance_id AND e.branch_id=NEW.branch_id AND a.action_kind='chose' AND o.decision_id=d
  AND c.world_revision_after=e.world_revision AND b.revision=e.world_revision
  AND e.xmin=pg_current_xact_id()::text::xid AND c.xmin=pg_current_xact_id()::text::xid
 )THEN RAISE EXCEPTION 'Bound choice consumes once only with this transaction actual chose event and commit receipt' USING ERRCODE='23514';END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_world.close_public_choice_state() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id'))THEN
  IF TG_WHEN='BEFORE'THEN PERFORM dreamecho_world.guard_branch_fork_fact(coalesce(to_jsonb(NEW),to_jsonb(OLD)),TG_TABLE_NAME,TG_OP,to_jsonb(OLD));ELSE PERFORM dreamecho_world.assert_branch_fork_state(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id');END IF;
  IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
 END IF;

 PERFORM dreamecho_world.assert_public_choice_state(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,false);RETURN NEW;
END $$;
CREATE OR REPLACE FUNCTION dreamecho_world.close_two_scene_state()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id'))THEN
  IF TG_WHEN='BEFORE'THEN PERFORM dreamecho_world.guard_branch_fork_fact(coalesce(to_jsonb(NEW),to_jsonb(OLD)),TG_TABLE_NAME,TG_OP,to_jsonb(OLD));ELSE PERFORM dreamecho_world.assert_branch_fork_state(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id');END IF;
  IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
 END IF;
 PERFORM dreamecho_world.assert_two_scene_state(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,false);RETURN NEW;END $$;
CREATE OR REPLACE FUNCTION dreamecho_world.close_story_state_v5()RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF EXISTS(SELECT 1 FROM dreamecho_world.branch_fork_commands f WHERE(f.tenant_id,f.principal_id,f.region,f.instance_id,f.branch_id)=(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id'))THEN
  IF TG_WHEN='BEFORE'THEN PERFORM dreamecho_world.guard_branch_fork_fact(coalesce(to_jsonb(NEW),to_jsonb(OLD)),TG_TABLE_NAME,TG_OP,to_jsonb(OLD));ELSE PERFORM dreamecho_world.assert_branch_fork_state(coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'tenant_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'principal_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'region',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'instance_id',coalesce(to_jsonb(NEW),to_jsonb(OLD))->>'branch_id');END IF;
  IF TG_OP='DELETE'THEN RETURN OLD;END IF;RETURN NEW;
 END IF;
 PERFORM dreamecho_world.assert_story_state_v5(NEW.tenant_id,NEW.principal_id,NEW.region,NEW.instance_id,NEW.branch_id,false);RETURN NEW;END $$;

REVOKE ALL ON FUNCTION dreamecho_memory.branch_fork_certificate(text,text,text,text,text,text),dreamecho_memory.branch_fork_copy_current(text,text,text,text,text,text),dreamecho_memory.branch_fork_acquired(text,text,text,text,text,text,bigint,text,text,text),dreamecho_memory.export_branch_fork(text,text,text,text,text,bigint,timestamptz),dreamecho_memory.export_branch_fork_all(text,text,text,text,text,bigint,timestamptz),dreamecho_memory.mount_branch_fork(text,text,text,text,text,text,bigint,timestamptz,jsonb),dreamecho_memory.branch_fork_scene_current(text,text,text,text,text,text,text,bigint,text[]),dreamecho_memory.branch_fork_ingress_actor(text,text,text,text,text,text,text),dreamecho_memory.erase_branch_fork_aliases(),dreamecho_memory.lock_branch_fork_instance(text,text,text,text,text),dreamecho_memory.branch_fork_write_order(),dreamecho_memory.read_branch_fork_configuration(text,text,text,text,text,text,text),dreamecho_memory.read_branch_fork_groups(text,text,text,text,text,text,text,text),dreamecho_memory.branch_fork_conclusion_suppressed(text,text,text,text,text,text,text,text,text,text,text[])FROM PUBLIC,dreamecho_runtime;
GRANT EXECUTE ON FUNCTION dreamecho_memory.branch_fork_certificate(text,text,text,text,text,text),dreamecho_memory.branch_fork_copy_current(text,text,text,text,text,text),dreamecho_memory.branch_fork_acquired(text,text,text,text,text,text,bigint,text,text,text),dreamecho_memory.export_branch_fork(text,text,text,text,text,bigint,timestamptz),dreamecho_memory.export_branch_fork_all(text,text,text,text,text,bigint,timestamptz),dreamecho_memory.mount_branch_fork(text,text,text,text,text,text,bigint,timestamptz,jsonb),dreamecho_memory.branch_fork_scene_current(text,text,text,text,text,text,text,bigint,text[]),dreamecho_memory.branch_fork_ingress_actor(text,text,text,text,text,text,text),dreamecho_memory.lock_branch_fork_instance(text,text,text,text,text),dreamecho_memory.branch_fork_write_order(),dreamecho_memory.read_branch_fork_configuration(text,text,text,text,text,text,text),dreamecho_memory.read_branch_fork_groups(text,text,text,text,text,text,text,text),dreamecho_memory.branch_fork_conclusion_suppressed(text,text,text,text,text,text,text,text,text,text,text[])TO dreamecho_core;
RESET ROLE;
