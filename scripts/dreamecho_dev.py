"""Run an explicit fresh loopback DreamEcho fixture with isolated DB identities.

Secrets stay in child environments and memory. No existing database is accepted.
On exit only the database, login and child handles created by this run are removed.
"""
from __future__ import annotations

import argparse
import base64
from contextlib import contextmanager
from datetime import datetime, timezone, timedelta
import hashlib
from http.client import HTTPException
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import socket
import subprocess
import sys
import time
from urllib.request import Request, urlopen
from urllib.error import HTTPError, URLError
from urllib.parse import urlsplit
import uuid

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from scripts.dreamecho_db_check import apply_migrations, prepare_plan
from scripts.dreamecho_paths import plain_path

_SAFE_ENV = {'PATH', 'PATHEXT', 'SYSTEMROOT', 'SYSTEMDRIVE', 'COMSPEC', 'WINDIR',
             'TEMP', 'TMP', 'USERPROFILE', 'LOCALAPPDATA', 'APPDATA', 'PROGRAMDATA',
             'PROCESSOR_ARCHITECTURE', 'NUMBER_OF_PROCESSORS', 'LANG', 'LC_ALL'}
class VerificationFailure(RuntimeError):
    def __init__(self,path: str,status: int,code: str):
        super().__init__('typed HTTP verification refused')
        self.path=path
        self.status=status
        self.code=code if re.fullmatch(r'DREAMECHO_[A-Z_]+',code) else 'DREAMECHO_SERVICE_UNAVAILABLE'


class VerificationTransportFailure(RuntimeError):
    def __init__(self, method: str, path: str, marker: str, transport_class: str):
        super().__init__('HTTP verification transport failed; request was not retried')
        self.method = method
        self.path = urlsplit(path).path or '/'
        self.marker = marker
        self.transport_class = transport_class


@contextmanager
def verification_transport(method: str, path: str, marker: str):
    """Retain request location without recording headers, bodies or error text."""
    try:
        yield
    except HTTPError:
        raise
    except (OSError, URLError, HTTPException) as error:
        cause = error.reason if isinstance(error, URLError) and isinstance(error.reason, BaseException) else error
        raise VerificationTransportFailure(method, path, marker, type(cause).__name__) from None


def child_environment(source: dict[str, str]) -> dict[str, str]:
    result = {key: value for key, value in source.items() if key.upper() in _SAFE_ENV}
    result['PYTHONUTF8'] = '1'
    result['PYTHONUNBUFFERED'] = '1'
    result['GOCACHE'] = str(ROOT / 'work/d0-go-cache')
    result['GOMODCACHE'] = str(ROOT / 'work/d0-go-mod-cache')
    return result


def session_names(nonce: str) -> tuple[str, str]:
    if not re.fullmatch('[0-9a-f]{32}', nonce):
        raise ValueError('fresh session UUID required')
    return 'dreamecho_d1_dev_' + nonce, 'dreamecho_d1_dev_login_' + nonce


def discovery_name(nonce: str) -> str:
    session_names(nonce)
    return 'dreamecho_d1_discovery_' + nonce


def author_execution_names(nonce: str) -> tuple[str, str]:
    session_names(nonce)
    return 'dreamecho_d1_author_exec_' + nonce, 'dreamecho_d1_author_discovery_' + nonce


def author_synthetic_policy_request() -> dict:
    """A request for the real OPERATOR API, not an execution authority grant."""
    request = json.loads((ROOT / 'contracts/examples/accepted/PerformancePolicyCreateRequest.json').read_text('utf-8'))
    definition = request['definition']
    capabilities = {'ugc_text', 'ugc_tags'}
    for group in ('models', 'routes', 'offers'):
        definition[group] = [value for value in definition[group] if value['capability'] in capabilities]
    label = {'en': 'Local synthetic test example', 'zh': '本地合成测试示例'}
    for model in definition['models']:
        model.update(label=dict(label), providerProfileKey='dreamecho_local_synthetic',
                     providerModelKey='dreamecho_local_author_echo_v1', providerCostUpperBound='0',
                     providerCostCurrency='USD', maxOutputTokens=4096, requestTimeoutMs=1000)
    for route in definition['routes']:
        route.update(knownFailureMaxAttempts=1, backupModelKeys=[], retryBackoffMs=0)
    for offer in definition['offers']:
        offer.update(label=dict(label), enabled=True, userSelectable=True, fixedDiamondUnits='0',
                     requiredModeKeys=[], quotaPolicyKeys=[offer['capability'] + '_synthetic_limits'])
    for mode in definition['modes']:
        mode.update(enabled=False, defaultTextOfferKey=None, defaultTtsOfferKey=None, textOfferKeys=[], ttsOfferKeys=[])
    definition['subscriptions'] = []
    definition['quotaPolicies'] = [
        {'key': capability + '_synthetic_limits', 'capability': capability, 'scope': 'account_offer',
         'modeKey': None, 'offerKey': next(value['key'] for value in definition['offers'] if value['capability'] == capability),
         'dailyHardLimit': 20, 'monthlyHardLimit': 100, 'dailyFreeLimit': 0, 'monthlyFreeLimit': 0}
        for capability in ('ugc_text', 'ugc_tags')
    ]
    return request


def identifier(kind: str) -> str:
    if not re.fullmatch('[a-z][a-z0-9]*', kind):
        raise ValueError('canonical identifier kind required')
    value = base64.b32encode(secrets.token_bytes(16)).decode().rstrip('=')
    value = value.translate(str.maketrans('ABCDEFGHIJKLMNOPQRSTUVWXYZ234567', '0123456789abcdefghjkmnpqrstvwxyz'))
    return 'de_' + kind + '_' + value


def development_ports(player: int, runtime: int, with_studio: bool, studio: int, with_operator: bool = False, operator: int = 8082) -> tuple[int, ...]:
    if with_operator and not with_studio:
        raise ValueError('--with-operator requires the separate --with-studio pair')
    ports = (player, runtime, studio) if with_studio else (player, runtime)
    if with_operator:
        ports += (operator,)
    if any(not 1024 <= port <= 65535 for port in ports) or len(set(ports)) != len(ports):
        raise ValueError('Separate unprivileged literal-loopback ports are required')
    return ports


def development_accounts_hash(player: dict, author: dict | None, operator: dict | None = None) -> str:
    import rfc8785
    value = player
    if author is not None:
        if (author.get('principalId') == player.get('principalId') or
            author.get('membershipId') == player.get('membershipId') or
            any(author.get(key) != player.get(key) for key in ('tenantId', 'region', 'expiresAt'))):
            raise ValueError('Independent AUTHOR with original expiry required')
        value = {'kind': 'dreamecho.development.accounts.v1', 'player': player, 'author': author}
    if operator is not None:
        if (author is None or
            operator.get('principalId') in (player.get('principalId'), author.get('principalId')) or
            operator.get('membershipId') in (player.get('membershipId'), author.get('membershipId')) or
            any(operator.get(key) != player.get(key) for key in ('tenantId', 'region', 'expiresAt'))):
            raise ValueError('Independent OPERATOR with original expiry and AUTHOR required')
        value = {'kind': 'dreamecho.development.accounts.v2', 'player': player, 'author': author, 'operator': operator}
    return 'sha256:' + hashlib.sha256(rfc8785.dumps(value)).hexdigest()


