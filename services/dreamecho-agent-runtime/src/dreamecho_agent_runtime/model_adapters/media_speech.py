"""One bounded configured speech HTTP call. No retries, URLs from users or billing.

The installed speech_json_v1 endpoint accepts model/input/voice/response_format
and returns actual audio bytes. An endpoint lacking that explicit deployment
protocol is not admitted. This module does not install any provider by default.
"""
from dataclasses import dataclass
from datetime import datetime, timezone
import hashlib
import http.client
import ipaddress
import json
import math
import re
import ssl
from threading import BoundedSemaphore, Event, Thread
import time
from typing import Callable
from urllib.parse import urlsplit


MAX_MEDIA_BYTES = 16 * 1024 * 1024


@dataclass(frozen=True, repr=False)
class HttpSpeechConfig:
    provider_identity: str
    endpoint: str
    model: str
    provider_profile_key: str
    credential_reference: str
    timeout_seconds: float
    protocol: str = "speech_json_v1"
    max_request_bytes: int = 262144
    max_response_bytes: int = MAX_MEDIA_BYTES
    max_in_flight: int = 4
    development_loopback: bool = False


def _ascii(value, limit):
    return isinstance(value, str) and 0 < len(value) <= limit and value == value.strip() and all(32 <= ord(c) < 127 for c in value)


class SpeechObservation(Exception):
    def __init__(self, state, reason):
        self.state, self.reason = state, reason
        super().__init__("speech_" + state)


