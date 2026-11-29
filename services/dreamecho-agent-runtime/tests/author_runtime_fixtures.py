"""Synthetic Core-signed AUTHOR data; never proof of DB funding or readiness."""
from copy import deepcopy
from datetime import timedelta
import base64,hashlib,hmac,json,re
import rfc8785
from runtime_fixtures import ROOT,NOW

KEY=b'synthetic-author-runtime-key-32-bytes-minimum'
BEARER='synthetic-author-service-bearer-32-bytes-minimum'
IDENTITY='http-text:'+'e'*64
CONFIG='sha256:'+'c'*64
RECIPE='sha256:'+'a'*64

def raw(value):return rfc8785.dumps(value)
def digest(value):return 'sha256:'+hashlib.sha256(raw(value)).hexdigest()
def descriptor():
    definitions=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())['$defs'];policy=definitions['AuthorRuntimeTextExecutionRequestV1']['x-dreamecho-policy']
    return {'adapterKey':policy['adapterDescriptor']['adapterKey'],'adapterVersion':digest({'kind':'dreamecho.author_runtime.text_contract.v1','path':'/internal/dreamecho/v1/author-text-executions','definitions':{name:definitions[name]for name in policy['protocolDefinitionNames']}})}
def identifier(name,suffix='0'):
    definitions=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())['$defs'];value=definitions[name]
    while '$ref'in value:value=definitions[value['$ref'].split('/')[-1]]
    return re.match(r'^\^([a-z_]+)',value['pattern']).group(1)+suffix*26

def seal(request):
    context,task,auth=request['context'],request['task'],request['authorization']
    task['inputHash']=digest(context['input']);task['inputCanonicalBytes']=len(raw(context['input']))
    auth['taskHash']=digest(task);auth['contextHash']=digest(context);auth['contextCanonicalBytes']=len(raw(context))
    auth['anchor']['inputSource']['contentHash']=task['inputHash']
    unsigned={**request,'authorization':{k:v for k,v in auth.items()if k not in ('requestHash','proof')}}
    auth['requestHash']=digest(unsigned)
    auth['proof']=base64.urlsafe_b64encode(hmac.digest(KEY,raw({k:v for k,v in auth.items()if k!='proof'}),'sha256')).rstrip(b'=').decode()
    return request

def request(kind='text',world=False,suffix='0'):
    owner='sha256:'+'f'*64;saved='sha256:'+'b'*64
    editor={'kind':'world_draft','packageId':identifier('PackageId'),'revision':1,'contentHash':saved,'editorDraftKey':'saved-author-editor-0123456789','editGeneration':0}if world else {'kind':'character_asset','characterAssetId':identifier('CharacterAssetId'),'revision':1,'contentHash':saved,'editorDraftKey':'saved-author-editor-0123456789','editGeneration':0}
    parameters={'kind':'text','maxOutputTokens':128}if kind=='text'else {'kind':'tags','maxTags':2,'maxTagCharacters':40,'maxOutputTokens':128}
    baseline={'source':{'kind':'world_draft_revision','packageId':editor['packageId'],'draftId':identifier('DraftId'),'revision':1,'contentHash':saved},'projectionKind':'world_synopsis_v1','fields':{'title':'Saved world','synopsis':'Saved public synopsis.'}}if world else {'source':{'kind':'character_revision','characterAssetId':editor['characterAssetId'],'revision':1,'contentHash':saved},'projectionKind':'character_public_v1','fields':{'displayName':'Saved character','publicDescription':'Saved public description.','tags':['saved']}}
    capability='ugc_text'if kind=='text'else'ugc_tags'
    context={'schemaVersion':'1','capability':capability,'recipeKey':'dreamecho_author_http_text_v1','recipeVersion':RECIPE,'configurationHash':CONFIG,'input':{'kind':'author_instruction','instruction':'Write one public e\u0301 candidate.','referenceSources':[]},'directReferences':[],'editorBaseline':baseline,'locale':'en-US','parameters':parameters}
    task={'purpose':{'kind':'account_generation','editor':editor,'locale':'en-US'},'selection':{'capability':capability,'modeKey':None,'offerKey':'author_text'if kind=='text'else'author_tags'},'quantity':1,'inputHash':digest(context['input']),'inputCanonicalBytes':len(raw(context['input'])),'parameters':deepcopy(parameters)}
    auth={'schemaVersion':'1','kind':'dreamecho.author_runtime.text_consumption.v1','audience':'dreamecho-author-runtime','permission':'authoring.text.generate','anchor':{'kind':'author_performance_operation','ownerScopeHash':owner,'operationId':identifier('PerformanceOwnerOperationId',suffix),'admissionContentHash':'sha256:'+'1'*64,'admissionRequestFingerprint':'sha256:'+'2'*64,'inputSource':{'ownerScopeHash':owner,'sourceId':identifier('PerformanceGenerationSourceId'),'sourceRevision':1,'contentHash':task['inputHash']}},'taskId':identifier('JobId',suffix),'taskHash':digest(task),'contextHash':digest(context),'contextCanonicalBytes':len(raw(context)),'configurationHash':CONFIG,'dependencyManifestHash':'sha256:'+'d'*64,'targetField':'synopsis'if world else ('publicDescription'if kind=='text'else'tags'),'routingAttemptId':identifier('RoutingAttemptIdV1',suffix),'dispatchAuthorizationId':identifier('RoutingDispatchIdV1',suffix),'providerCallId':identifier('RoutingProviderCallIdV1',suffix),'providerIdempotencyKey':'author-provider-once-'+suffix*32,'providerIdentity':IDENTITY,'workerId':'de_worker_'+'0'*26,'assignmentId':'de_assignment_'+'0'*26,'writerId':'de_writer_'+'0'*26,'controlVersion':1,'executionFence':1,'authorityGeneration':0,'budgetVersion':'sha256:'+'3'*64,'attemptNumber':1,'budgetKind':'normal','issuedAt':NOW.isoformat().replace('+00:00','Z'),'expiresAt':(NOW+timedelta(seconds=30)).isoformat().replace('+00:00','Z'),'requestHash':'sha256:'+'0'*64,'proof':'a'*43}
    auth.update(descriptor())
    return seal({'schemaVersion':'1','task':task,'context':context,'authorization':auth})