def seed_private_playtest_assignment(scratch: str, child: subprocess.Popen,
                                    player: dict, author: dict, core_login: str,
                                    configuration_hash: str, operator: dict | None = None) -> None:
    """The owned disposable controller seeds one immutable metadata assignment.

    Core has already initialized both real accounts. Core alone initializes the
    private participant witnesses using their genuine Subjects; this controller
    neither reads a JWT nor supplies a foreign business scope to an application.
    """
    import psycopg
    if (not author or development_accounts_hash(player, author, operator) != configuration_hash or
        not re.fullmatch(r'dreamecho_d1_dev_login_[0-9a-f]{32}', core_login)):
        raise RuntimeError('Exact owned development pair required')
    deadline = time.monotonic() + 8
    with psycopg.connect(scratch, autocommit=True) as db:
        database = db.execute('SELECT current_database()').fetchone()[0]
        if not re.fullmatch(r'dreamecho_d1_dev_[0-9a-f]{32}', database):
            raise RuntimeError('Owned fresh database required for pair metadata')
        while True:
            if child.poll() is not None:
                raise RuntimeError('Core stopped before fixed pair initialization')
            ready = True
            for account, role_name in ((player, 'PLAYER'), (author, 'AUTHOR')):
                row = db.execute('''SELECT count(*)=1
                    FROM dreamecho_identity.session_controls c
                    JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)
                    JOIN dreamecho_operations.authority_continuity a USING(tenant_id,principal_id,region)
                    WHERE c.tenant_id=%s AND c.principal_id=%s AND c.region=%s
                    AND c.active AND c.session_epoch=%s AND c.authorization_version=%s
                    AND m.membership_id=%s AND m.role_name=%s
                    AND m.authorization_version=c.authorization_version
                    AND m.valid_until=%s::timestamptz AND m.valid_until>clock_timestamp()
                    AND a.generation=1 AND a.ready AND a.old_writer_fenced
                    AND a.proof_hash IS NOT NULL AND a.history_scope_hash IS NOT NULL
                    AND a.dispatch_budget_scope_hash IS NOT NULL
                    AND a.proof_expires_at=%s::timestamptz AND a.proof_expires_at>clock_timestamp()''',
                    (account['tenantId'], account['principalId'], account['region'],
                     account['sessionEpoch'], account['authorizationVersion'],
                     account['membershipId'], role_name, account['expiresAt'], account['expiresAt'])).fetchone()
                ready = ready and bool(row and row[0])
            if ready:
                break
            if time.monotonic() >= deadline:
                raise RuntimeError('Actual paired account initialization deadline exceeded')
            time.sleep(0.05)
        marker = db.execute('''SELECT consumed_at IS NOT NULL AND account_hash=%s
            FROM public.dreamecho_development_bootstrap WHERE singleton''', (configuration_hash,)).fetchone()
        if not marker or marker[0] is not True:
            raise RuntimeError('Original consumed bootstrap does not match this pair')
        with db.transaction():
            db.execute('SET LOCAL ROLE dreamecho_migration_owner')
            db.execute('''INSERT INTO dreamecho_identity.playtest_pair_assignments(
                tenant_id,region,author_principal_id,viewer_principal_id,
                author_membership_id,viewer_membership_id,core_login,configuration_hash)
                VALUES(%s,%s,%s,%s,%s,%s,%s,%s)''',
                (player['tenantId'], player['region'], author['principalId'], player['principalId'],
                 author['membershipId'], player['membershipId'], core_login, configuration_hash))


def port_available(port: int) -> bool:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as probe:
        try:
            probe.bind(('127.0.0.1', port))
            return True
        except OSError:
            return False


def wait_port(child: subprocess.Popen, port: int, seconds: float) -> None:
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        if child.poll() is not None:
            raise RuntimeError('owned service refused startup; inspect its redacted log')
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as probe:
            if probe.connect_ex(('127.0.0.1', port)) == 0:
                return
        time.sleep(0.1)
    raise RuntimeError('owned service startup deadline exceeded')


def start_child(command: list[str], environment: dict[str, str], log: Path):
    stream = log.open('wb')
    try:
        child = subprocess.Popen(command, cwd=ROOT, env=environment, stdin=subprocess.DEVNULL,
                                 stdout=stream, stderr=subprocess.STDOUT,
                                 creationflags=subprocess.CREATE_NO_WINDOW if os.name == 'nt' else 0)
        return child, stream
    except BaseException:
        stream.close()
        raise


def api_call(base: str, token: str, path: str, body=None, key: str | None = None,
             *, method: str | None = None, if_match: str | None = None):
    headers = {'Authorization': 'Bearer ' + token}
    data = None
    if body is not None:
        headers['Content-Type'] = 'application/json'
        data = json.dumps(body, ensure_ascii=False, separators=(',', ':')).encode()
    if key:
        headers['Idempotency-Key'] = key
    if if_match:
        headers['If-Match'] = if_match
    with verification_transport(method or ('POST' if data is not None else 'GET'), path, 'api'):
        try:
            with urlopen(Request(base + path, data=data, headers=headers, method=method), timeout=10) as response:
                return json.load(response)
        except HTTPError as error:
            try:
                problem=json.loads(error.read(65536))
            except (ValueError,UnicodeError):
                problem={}
            raise VerificationFailure(path,error.code,str(problem.get('errorCode',''))) from None


def read_bootstrap(base: str) -> dict:
    with verification_transport('GET', '/', 'player-bootstrap'):
        with urlopen(base + '/', timeout=5) as response:
            page = response.read(1048577).decode('utf-8')
    found = re.search(r'window\.__DREAMECHO_DEVELOPMENT__=(\{.*?\});</script>', page)
    if not found:
        raise RuntimeError('memory bootstrap unavailable')
    bootstrap = json.loads(found.group(1))
    return bootstrap


def read_studio_bootstrap(base: str) -> dict:
    with verification_transport('GET', '/', 'studio-bootstrap'):
        with urlopen(base + '/', timeout=5) as response:
            page = response.read(1048577).decode('utf-8')
    found = re.search(r'window\.__DREAMECHO_STUDIO_DEVELOPMENT__=(\{.*?\});</script>', page)
    if not found:
        raise RuntimeError('AUTHOR memory bootstrap unavailable')
    value = json.loads(found.group(1))
    if set(value) != {'kind', 'principalId', 'sessionEpoch', 'accessToken'} or value['kind'] != 'authoring':
        raise RuntimeError('AUTHOR memory bootstrap shape denied')
    return value


def read_operations_bootstrap(base: str) -> dict:
    with verification_transport('GET', '/', 'operations-bootstrap'):
        with urlopen(base + '/', timeout=5) as response:
            page = response.read(1048577).decode('utf-8')
    found = re.search(r'window\.__DREAMECHO_STUDIO_DEVELOPMENT__=(\{.*?\});</script>', page)
    if not found:
        raise RuntimeError('OPERATOR memory bootstrap unavailable')
    value = json.loads(found.group(1))
    if set(value) != {'kind', 'principalId', 'sessionEpoch', 'accessToken'} or value['kind'] != 'operations':
        raise RuntimeError('OPERATOR memory bootstrap shape denied')
    return value


def verify_role_denial(base: str, token: str, path: str, *, method: str,
                       key: str | None = None, if_match: str | None = None) -> None:
    # Authentication precedes body validation. An early 403 can close urllib's
    # connection before its separate body send; this probe needs no body.
    try:
        api_call(base, token, path, key=key, method=method, if_match=if_match)
    except VerificationFailure as error:
        if error.status != 403 or error.code != 'DREAMECHO_IDENTITY_FORBIDDEN':
            raise
    else:
        raise RuntimeError('Independent role boundary accepted the wrong workspace')