class HttpSpeechProvider:
    media_transport_supported = True

    def __init__(self, config: HttpSpeechConfig, *, resolve_secret: Callable[[str], str], now=lambda: datetime.now(timezone.utc)):
        try:
            parsed = urlsplit(config.endpoint)
            try: local = ipaddress.ip_address(parsed.hostname or "").is_loopback
            except ValueError: local = False
            valid = (type(config) is HttpSpeechConfig and config.protocol == "speech_json_v1"
                     and re.fullmatch(r"http-speech:[0-9a-f]{64}", config.provider_identity) is not None
                     and _ascii(config.endpoint, 4096) and _ascii(config.model, 256) and re.fullmatch(r"[a-z][a-z0-9_]{0,63}", config.provider_profile_key) is not None and _ascii(config.credential_reference, 256)
                     and not parsed.username and not parsed.password and not parsed.query and not parsed.fragment
                     and parsed.hostname and parsed.port != 0 and (parsed.scheme == "https" or parsed.scheme == "http" and config.development_loopback and local)
                     and (not config.development_loopback or local) and type(config.development_loopback) is bool
                     and type(config.max_request_bytes) is int and 1 <= config.max_request_bytes <= 262144
                     and type(config.max_response_bytes) is int and 1 <= config.max_response_bytes <= MAX_MEDIA_BYTES
                     and type(config.max_in_flight) is int and 1 <= config.max_in_flight <= 16
                     and type(config.timeout_seconds) in (int, float) and math.isfinite(config.timeout_seconds)
                     and 0 < config.timeout_seconds <= 120 and callable(resolve_secret) and callable(now))
        except (ValueError, TypeError, AttributeError): valid = False
        if not valid: raise ValueError("speech_configuration_invalid")
        self.config, self.identity, self.development_only = config, config.provider_identity, config.development_loopback
        self._url, self._resolve, self._now = parsed, resolve_secret, now
        self._slots = BoundedSemaphore(config.max_in_flight)

    def generate(self, request):
        auth, value = request["authorization"], request["input"]
        try:
            if auth["providerModelKey"] != self.config.model or auth["providerProfileKey"] != self.config.provider_profile_key:
                raise ValueError()
            deadline = datetime.fromisoformat(auth["expiresAt"].replace("Z", "+00:00"))
            seconds = min(self.config.timeout_seconds, (deadline - self._now()).total_seconds())
            end = time.monotonic() + seconds
            if seconds <= 0 or value["mimeType"] not in ("audio/mpeg", "audio/wav") or not _ascii(value["voiceKey"], 256): raise ValueError()
            body = json.dumps({"model": self.config.model, "input": value["text"], "voice": value["voiceKey"],
                               "response_format": "wav" if value["mimeType"] == "audio/wav" else "mp3", "stream": False},
                              ensure_ascii=False, allow_nan=False, separators=(",", ":")).encode()
            if not 0 < len(body) <= self.config.max_request_bytes: raise ValueError()
        except Exception: raise SpeechObservation("not_sent", "request_unavailable") from None
        if not self._slots.acquire(blocking=False): raise SpeechObservation("not_sent", "local_capacity_unavailable")
        done, cancelled, result = Event(), Event(), []

        def invoke():
            try: result.append((True, self._call(auth, value, body, end, cancelled)))
            except BaseException as error: result.append((False, error))
            finally: self._slots.release(); done.set()
        try: Thread(target=invoke, name="dreamecho-http-speech", daemon=True).start()
        except Exception:
            self._slots.release(); raise SpeechObservation("not_sent", "local_capacity_unavailable") from None
        if not done.wait(max(0, end - time.monotonic())):
            cancelled.set(); raise SpeechObservation("unknown", "deadline_elapsed")
        ok, value = result[0]
        if ok: return value
        if isinstance(value, SpeechObservation): raise value from None
        raise SpeechObservation("unknown", "transport_unavailable")

    def _call(self, auth, value, body, end, cancelled):
        connection, response, sent = None, None, False
        raw = bytearray()

        def remaining():
            left = end - time.monotonic()
            if cancelled.is_set() or left <= 0: raise TimeoutError()
            return left
        try:
            secret = self._resolve(self.config.credential_reference)
            if not _ascii(secret, 8192): raise ValueError()
            cls = http.client.HTTPSConnection if self._url.scheme == "https" else http.client.HTTPConnection
            kwargs = {"timeout": remaining()}
            if cls is http.client.HTTPSConnection: kwargs["context"] = ssl.create_default_context()
            connection = cls(self._url.hostname, self._url.port, **kwargs)
            connection.connect(); remaining()
            # Uncertain before the very first socket write. Status alone, EOF,
            # timeout and malformed audio cannot prove that no charge occurred.
            sent = True; connection.sock.settimeout(remaining())
            connection.request("POST", self._url.path or "/", body=body, headers={"Content-Type": "application/json",
                               "Accept": value["mimeType"], "Authorization": "Bearer " + secret,
                               "Idempotency-Key": auth["providerIdempotencyKey"], "X-DreamEcho-Provider-Call-Id": auth["providerCallId"]})
            connection.sock.settimeout(remaining()); response = connection.getresponse()
            headers = response.getheaders()
            if len(headers) > 64 or sum(len(k) + len(v) for k, v in headers) > 16384: raise ValueError()
            for name in ("content-type", "content-length", "content-encoding", "transfer-encoding"):
                if sum(1 for key, _ in headers if key.lower() == name) > 1: raise ValueError()
            if response.status != 200 or response.getheader("Content-Encoding", "identity").lower() != "identity": raise ValueError()
            if response.getheader("Content-Type", "").split(";")[0].strip().lower() != value["mimeType"]: raise ValueError()
            length = response.getheader("Content-Length")
            if length is not None and (response.getheader("Transfer-Encoding") is not None or not length.isascii() or not length.isdigit() or not 0 < int(length) <= self.config.max_response_bytes): raise ValueError()
            while True:
                if connection.sock is not None: connection.sock.settimeout(remaining())
                else: remaining()
                block = response.read1(min(65536, self.config.max_response_bytes + 1 - len(raw)))
                if not block: break
                raw.extend(block)
                if len(raw) > self.config.max_response_bytes: raise ValueError()
            remaining()
            if not raw or length is not None and len(raw) != int(length): raise ValueError()
            # Core independently validates actual WAV/MP3 structure and duration.
            return bytes(raw), "sha256:" + hashlib.sha256(raw).hexdigest()
        except Exception:
            raise SpeechObservation("unknown" if sent else "not_sent", "transport_unavailable" if sent else "connection_unavailable") from None
        finally:
            for index in range(len(raw)): raw[index] = 0
            if response is not None: response.close()
            if connection is not None: connection.close()
