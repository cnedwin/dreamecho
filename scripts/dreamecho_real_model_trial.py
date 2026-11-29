"""Explicit local DeepSeek trial. Import does not read credentials or start I/O."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import sys
import threading

MAX_CALLS = 12
MAX_BYTES = 65536
MAX_TOKENS = 2048
RESERVED_CENTS = 4


class TrialBudget:
    def __init__(self, root, owner):
        self.root = Path(root).absolute()
        if not isinstance(owner, str) or not re.fullmatch(r'[0-9a-f]{64}', owner):
            raise ValueError('invalid owner marker')
        self.owner = owner

    @classmethod
    def initialize(cls, root, owner, max_calls=MAX_CALLS):
        if type(max_calls) is not int or not 1 <= max_calls <= MAX_CALLS:
            raise ValueError('invalid trial call limit')
        budget = cls(root, owner)
        root = Path(root).absolute()
        root.mkdir(mode=0o700)  # Must be new; never reinitialize an existing budget.
        (root / 'slots').mkdir(mode=0o700)
        (root / 'evidence').mkdir(mode=0o700)
        limits = json.dumps({'maxCalls': max_calls}, separators=(',', ':')).encode('ascii')
        marker = hashlib.sha256(owner.encode('ascii') + limits).hexdigest().encode('ascii')
        for path, content in ((root / 'limits.json', limits), (root / 'limits.required', marker)):
            with path.open('xb') as output:
                output.write(content)
                output.flush()
                os.fsync(output.fileno())
        # Publish ownership only after both limits files are durable. A partial
        # initialization cannot be mistaken for a usable legacy control.
        with (root / 'owner').open('x', encoding='ascii') as output:
            output.write(owner)
            output.flush()
            os.fsync(output.fileno())
        return budget

    def _limit(self):
        path, marker = self.root / 'limits.json', self.root / 'limits.required'
        if not path.exists() and not marker.exists() and not path.is_symlink() and not marker.is_symlink():
            return MAX_CALLS  # Legacy controls are read only and remain unchanged.
        if path.is_symlink() or marker.is_symlink() or not path.is_file() or not marker.is_file():
            raise ValueError('trial limits missing')
        raw = path.read_bytes()
        if len(raw) > 64 or marker.read_bytes() != hashlib.sha256(self.owner.encode('ascii') + raw).hexdigest().encode('ascii'):
            raise ValueError('trial limits corrupted')
        try:
            value = json.loads(raw)
        except (ValueError, UnicodeError):
            raise ValueError('trial limits invalid') from None
        if type(value) is not dict or set(value) != {'maxCalls'} or type(value['maxCalls']) is not int or not 1 <= value['maxCalls'] <= MAX_CALLS:
            raise ValueError('trial limits invalid')
        if raw != json.dumps(value, separators=(',', ':')).encode('ascii'):
            raise ValueError('trial limits invalid')
        return value['maxCalls']

    def _validate(self):
        if self.root.is_symlink() or not self.root.is_dir() or (self.root / 'slots').is_symlink():
            raise ValueError('invalid control directory')
        if (self.root / 'owner').is_symlink() or (self.root / 'owner').read_text(encoding='ascii') != self.owner:
            raise ValueError('invalid owner marker')
        if (self.root / 'evidence').is_symlink() or not (self.root / 'evidence').is_dir():
            raise ValueError('invalid evidence directory')
        if set(p.name for p in self.root.iterdir()) - {'owner', 'slots', 'evidence', 'lock', 'stopped', 'limits.json', 'limits.required'}:
            raise ValueError('invalid control directory')
        try:
            self._limit()
        except (ValueError, OSError):
            # Never recover a corrupt limit by silently falling back to legacy.
            try:
                with (self.root / 'stopped').open('xb') as output:
                    output.flush()
                    os.fsync(output.fileno())
            except FileExistsError:
                pass
            raise ValueError('trial limits invalid; stopped') from None
        slots = list((self.root / 'slots').iterdir())
        if any(p.is_symlink() or not p.is_file() or not re.fullmatch(r'(0[1-9]|1[0-2])', p.name) for p in slots):
            raise ValueError('invalid reservation')
        return slots

    def _locked(self, fn):
        self._validate()
        lock = self.root / 'lock'
        try:
            lock.mkdir()
        except FileExistsError:
            raise ValueError('trial busy or interrupted') from None
        try:
            return fn()
        finally:
            lock.rmdir()

    def reserve(self):
        def reserve_locked():
            slots = self._validate()
            if (self.root / 'stopped').exists() or len(slots) >= self._limit():
                raise ValueError('trial stopped or budget exhausted')
            if any(p.read_text(encoding='ascii') != 'complete' for p in slots):
                raise ValueError('unfinished reservation')
            slot = self.root / 'slots' / f'{len(slots) + 1:02d}'
            with slot.open('x', encoding='ascii') as output:
                output.write('reserved')
                output.flush()
                os.fsync(output.fileno())
            return slot.name
        return self._locked(reserve_locked)

    def complete(self, slot):
        def finish():
            path = self.root / 'slots' / slot
            if (self.root / 'stopped').exists() or path.read_text(encoding='ascii') != 'reserved':
                raise ValueError('trial stopped or reservation invalid')
            with path.open('w', encoding='ascii') as output:
                output.write('complete')
                output.flush()
                os.fsync(output.fileno())
        self._locked(finish)

    def fail(self, slot=None):
        # A permanent stop marker is safe even if another process currently owns the lock.
        self._validate()
        with (self.root / 'stopped').open('a', encoding='ascii') as output:
            output.flush()
            os.fsync(output.fileno())

    def evidence(self, slot, call_id, observation):
        self._validate()
        if not re.fullmatch(r'(0[1-9]|1[0-2])', slot) or not re.fullmatch(r'de_providercall_[A-Za-z0-9_-]{1,200}', call_id):
            raise ValueError('invalid evidence identity')
        observation = observation if isinstance(observation, dict) else {}
        result = {'providerCallId': call_id, 'source': 'runtime_transport_observation_unverified'}
        for key in ('state', 'outputState', 'providerRequestHash', 'providerResponseHash', 'httpStatus'):
            value = observation.get(key)
            if isinstance(value, (str, int)) and not isinstance(value, bool) and len(str(value)) <= 128:
                result[key] = value
        usage = observation.get('usage')
        if isinstance(usage, dict):
            result['usage'] = {k: v for k, v in usage.items() if k in ('kind', 'inputTokens', 'outputTokens', 'totalTokens', 'cachedInputTokens') and ((k == 'kind' and v in ('reported', 'absent')) or (k != 'kind' and type(v) is int and 0 <= v <= 1000000))}
        with (self.root / 'evidence' / (slot + '.json')).open('x', encoding='utf-8') as output:
            json.dump(result, output, separators=(',', ':'))
            output.flush()
            os.fsync(output.fileno())


def install_response_capture(provider, budget, active, response_contract='legacy_v1'):
    """Capture only direct model content before existing strict validation."""
    if response_contract not in ('legacy_v1', 'content_only_v2'):
        raise ValueError('invalid response contract')
    local = threading.local()
    original_call, original_response = provider._call, provider._response_value

    def response_value(raw):
        request = getattr(local, 'request', None)
        if request is None or len(active) != 1:
            raise ValueError('trial response identity unavailable')
        # Parse only to extract the explicitly allowed fields; never serialize the envelope.
        try:
            value = json.loads(raw)
            choice = value['choices'][0]
            content = choice['message']['content']
            if not isinstance(content, str):
                raise ValueError('trial content unavailable')
            call_id, request_hash = request.provider_call_id, request.runtime_request_hash
            if not re.fullmatch(r'de_providercall_[A-Za-z0-9_-]{1,200}', call_id) or not re.fullmatch(r'sha256:[0-9a-f]{64}', request_hash):
                raise ValueError('trial response identity invalid')
            slot = active[0]
            if not re.fullmatch(r'(0[1-9]|1[0-2])', slot):
                raise ValueError('trial reservation invalid')
            record = {'schemaVersion': '1', 'stage': 'before_strict_response_validation', 'responseContract': response_contract, 'providerCallId': call_id,
                      'runtimeRequestHash': request_hash, 'model': value.get('model') if value.get('model') == 'deepseek-flash' else 'unrecognized',
                      'finishReason': choice.get('finish_reason') if choice.get('finish_reason') in ('stop', 'length', 'tool_calls', 'content_filter', 'insufficient_system_resource', 'aborted') else 'unrecognized',
                      'content': content}
            usage = value.get('usage')
            if isinstance(usage, dict):
                record['usage'] = {k: v for k, v in usage.items() if k in ('prompt_tokens', 'completion_tokens', 'total_tokens', 'prompt_cache_hit_tokens', 'prompt_cache_miss_tokens') and type(v) is int and 0 <= v <= 1000000}
            output = json.dumps(record, ensure_ascii=False, separators=(',', ':')).encode('utf-8')
            if len(output) > 65536:
                raise ValueError('trial content size exceeded')
            budget._validate()
            with (budget.root / 'evidence' / (slot + '.content.json')).open('xb') as dest:
                dest.write(output)
                dest.flush()
                os.fsync(dest.fileno())
        except (ValueError, KeyError, IndexError, TypeError, UnicodeError):
            # Do not include raw response data in diagnostics or exception text.
            raise ValueError('trial response capture failed') from None
        return original_response(raw)

    def call(request, *args, **kwargs):
        local.request = request
        try:
            return original_call(request, *args, **kwargs)
        finally:
            del local.request
    provider._response_value = response_value
    provider._call = call


def make_provider_config(identity, max_tokens, response_contract='legacy_v1'):
    if not isinstance(identity, str) or not re.fullmatch(r'http-text:[0-9a-f]{64}', identity) or type(max_tokens) is not int or not 1 <= max_tokens <= MAX_TOKENS or response_contract not in ('legacy_v1', 'content_only_v2'):
        raise ValueError('invalid trial configuration')
    from dreamecho_agent_runtime.model_adapters.http_text import HttpTextConfig
    from scripts.dreamecho_deepseek_credential import CREDENTIAL_REFERENCE
    return HttpTextConfig(provider_identity=identity, endpoint='https://api.deepseek.com/chat/completions', model='deepseek-flash', credential_reference=CREDENTIAL_REFERENCE, max_output_tokens=max_tokens, timeout_seconds=30, max_request_bytes=MAX_BYTES, max_in_flight=1, response_contract=response_contract)


def serve(root, owner, identity, max_tokens, response_contract='legacy_v1'):
    provider = make_provider_config(identity, max_tokens, response_contract)
    from dreamecho_agent_runtime.context import CanonicalValidator
    from dreamecho_agent_runtime.execution.http_server import RuntimeHTTPConfig
    from dreamecho_agent_runtime.execution.live_local import create_live_local_server
    from scripts.dreamecho_deepseek_credential import resolve_secret
    budget = TrialBudget(root, owner)
    budget._validate()
    active = []
    def resolve(reference):
        slot = budget.reserve()
        active.append(slot)
        try:
            return resolve_secret(reference)
        except BaseException:
            budget.fail(slot)
            raise
    config = RuntimeHTTPConfig(host='127.0.0.1', port=0, mode='development-live-loopback', service_bearer='synthetic-service-bearer-token-32-bytes-minimum', authorization_hmac_key=b'synthetic-runtime-hmac-key-32-bytes-minimum', max_active_requests=1)
    validator = CanonicalValidator(Path(__file__).resolve().parents[1] / 'contracts/json-schema/dreamecho.schema.json')
    server = create_live_local_server(config=config, provider_config=provider, resolve_secret=resolve, validator=validator, enabled=True)
    observer = server.text_observer
    install_response_capture(observer._provider, budget, active, response_contract)
    original = observer.generate
    def guarded(request):
        try:
            result = original(request)
            if len(active) != 1:
                raise ValueError('reservation missing')
            budget.evidence(active[0], request.provider_call_id, observer.transport_observation(request.provider_call_id, request.runtime_request_hash))
            budget.complete(active.pop())
            return result
        except BaseException:
            budget.fail()
            if len(active) == 1:
                try:
                    budget.evidence(active[0], request.provider_call_id, observer.transport_observation(request.provider_call_id, request.runtime_request_hash))
                except Exception:
                    pass
            raise
    observer.generate = guarded
    print(server.server_port, flush=True)
    try:
        server.serve_forever(poll_interval=0.05)
    finally:
        server.server_close()


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('action', choices=('init', 'serve'))
    parser.add_argument('--control', required=True)
    parser.add_argument('--owner', required=True)
    parser.add_argument('--provider-identity')
    parser.add_argument('--max-tokens', type=int, default=MAX_TOKENS)
    parser.add_argument('--max-calls', type=int)
    parser.add_argument('--response-contract', choices=('legacy_v1', 'content_only_v2'), default='legacy_v1')
    args = parser.parse_args()
    try:
        if args.action == 'init':
            TrialBudget.initialize(args.control, args.owner, MAX_CALLS if args.max_calls is None else args.max_calls)
        else:
            if args.max_calls is not None:
                raise ValueError('call limit can only be set at initialization')
            serve(args.control, args.owner, args.provider_identity or '', args.max_tokens, args.response_contract)
    except BaseException:
        print('trial failed closed', file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main())