def verify_studio(player_base: str, studio_base: str, scratch: str) -> dict:
    """Exercise the real AUTHOR API; no runtime fixture or database mock."""
    import psycopg, rfc8785
    player, author = read_bootstrap(player_base), read_studio_bootstrap(studio_base)
    if player['principalId'] == author['principalId']:
        raise RuntimeError('AUTHOR and PLAYER were not separated')
    with verification_transport('GET', '/_dreamecho/development/open-player-preview', 'studio-player-preview'):
        with urlopen(studio_base + '/_dreamecho/development/open-player-preview', timeout=5) as navigation:
            preview_url = navigation.geturl()
            preview_html = navigation.read(1048577)
            preview_headers = navigation.headers
    if (preview_url != player_base + '/_dreamecho/development/player-preview' or
        len(preview_html) > 1048576 or
        preview_headers.get('Cross-Origin-Opener-Policy') != 'same-origin' or
        player['accessToken'].encode() in preview_html or author['accessToken'].encode() in preview_html or
        b'window.__DREAMECHO_DEVELOPMENT__=' in preview_html or
        b'window.__DREAMECHO_STUDIO_DEVELOPMENT__=' in preview_html):
        raise RuntimeError('Public preview navigation disclosed a session or used another Player target')
    token = author['accessToken']
    definition = json.loads((ROOT / 'contracts/examples/accepted/ContentDraftPackage.json').read_text('utf-8'))['definition']
    request = {'definition': definition, 'locale': 'en-US'}
    key = uuid.uuid4().hex
    fingerprint = 'sha256:' + hashlib.sha256(rfc8785.dumps({'kind':'dreamecho.content.package.create.v1','request':request})).hexdigest()
    wallet_before = api_call(player_base, player['accessToken'], '/api/dreamecho/v1/wallets/current')
    with psycopg.connect(scratch) as db:
        before = db.execute('''SELECT (SELECT count(*) FROM dreamecho_world.events),
            (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations)''').fetchone()
    package = api_call(studio_base, token, '/api/dreamecho/v1/content-packages', request, key)
    snapshot = api_call(studio_base, token, '/api/dreamecho/v1/content-packages/' + package['packageId'])
    recovered = api_call(studio_base, token, '/api/dreamecho/v1/content-package-creation-read-queries',
                         {'idempotencyKey':key,'requestFingerprint':fingerprint})
    if (package['status'] != 'draft' or package['revision'] != 1 or package['definition'] != definition or
        snapshot != {'availability':'available','package':package,'locale':'en-US'} or recovered['kind'] != 'located' or
        recovered['snapshot'] != snapshot or recovered['receipt']['idempotencyKey'] != key or
        recovered['receipt']['requestFingerprint'] != fingerprint):
        raise RuntimeError('Original AUTHOR snapshot or receipt binding differs')
    draft_path = '/api/dreamecho/v1/content-packages/' + package['packageId'] + '/draft'
    initial_head = api_call(studio_base, token, draft_path)
    second_request = {'definition':dict(definition,title=definition['title']+' · revision two'),'locale':'en-US'}
    update_key = uuid.uuid4().hex
    update_fingerprint = 'sha256:' + hashlib.sha256(rfc8785.dumps({
        'kind':'dreamecho.content.package.update.v1','packageId':package['packageId'],
        'ifMatch':package['etag'],'request':second_request})).hexdigest()
    second = api_call(studio_base, token, draft_path, second_request, update_key,method='PUT',if_match=package['etag'])
    third_request = {'definition':dict(definition,title=definition['title']+' · revision three'),'locale':'en-US'}
    third = api_call(studio_base, token, draft_path, third_request, uuid.uuid4().hex,method='PUT',if_match=second['receipt']['metadata']['etag'])
    original_update = api_call(studio_base, token, '/api/dreamecho/v1/content-draft-update-read-queries',
        {'packageId':package['packageId'],'idempotencyKey':update_key,'requestFingerprint':update_fingerprint})
    replay = api_call(studio_base, token, draft_path, second_request, update_key,method='PUT',if_match=package['etag'])
    head = api_call(studio_base, token, draft_path)
    history = api_call(studio_base, token, '/api/dreamecho/v1/content-draft-revision-read-queries',
        {'packageId':package['packageId'],'revision':2})
    if (initial_head['metadata']['revision'] != 1 or third['receipt']['metadata']['revision'] != 3 or
        second != replay or second != original_update or second['snapshot'] != history or
        head['metadata']['revision'] != 3 or history['definition'] != second_request['definition'] or
        api_call(studio_base,token,'/api/dreamecho/v1/content-packages/'+package['packageId']) != snapshot):
        raise RuntimeError('Revision editing replaced an original receipt or moved the head backwards')
    try:
        api_call(studio_base,token,draft_path,second_request,uuid.uuid4().hex,method='PUT',if_match=package['etag'])
    except VerificationFailure as error:
        if error.status != 412 or error.code != 'DREAMECHO_CONTENT_ETAG_CONFLICT': raise
    else:
        raise RuntimeError('A stale second-window edit silently overwrote the current head')
    # Role denials are confirmed over actual HTTP before business object lookup.
    denied = 0
    for base, credential, path, method, write_key in (
        (player_base, player['accessToken'], '/api/dreamecho/v1/content-packages', 'POST', uuid.uuid4().hex),
        (player_base, player['accessToken'], '/api/dreamecho/v1/content-packages/'+package['packageId'], 'GET', None),
        (player_base, player['accessToken'], '/api/dreamecho/v1/content-package-creation-read-queries', 'POST', None),
        (studio_base, token, '/api/dreamecho/v1/wallets/current', 'GET', None)):
        verify_role_denial(base, credential, path, method=method, key=write_key)
        denied += 1
    for path, method, write_key, original_tag in (
        (draft_path,'GET',None,None),
        (draft_path,'PUT',uuid.uuid4().hex,head['metadata']['etag']),
        ('/api/dreamecho/v1/content-draft-revision-read-queries','POST',None,None),
        ('/api/dreamecho/v1/content-draft-update-read-queries','POST',None,None)):
        verify_role_denial(player_base, player['accessToken'], path, method=method,
                           key=write_key, if_match=original_tag)
        denied += 1
    with psycopg.connect(scratch) as db:
        after = db.execute('''SELECT (SELECT count(*) FROM dreamecho_world.events),
            (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations)''').fetchone()
    if before != after or wallet_before != api_call(player_base, player['accessToken'], '/api/dreamecho/v1/wallets/current'):
        raise RuntimeError('Private draft changed player state or dispatched a model')
    return {'status':'PASS','privateDraftOnly':True,'revision':1,'originalSnapshotMatched':True,
            'originalReceiptMatched':True,'wrongRoleDenials':denied,'worldAndDispatchUnchanged':True,'walletUnchanged':True,
            'revisionEditing':{'status':'PASS','headRevision':3,'originalUpdateRevision':2,'historyMatched':True,
                               'originalCreationUnchanged':True,'oldKeyReplayPreserved':True,'staleWriteRejected':True},
            'publicPreviewNavigation':{'status':'PASS','configuredTargetMatched':True,'bootstrapAbsent':True}}


def begin_turn(base: str):
    bootstrap=read_bootstrap(base)
    token = bootstrap['accessToken']
    capabilities = json.loads((ROOT / 'contracts/examples/accepted/ClientCapabilities.json').read_text('utf-8'))
    story = json.loads((ROOT / 'contracts/examples/accepted/D1DevelopmentStory.json').read_text('utf-8'))
    capabilities['renderers'] = ['static_2d']
    capabilities['supportedCueKinds'] = ['scene', 'dialogue', 'expression', 'gesture']
    capabilities['supportedFallbackSemanticIdentities'] = [story['compatibilityRequirements']['approvedFallbackSemanticIdentity']]
    world = api_call(base, token, '/api/dreamecho/v1/world-instances',
                     {'publishedContentVersion': bootstrap['contentHash'], 'locale': 'en-US',
                      'clientCapabilities': capabilities}, uuid.uuid4().hex)['instance']
    intent = {'type': 'say', 'text': 'Hello, Mira.'}
    action = {'branchId': world['rootBranchId'], 'intent': intent, 'expectedWorldRevision': world['revision']}
    quote = api_call(base, token, '/api/dreamecho/v1/action-quotes', {'action': action}, uuid.uuid4().hex)
    if quote['creditUnits'] != '1' or quote['reservesFunds'] is not False:
        raise RuntimeError('development quote differs from actual policy')
    accepted = api_call(base, token, '/api/dreamecho/v1/timeline-branches/' + world['rootBranchId'] + '/turns',
                        {'clientMessageId': identifier('clientmsg'), 'expectedWorldRevision': world['revision'],
                         'priceAcceptance': {'kind': 'quote', 'acceptedQuoteId': quote['quoteId']},
                         'intent': intent, 'locale': 'en-US'}, uuid.uuid4().hex)
    return capabilities,accepted


def verify_turn(base: str, scratch: str) -> dict:
    capabilities,accepted=begin_turn(base)
    return verify_accepted_turn(base,scratch,capabilities,accepted)


def verify_static_stage_fixture(plan: dict) -> dict:
    """Check the actual two-actor fixture's semantic output, not DB acceptance.

    The caller separately checks committed state, wallet and real PostgreSQL.
    This finite check ensures a dialogue-only result cannot pass as stage proof.
    """
    def refused():
        raise RuntimeError('development static stage differs from the approved finite fixture')

    cues = plan.get('orderedCues', [])
    kinds = plan.get('compatibilityRequirements', {}).get('requiredCueKinds', [])
    if len(cues) != 7 or len(kinds) != 4 or set(kinds) != {'scene','dialogue','expression','gesture'}:
        refused()
    if cues[0].get('type') != 'scene':
        refused()
    if [cue.get('sequence') for cue in cues] != list(range(7)) or len({cue.get('cueId') for cue in cues}) != 7:
        refused()
    actors = set()
    for page in range(2):
        expression, gesture, dialogue = cues[1+page*3:4+page*3]
        actor = dialogue.get('speakerCharacterId')
        if not actor or actor in actors or [c.get('type') for c in (expression,gesture,dialogue)] != ['expression','gesture','dialogue']:
            refused()
        actors.add(actor)
        if dialogue.get('approvedText') != 'Development fixture response.' or dialogue.get('durationMs') != 3000:
            refused()
        if any(cue.get('startOffsetMs') != page*3000 for cue in (expression,gesture,dialogue)):
            refused()
        for cue,kind,value in ((expression,'expression','smile'),(gesture,'gesture','nod')):
            if cue.get('characterId') != actor or cue.get('durationMs') != 0 or cue.get(kind) != value or type(cue.get('intensity')) is not int or cue['intensity'] != 67:
                refused()
    return {'expressionCues':2,'gestureCues':2,'dialoguePages':2,'sameOffsetDecorations':True}


def verify_accepted_turn(base: str,scratch: str,capabilities: dict,accepted: dict) -> dict:
    import psycopg
    token=read_bootstrap(base)['accessToken']
    deadline = time.monotonic() + 20
    while time.monotonic() < deadline:
        run = api_call(base, token, '/api/dreamecho/v1/runs/' + accepted['runId'])
        if run['result']['kind'] != 'pending':
            break
        time.sleep(0.2)
    else:
        raise RuntimeError('original turn remains unresolved; no resend attempted')
    if run['result']['kind'] != 'committed' or run['result']['receipt']['capturedUnits'] != '1':
        raise RuntimeError('original turn did not commit the expected fixture debit')
    presentation = api_call(base, token, '/api/dreamecho/v1/presentation-read-queries',
                            {'runId': accepted['runId'], 'clientCapabilities': capabilities})
    if presentation['kind'] != 'ready':
        raise RuntimeError('committed presentation is not currently authorized')
    dialogues = [cue for cue in presentation['plan']['orderedCues'] if cue['type'] == 'dialogue']
    if len(dialogues) != 2 or any(cue['approvedText'] != 'Development fixture response.' for cue in dialogues):
        raise RuntimeError('unexpected fixture actor presentation')
    stage = verify_static_stage_fixture(presentation['plan'])
    wallet = api_call(base, token, '/api/dreamecho/v1/wallets/current')
    if wallet['availableUnits'] != '99' or wallet['heldUnits'] != '0':
        raise RuntimeError('wallet does not match the committed fixture debit')
    with psycopg.connect(scratch) as db:
        calls = db.execute('SELECT count(*) FROM dreamecho_operations.dispatch_authorizations WHERE run_id=%s',
                           (accepted['runId'],)).fetchone()[0]
        events = db.execute('SELECT count(*) FROM dreamecho_world.events WHERE run_id=%s',
                            (accepted['runId'],)).fetchone()[0]
    if calls != 2 or events != 1:
        raise RuntimeError('provider dispatches or world writes were duplicated')
    return {'status': 'PASS', 'fixtureOnly': True, 'runStatus': 'committed', 'worldRevision': run['worldRevision'],
            'capturedUnits': '1', 'availableUnits': '99', 'heldUnits': '0', 'actorDialogues': 2,
            'providerDispatches': calls, 'worldEvents': events, 'staticStage':stage}


def verify_bootstrap_once(binary: Path, environment: dict[str,str], app_dsn: str, scratch: str, directory: Path) -> dict:
    import psycopg
    with psycopg.connect(scratch) as admin:
        before=admin.execute('SELECT count(*) FROM dreamecho_identity.principals').fetchone()[0]
    with psycopg.connect(app_dsn) as application:
        if not application.execute('SELECT consumed_at IS NOT NULL FROM public.dreamecho_development_bootstrap').fetchone()[0]:
            raise RuntimeError('fresh bootstrap was not durably consumed')
        try:
            application.execute('UPDATE public.dreamecho_development_bootstrap SET consumed_at=NULL')
        except psycopg.errors.CheckViolation:
            application.rollback()
        else:
            application.rollback()
            raise RuntimeError('application login could reset its bootstrap')
    fresh_again=dict(environment)
    fresh_again['DREAMECHO_DEVELOPMENT_STARTUP']='fresh'
    duplicate,log=start_child([str(binary)],fresh_again,directory/'replay-refusal.log')
    try:
        if duplicate.wait(timeout=10)!=2:
            raise RuntimeError('consumed attachment reopened')
    finally:
        if duplicate.poll() is None:
            duplicate.terminate()
            duplicate.wait(timeout=5)
        log.close()
    if 'development startup stage: single-use fresh attachment admission' not in (directory/'replay-refusal.log').read_text('utf-8'):
        raise RuntimeError('fresh replay was not rejected at its single-use admission boundary')
    with psycopg.connect(scratch) as admin:
        after=admin.execute('SELECT count(*) FROM dreamecho_identity.principals').fetchone()[0]
    if before!=after:
        raise RuntimeError('rejected restart seeded another identity')
    return {'status':'PASS','resetRejected':True,'restartRejected':True,'identityCountUnchanged':True}


def restart_owned_core(binary: Path,environment: dict[str,str],current,children: list,directory: Path,port: int,generation: int):
    child,log=current
    if child.poll() is None:
        child.terminate()
        try:
            child.wait(timeout=5)
        except subprocess.TimeoutExpired:
            child.kill()
            child.wait(timeout=5)
    log.close()
    resumed=dict(environment)
    resumed['DREAMECHO_DEVELOPMENT_STARTUP']='resume'
    resumed['DREAMECHO_DEVELOPMENT_WORKER_CLAIM_PAUSE_MS']='0'
    replacement=start_child([str(binary)],resumed,directory/f'core-resume-{generation}.log')
    children.append(replacement)
    wait_port(replacement[0],port,20)
    if studio := resumed.get('DREAMECHO_STUDIO_HTTP_ADDRESS'):
        wait_port(replacement[0],int(studio.rsplit(':',1)[1]),20)
    if operator := resumed.get('DREAMECHO_OPERATOR_HTTP_ADDRESS'):
        wait_port(replacement[0],int(operator.rsplit(':',1)[1]),20)
    return replacement,resumed


def enable_author_synthetic_fixture(binary: Path, environment: dict[str, str], current,
                                    children: list, directory: Path, status: dict,
                                    scratch: str, execution_dsn: str, discovery_dsn: str,
                                    author: dict, operator: dict, port: int, poll_ms: int = 500):
    """Two explicit phases on this launcher's newly created, receipt-bound DB.

    Policy publication uses the real OPERATOR API. The separate initialization
    command uses the actual Go configuration compiler and registered execution
    login. No subscription, wallet credit, user permission or old DB is changed.
    """
    import psycopg
    if not re.fullmatch(r'dreamecho_d1_dev_[0-9a-f]{32}', status['databaseName']):
        raise RuntimeError('fresh AUTHOR fixture ownership receipt required')
    with psycopg.connect(scratch) as db:
        actual = db.execute('SELECT current_database(),(SELECT oid FROM pg_database WHERE datname=current_database())').fetchone()
    if actual != (status['databaseName'], status['expectedDatabaseOid']):
        raise RuntimeError('AUTHOR fixture ownership identity changed')
    bootstrap = read_operations_bootstrap(status['operatorUrl'])
    if bootstrap['principalId'] != operator['principalId'] or bootstrap['sessionEpoch'] != operator['sessionEpoch']:
        raise RuntimeError('original OPERATOR required for synthetic policy publication')
    published = api_call(status['operatorUrl'], bootstrap['accessToken'],
                         '/api/dreamecho/v1/performance-policies',
                         author_synthetic_policy_request(), uuid.uuid4().hex)
    metadata = published['receipt']['metadata']
    del bootstrap
    child, stream = current
    if child.poll() is None:
        child.terminate()
        try:
            child.wait(timeout=5)
        except subprocess.TimeoutExpired:
            child.kill()
            child.wait(timeout=5)
    stream.close()
    enabled = dict(environment)
    enabled.update({'DREAMECHO_DEVELOPMENT_STARTUP': 'resume',
                    'DREAMECHO_DEVELOPMENT_AUTHOR_SYNTHETIC': '1',
                    'DREAMECHO_AUTHOR_EXECUTION_DATABASE_URL': execution_dsn,
                    'DREAMECHO_AUTHOR_EXECUTION_DISCOVERY_DATABASE_URL': discovery_dsn,
                    'DREAMECHO_AUTHOR_EXECUTION_SERVICE_KEY': 'local_author_synthetic_v1',
                    'DREAMECHO_AUTHOR_EXECUTION_POLL_MS': str(poll_ms)})
    initializer = start_child([str(binary), '--initialize-author-synthetic-fixture'],
                              enabled, directory / 'author-synthetic-initialize.log')
    children.append(initializer)
    if initializer[0].wait(timeout=30) != 0:
        raise RuntimeError('acknowledged synthetic service registration required')
    initializer[1].close()
    replacement, resumed = restart_owned_core(binary, enabled, current, children, directory, port, 1)
    author_bootstrap = read_studio_bootstrap(status['studioUrl'])
    if author_bootstrap['principalId'] != author['principalId'] or author_bootstrap['sessionEpoch'] != author['sessionEpoch']:
        raise RuntimeError('original AUTHOR required for synthetic availability')
    ready = api_call(status['studioUrl'], author_bootstrap['accessToken'],
                     '/api/dreamecho/v1/authoring-performance-generation-readiness')
    del author_bootstrap
    capabilities = ready['body']['capabilities']
    if ({value['capability'] for value in capabilities} != {'ugc_text', 'ugc_tags'} or
        any(not value['available'] or len(value['eligibleOffers']) != 1 or
            not value['eligibleOffers'][0]['availability']['available'] or
            value['eligibleOffers'][0]['availability']['executionKind'] != 'synthetic_fixture'
            for value in capabilities)):
        raise RuntimeError('actual registered synthetic offer readiness was not verified')
    status.update(coreRestartCount=1, authorSynthetic={
        'executionKind': 'synthetic_fixture', 'providerCalls': 0,
        'policyId': metadata['policyId'], 'policyRevision': metadata['revision'],
        'policyContentHash': metadata['contentHash'], 'readinessVerified': True,
        'creditsGranted': '0', 'subscriptionsGranted': 0})
    return replacement, resumed


def verify_worker_restart(base: str,scratch: str,binary: Path,environment: dict[str,str],current,children: list,directory: Path,port: int):
    import psycopg
    capabilities,accepted=begin_turn(base)
    original=api_call(base,read_bootstrap(base)['accessToken'],'/api/dreamecho/v1/runs/'+accepted['runId'])
    deadline=time.monotonic()+8
    while time.monotonic()<deadline:
        with psycopg.connect(scratch) as db:
            row=db.execute('''SELECT state,lease_generation,execution_fence,lease_until,
                (SELECT count(*) FROM dreamecho_operations.dispatch_authorizations d WHERE d.run_id=j.run_id)
                FROM dreamecho_operations.jobs j WHERE run_id=%s''',(accepted['runId'],)).fetchone()
        if row and row[0]=='LEASED' and row[1]==1 and row[4]==0:
            break
        time.sleep(0.05)
    else:
        raise RuntimeError('first zero-send worker lease not observed')
    with psycopg.connect(scratch) as db:
        identity_before=db.execute('''SELECT c.session_epoch,c.authorization_version,c.active,m.membership_id,m.authorization_version,m.valid_until
            FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)
            ORDER BY c.tenant_id,c.principal_id,c.region,m.role_name,m.membership_id''').fetchall()
        marker_before=db.execute('SELECT consumed_at,nonce_hash,account_hash,discovery_login,service_version FROM public.dreamecho_development_bootstrap').fetchone()
    # Only the exact child handle created by this launcher is stopped. Its lease
    # expires by real PostgreSQL time; the test does not edit lease/fence columns.
    current[0].terminate()
    current[0].wait(timeout=5)
    current[1].close()
    deadline=time.monotonic()+8
    while time.monotonic()<deadline:
        with psycopg.connect(scratch) as db:
            expired=db.execute('SELECT clock_timestamp()>=lease_until FROM dreamecho_operations.jobs WHERE run_id=%s',(accepted['runId'],)).fetchone()[0]
        if expired:
            break
        time.sleep(0.05)
    else:
        raise RuntimeError('original lease did not expire within the fixture budget')
    replacement,resumed=restart_owned_core(binary,environment,current,children,directory,port,1)
    report=verify_accepted_turn(base,scratch,capabilities,accepted)
    current_run=api_call(base,read_bootstrap(base)['accessToken'],'/api/dreamecho/v1/runs/'+accepted['runId'])
    with psycopg.connect(scratch) as db:
        job=db.execute('SELECT state,lease_generation,execution_fence FROM dreamecho_operations.jobs WHERE run_id=%s',(accepted['runId'],)).fetchone()
        identity_after=db.execute('''SELECT c.session_epoch,c.authorization_version,c.active,m.membership_id,m.authorization_version,m.valid_until
            FROM dreamecho_identity.session_controls c JOIN dreamecho_identity.memberships m USING(tenant_id,principal_id,region)
            ORDER BY c.tenant_id,c.principal_id,c.region,m.role_name,m.membership_id''').fetchall()
        marker_after=db.execute('SELECT consumed_at,nonce_hash,account_hash,discovery_login,service_version FROM public.dreamecho_development_bootstrap').fetchone()
        settlements=db.execute('SELECT count(*) FROM dreamecho_commerce.user_settlements WHERE run_id=%s',(accepted['runId'],)).fetchone()[0]
    if job!=('DONE',2,2) or settlements!=1 or identity_before!=identity_after or marker_before!=marker_after or current_run['commitKey']!=original['commitKey']:
        raise RuntimeError('resume changed original authorization, identity or business outcome')
    report.update(processRestart=True,zeroSendOldLease=True,leaseGeneration=2,executionFence=2,
                  originalCommitKeyPreserved=True,settlements=1,accountUnchanged=True,bootstrapUnchanged=True)
    return replacement,resumed,report


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--allow-fresh-development-database', action='store_true')
    parser.add_argument('--port', type=int, default=8080)
    parser.add_argument('--runtime-port', type=int, default=9090)
    parser.add_argument('--with-studio', action='store_true')
    parser.add_argument('--with-operator', action='store_true')
    parser.add_argument('--operator-port', type=int, default=8082)
    parser.add_argument('--with-private-playtest', action='store_true')
    parser.add_argument('--with-author-synthetic', action='store_true',
                        help='Explicit fresh-only local synthetic AUTHOR text/tags fixture; no paid provider')
    parser.add_argument('--author-poll-ms', type=int, default=None,
                        help='Explicit synthetic fixture discovery interval, 50..10000 ms; default 500')
    parser.add_argument('--studio-port', type=int, default=8081)
    parser.add_argument('--smoke-seconds', type=float, default=0)
    parser.add_argument('--verify-turn', action='store_true')
    parser.add_argument('--verify-worker-restart', action='store_true')
    parser.add_argument('--verify-studio', action='store_true')
    args = parser.parse_args()
    if not args.allow_fresh_development_database:
        parser.error('Explicit --allow-fresh-development-database is required')
    try:
        ports = development_ports(args.port, args.runtime_port, args.with_studio, args.studio_port, args.with_operator, args.operator_port)
    except ValueError as error:
        parser.error(str(error))
    if args.verify_studio and not args.with_studio:
        parser.error('--verify-studio requires the explicit --with-studio option')
    if args.with_private_playtest and not args.with_studio:
        parser.error('--with-private-playtest requires the separate --with-studio pair')
    if args.with_author_synthetic and (not args.with_studio or not args.with_operator):
        parser.error('--with-author-synthetic requires explicit --with-studio and --with-operator')
    if args.with_author_synthetic and args.verify_worker_restart:
        parser.error('Use separate fresh sessions for AUTHOR synthetic and legacy worker-restart probes')
    if args.author_poll_ms is not None and (not args.with_author_synthetic or not 50 <= args.author_poll_ms <= 10000):
        parser.error('--author-poll-ms requires --with-author-synthetic and a value 50..10000')
    if args.smoke_seconds < 0 or args.smoke_seconds > 86400:
        parser.error('smoke duration must be 0..86400 seconds')
    if args.verify_turn and args.verify_worker_restart:
        parser.error('Use separate fresh sessions for turn and worker-restart probes')
    if not all(port_available(p) for p in ports):
        parser.error('A requested port is already occupied; no other process will be stopped')
    import psycopg
    from psycopg import sql
    from psycopg.conninfo import conninfo_to_dict, make_conninfo
    admin_dsn = os.environ.get('DREAMECHO_DEVELOPMENT_ADMIN_DATABASE_URL') or os.environ.get('DREAMECHO_TEST_DATABASE_URL', '')
    options = conninfo_to_dict(admin_dsn)
    if options.get('host') not in ('127.0.0.1', '::1') or options.get('hostaddr', options.get('host')) not in ('127.0.0.1', '::1') or 'service' in options:
        parser.error('Explicit dedicated literal-loopback PostgreSQL admin environment is required')
    nonce = uuid.uuid4().hex
    database, role = session_names(nonce)
    discovery_role=discovery_name(nonce)
    author_execution_role, author_discovery_role = author_execution_names(nonce)
    role_password = secrets.token_urlsafe(32)
    discovery_password=secrets.token_urlsafe(32)
    author_execution_password, author_discovery_password = secrets.token_urlsafe(32), secrets.token_urlsafe(32)
    session_dir = plain_path(ROOT, ROOT / 'work/d1-dev-sessions' / nonce)
    session_dir.mkdir(parents=True, exist_ok=False)
    status_path = session_dir / 'status.json'
    status = {'mode': 'development-loopback', 'fixtureOnly': True, 'databaseName': database,
              'loginRole': role, 'discoveryLoginRole':discovery_role,'executionMode':'durable', 'url': f'http://127.0.0.1:{args.port}', 'status': 'STARTING'}
    if args.with_studio:
        status['studioUrl'] = f'http://127.0.0.1:{args.studio_port}'
    if args.with_operator:
        status['operatorUrl'] = f'http://127.0.0.1:{args.operator_port}'
    status_path.write_text(json.dumps(status, indent=2), 'utf-8')
    created_db = created_role = created_discovery = False
    created_author_execution = created_author_discovery = False
    database_oid = role_oid = discovery_oid = None
    author_execution_oid = author_discovery_oid = None
    children = []
    result = 1
    try:
        build_env = child_environment(dict(os.environ))
        binary = session_dir / ('dreamecho-core.exe' if os.name == 'nt' else 'dreamecho-core')
        with (session_dir / 'build.log').open('wb') as log:
            subprocess.run(['go', 'build', '-buildvcs=false', '-o', str(binary), './services/dreamecho-core/cmd/api'], cwd=ROOT,
                           env=build_env, stdout=log, stderr=subprocess.STDOUT, check=True, timeout=120)
            pnpm = shutil.which('pnpm')
            if not pnpm:
                raise RuntimeError('pinned pnpm is required')
            subprocess.run([pnpm, '--filter', '@dreamecho/player-web', 'build'], cwd=ROOT, env=build_env,
                           stdout=log, stderr=subprocess.STDOUT, check=True, timeout=120)
            if args.with_studio:
                subprocess.run([pnpm, '--filter', '@dreamecho/studio', 'build'], cwd=ROOT, env=build_env,
                               stdout=log, stderr=subprocess.STDOUT, check=True, timeout=120)
        with psycopg.connect(admin_dsn, autocommit=True) as admin:
            if admin.info.server_version < 170000:
                raise RuntimeError('PostgreSQL 17+ required')
            admin.execute(sql.SQL('CREATE DATABASE {}').format(sql.Identifier(database)))
            created_db = True
            database_oid = admin.execute('SELECT oid FROM pg_database WHERE datname=%s', (database,)).fetchone()[0]
        scratch = make_conninfo(admin_dsn, dbname=database, sslmode='disable')
        bootstrap_nonce = secrets.token_urlsafe(32)
        account={'tenantId':identifier('tenant'),'principalId':identifier('principal'),'region':'local-development',
                 'membershipId':identifier('membership'),'sessionEpoch':1,'authorizationVersion':1,
                 'expiresAt':(datetime.now(timezone.utc)+timedelta(hours=1)).isoformat().replace('+00:00','Z')}
        account_json=json.dumps(account,separators=(',',':'))
        author = dict(account, principalId=identifier('principal'), membershipId=identifier('membership')) if args.with_studio else None
        operator = dict(account, principalId=identifier('principal'), membershipId=identifier('membership')) if args.with_operator else None
        account_hash=development_accounts_hash(account, author, operator)
        with psycopg.connect(scratch) as db:
            plan = prepare_plan(db, ROOT)
            apply_migrations(db, ROOT, plan)
            db.execute(sql.SQL('CREATE ROLE {} LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD {}').format(sql.Identifier(role), sql.Literal(role_password)))
            created_role = True
            role_oid = db.execute('SELECT oid FROM pg_roles WHERE rolname=%s', (role,)).fetchone()[0]
            db.execute(sql.SQL('GRANT dreamecho_core TO {}').format(sql.Identifier(role)))
            db.execute(sql.SQL('CREATE ROLE {} LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD {}').format(sql.Identifier(discovery_role),sql.Literal(discovery_password)))
            created_discovery=True
            discovery_oid=db.execute('SELECT oid FROM pg_roles WHERE rolname=%s',(discovery_role,)).fetchone()[0]
            db.execute(sql.SQL('GRANT dreamecho_job_discovery TO {}').format(sql.Identifier(discovery_role)))
            if args.with_author_synthetic:
                for login, password, group in ((author_execution_role, author_execution_password, 'dreamecho_core'),
                                                (author_discovery_role, author_discovery_password, 'dreamecho_job_discovery')):
                    db.execute(sql.SQL('CREATE ROLE {} LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD {}').format(sql.Identifier(login), sql.Literal(password)))
                    oid = db.execute('SELECT oid FROM pg_roles WHERE rolname=%s', (login,)).fetchone()[0]
                    if login == author_execution_role:
                        created_author_execution, author_execution_oid = True, oid
                    else:
                        created_author_discovery, author_discovery_oid = True, oid
                    db.execute(sql.SQL('GRANT {} TO {}').format(sql.Identifier(group), sql.Identifier(login)))
            # This out-of-band, admin-owned row only proves one fresh local
            # attachment. It is separate from every business schema and API.
            attachment = db.execute('SELECT current_database(),(SELECT oid FROM pg_database WHERE datname=current_database()),pg_postmaster_start_time(),pg_is_in_recovery()').fetchone()
            db.execute('''CREATE TABLE public.dreamecho_development_bootstrap(
                singleton boolean PRIMARY KEY CHECK(singleton),database_name text NOT NULL,database_oid oid NOT NULL,
                postmaster_started_at timestamptz NOT NULL,nonce_hash text NOT NULL,consumed_at timestamptz,
                account_hash text NOT NULL,discovery_login text NOT NULL,service_version bigint NOT NULL CHECK(service_version=1))''')
            db.execute('''CREATE FUNCTION public.dreamecho_development_bootstrap_once() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
                BEGIN IF TG_OP<>'UPDATE' OR OLD.consumed_at IS NOT NULL OR NEW.consumed_at IS NULL OR
                (to_jsonb(NEW)-'consumed_at') IS DISTINCT FROM (to_jsonb(OLD)-'consumed_at') THEN
                RAISE EXCEPTION 'Fresh development bootstrap is single-use' USING ERRCODE='23514'; END IF; RETURN NEW; END $$''')
            db.execute('CREATE TRIGGER bootstrap_once BEFORE UPDATE OR DELETE ON public.dreamecho_development_bootstrap FOR EACH ROW EXECUTE FUNCTION public.dreamecho_development_bootstrap_once()')
            db.execute('REVOKE ALL ON public.dreamecho_development_bootstrap FROM PUBLIC,dreamecho_core,dreamecho_runtime')
            db.execute(sql.SQL('GRANT SELECT,UPDATE(consumed_at) ON public.dreamecho_development_bootstrap TO {}').format(sql.Identifier(role)))
            db.execute('INSERT INTO public.dreamecho_development_bootstrap VALUES(true,%s,%s,%s,%s,NULL,%s,%s,1)',
                       (attachment[0], attachment[1], attachment[2], 'sha256:' + hashlib.sha256(bootstrap_nonce.encode()).hexdigest(),account_hash,discovery_role))
            db.commit()
        app_dsn = make_conninfo(host=options['host'], port=options.get('port', '5432'), user=role,
                               password=role_password, dbname=database, sslmode='disable', connect_timeout='5')
        discovery_dsn=make_conninfo(host=options['host'],port=options.get('port','5432'),user=discovery_role,password=discovery_password,dbname=database,sslmode='disable',connect_timeout='5')
        author_execution_dsn = make_conninfo(host=options['host'], port=options.get('port', '5432'), user=author_execution_role, password=author_execution_password, dbname=database, sslmode='disable', connect_timeout='5')
        author_discovery_dsn = make_conninfo(host=options['host'], port=options.get('port', '5432'), user=author_discovery_role, password=author_discovery_password, dbname=database, sslmode='disable', connect_timeout='5')
        status.update(expectedDatabaseOid=database_oid,expectedLoginOid=role_oid,expectedDiscoveryOid=discovery_oid,accountExpiresAt=account['expiresAt'])
        if args.with_author_synthetic:
            status.update(authorExecutionLoginRole=author_execution_role, authorDiscoveryLoginRole=author_discovery_role,
                          expectedAuthorExecutionOid=author_execution_oid, expectedAuthorDiscoveryOid=author_discovery_oid)
        runtime_key, bearer = secrets.token_urlsafe(32), secrets.token_urlsafe(32)
        runtime_env = child_environment(dict(os.environ))
        runtime_env.update({'PYTHONPATH': str(ROOT / 'services/dreamecho-agent-runtime/src'),
                            'DREAMECHO_RUNTIME_MODE': 'development-loopback', 'DREAMECHO_RUNTIME_HOST': '127.0.0.1',
                            'DREAMECHO_RUNTIME_PORT': str(args.runtime_port), 'DREAMECHO_RUNTIME_HMAC_SECRET': runtime_key,
                            'DREAMECHO_RUNTIME_SERVICE_BEARER': bearer})
        runtime_child = start_child([sys.executable, '-m', 'dreamecho_agent_runtime'], runtime_env, session_dir / 'runtime.log')
        children.append(runtime_child)
        wait_port(runtime_child[0], args.runtime_port, 15)
        app_env = child_environment(dict(os.environ))
        app_env.update({'DREAMECHO_MODE': 'development-loopback', 'DREAMECHO_ROOT': str(ROOT),
                        'DREAMECHO_DATABASE_URL': app_dsn, 'DREAMECHO_HTTP_ADDRESS': f'127.0.0.1:{args.port}',
                        'DREAMECHO_JOB_DISCOVERY_DATABASE_URL':discovery_dsn,
                        'DREAMECHO_DEVELOPMENT_STARTUP':'fresh','DREAMECHO_DEVELOPMENT_ACCOUNT_JSON':account_json,
                        'DREAMECHO_RUNTIME_ENDPOINT': f'http://127.0.0.1:{args.runtime_port}/internal/dreamecho/v1/runtime-executions',
                        'DREAMECHO_RUNTIME_HMAC_SECRET': runtime_key, 'DREAMECHO_RUNTIME_SERVICE_BEARER': bearer,
                        'DREAMECHO_ISSUER_SECRET': secrets.token_urlsafe(32),
                        'DREAMECHO_CURSOR_KEY': base64.urlsafe_b64encode(secrets.token_bytes(32)).decode().rstrip('='),
                        'DREAMECHO_DEVELOPMENT_BOOTSTRAP_NONCE': bootstrap_nonce,
                        'DREAMECHO_DEVELOPMENT_ATTACHMENT_JSON': json.dumps({'databaseName': attachment[0],
                            'databaseOID': attachment[1], 'postmasterStartedAt': attachment[2].isoformat().replace('+00:00', 'Z'),
                            'inRecovery': attachment[3]})})
        if author is not None:
            app_env.update({'DREAMECHO_STUDIO_HTTP_ADDRESS':f'127.0.0.1:{args.studio_port}',
                            'DREAMECHO_DEVELOPMENT_AUTHOR_ACCOUNT_JSON':json.dumps(author,separators=(',',':'))})
        if operator is not None:
            app_env.update({'DREAMECHO_OPERATOR_HTTP_ADDRESS':f'127.0.0.1:{args.operator_port}',
                            'DREAMECHO_DEVELOPMENT_OPERATOR_ACCOUNT_JSON':json.dumps(operator,separators=(',',':'))})
        if args.with_private_playtest:
            app_env['DREAMECHO_PRIVATE_PLAYTEST'] = '1'
        if args.verify_worker_restart:
            app_env['DREAMECHO_DEVELOPMENT_WORKER_CLAIM_PAUSE_MS']='15000'
            app_env['DREAMECHO_DEVELOPMENT_WORKER_LEASE_MS']='2000'
        app_child = start_child([str(binary)], app_env, session_dir / 'core.log')
        children.append(app_child)
        if args.with_private_playtest:
            seed_private_playtest_assignment(scratch, app_child[0], account, author, role, account_hash, operator)
            status['privatePlaytestMode'] = 'fixed-development-pair'
        wait_port(app_child[0], args.port, 20)
        if args.with_studio:
            wait_port(app_child[0], args.studio_port, 20)
        if args.with_operator:
            wait_port(app_child[0], args.operator_port, 20)
            operator_bootstrap = read_operations_bootstrap(status['operatorUrl'])
            if (operator_bootstrap['principalId'] != operator['principalId'] or
                operator_bootstrap['sessionEpoch'] != operator['sessionEpoch']):
                raise RuntimeError('Original OPERATOR bootstrap mismatch')
            del operator_bootstrap
        if args.with_author_synthetic:
            app_child, app_env = enable_author_synthetic_fixture(binary, app_env, app_child, children, session_dir,
                status, scratch, author_execution_dsn, author_discovery_dsn, author, operator, args.port, args.author_poll_ms or 500)
        status.update(status='RUNNING', corePid=app_child[0].pid, runtimePid=runtime_child[0].pid)
        if args.verify_turn:
            status['turnVerification'] = verify_turn(status['url'], scratch)
            status['bootstrapVerification']=verify_bootstrap_once(binary,app_env,app_dsn,scratch,session_dir)
        if args.verify_worker_restart:
            app_child,app_env,status['workerRestartVerification']=verify_worker_restart(status['url'],scratch,binary,app_env,app_child,children,session_dir,args.port)
            status.update(corePid=app_child[0].pid,coreRestartCount=1)
            status['bootstrapVerification']=verify_bootstrap_once(binary,app_env,app_dsn,scratch,session_dir)
        if args.verify_studio:
            status['studioVerification'] = verify_studio(status['url'],status['studioUrl'],scratch)
        status_path.write_text(json.dumps(status, indent=2) + '\n', 'utf-8')
        print('DreamEcho fixture ready: ' + status['url'], flush=True)
        if args.with_studio:
            print('DreamEcho Studio AUTHOR fixture ready: ' + status['studioUrl'],flush=True)
        if args.with_operator:
            print('DreamEcho Studio OPERATOR fixture ready: ' + status['operatorUrl'],flush=True)
        print('Local status: ' + str(status_path), flush=True)
        if args.verify_turn:
            print('Actual HTTP + Core + Runtime + PostgreSQL turn verification: PASS; fixtureOnly=true.', flush=True)
        if args.verify_worker_restart:
            print('Actual owned Core process restart: original zero-send lease resumed at fence2, one settlement; PASS.',flush=True)
        deadline = time.monotonic() + args.smoke_seconds if args.smoke_seconds else None
        while deadline is None or time.monotonic() < deadline:
            if plain_path(ROOT, session_dir / 'stop.request').is_file():
                status['stopReason'] = 'owned-session-stop-request'
                break
            if runtime_child[0].poll() is not None:
                raise RuntimeError('owned Runtime stopped; no external call will be replayed')
            restart_request=plain_path(ROOT,session_dir/'restart.request')
            if restart_request.is_file() or app_child[0].poll() is not None:
                generation=status.get('coreRestartCount',0)+1
                if generation>3:
                    raise RuntimeError('bounded Core resume attempts exhausted')
                if restart_request.is_file():
                    restart_request.unlink()
                app_child,app_env=restart_owned_core(binary,app_env,app_child,children,session_dir,args.port,generation)
                status.update(corePid=app_child[0].pid,coreRestartCount=generation)
                status_path.write_text(json.dumps(status,indent=2)+'\n','utf-8')
            time.sleep(0.25)
        result = 0
    except KeyboardInterrupt:
        result = 0
    except Exception as error:
        status['failureClass'] = type(error).__name__
        if isinstance(error,VerificationFailure):
            status.update(failurePath=error.path,failureStatus=error.status,failureCode=error.code)
        if isinstance(error, VerificationTransportFailure):
            status.update(failureMethod=error.method, failurePath=error.path,
                          failureMarker=error.marker, failureTransportClass=error.transport_class)
        print('DreamEcho fresh local startup/verification refused. Inspect this session\'s redacted logs.', flush=True)
    finally:
        for child, stream in reversed(children):
            if child.poll() is None:
                child.terminate()
                try:
                    child.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    child.kill()
                    child.wait(timeout=5)
            stream.close()
        try:
            with psycopg.connect(admin_dsn, autocommit=True) as admin:
                if created_db:
                    current = admin.execute('SELECT oid FROM pg_database WHERE datname=%s', (database,)).fetchone()
                    if current and current[0] == database_oid:
                        admin.execute(sql.SQL('DROP DATABASE {} WITH (FORCE)').format(sql.Identifier(database)))
                        status['ownedDatabaseRemoved'] = True
                    elif current:
                        raise RuntimeError('database identity changed; cleanup refused')
                if created_role:
                    current = admin.execute('SELECT oid FROM pg_roles WHERE rolname=%s', (role,)).fetchone()
                    if current and current[0] == role_oid:
                        admin.execute(sql.SQL('DROP ROLE {}').format(sql.Identifier(role)))
                        status['ownedLoginRemoved'] = True
                    elif current:
                        raise RuntimeError('login identity changed; cleanup refused')
                if created_discovery:
                    current=admin.execute('SELECT oid FROM pg_roles WHERE rolname=%s',(discovery_role,)).fetchone()
                    if current and current[0]==discovery_oid:
                        admin.execute(sql.SQL('DROP ROLE {}').format(sql.Identifier(discovery_role)))
                        status['ownedDiscoveryLoginRemoved']=True
                    elif current:
                        raise RuntimeError('discovery login identity changed; cleanup refused')
                for created, login, expected_oid, marker in (
                    (created_author_execution, author_execution_role, author_execution_oid, 'ownedAuthorExecutionLoginRemoved'),
                    (created_author_discovery, author_discovery_role, author_discovery_oid, 'ownedAuthorDiscoveryLoginRemoved')):
                    if not created:
                        continue
                    current = admin.execute('SELECT oid FROM pg_roles WHERE rolname=%s', (login,)).fetchone()
                    if current and current[0] == expected_oid:
                        admin.execute(sql.SQL('DROP ROLE {}').format(sql.Identifier(login)))
                        status[marker] = True
                    elif current:
                        raise RuntimeError('AUTHOR service login identity changed; cleanup refused')
        except Exception as error:
            result=1
            status['cleanupFailureClass']=type(error).__name__
            print('Owned development fixture cleanup is pending; no differently identified resource was removed.',flush=True)
        status['status'] = 'STOPPED' if result == 0 else 'FAILED'
        status_path.write_text(json.dumps(status, indent=2) + '\n', 'utf-8')
    return result


if __name__ == '__main__':
    raise SystemExit(main())
