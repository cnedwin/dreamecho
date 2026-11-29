"""Bounded media_job_json_v1 bridge, not a named vendor implementation.

One explicit generation POST or one read-only GET for a previously returned
opaque job. No URL follows, retry, route selection, billing or database access.
Missing configuration installs nothing. Core alone consumes distinct real calls
and records their supplier responsibility, including unknown/failed polls.
"""
from dataclasses import dataclass
from datetime import datetime, timezone
import base64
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
from urllib.parse import quote, urlsplit

from .http_text import _json

MAX_BYTES = 16 * 1024 * 1024
MAX_JSON_BYTES = 24 * 1024 * 1024
CAPABILITIES = frozenset(("story_image", "story_video", "ugc_image", "ugc_video"))


def _ascii(value, limit):
    return (isinstance(value, str) and 0 < len(value) <= limit and value == value.strip()
            and all(32 <= ord(c) < 127 for c in value))


class ImageVideoObservation(Exception):
    def __init__(self, state, reason):
        self.state, self.reason = state, reason
        super().__init__("image_video_" + state)


@dataclass(frozen=True, repr=False)
class HttpImageVideoConfig:
    provider_identity: str
    generation_endpoint: str
    poll_endpoint: str
    model: str
    provider_profile_key: str
    credential_reference: str
    capability: str
    timeout_seconds: float
    protocol: str = "media_job_json_v1"
    max_request_bytes: int = 262144
    max_response_bytes: int = MAX_JSON_BYTES
    max_in_flight: int = 2
    development_loopback: bool = False


class HttpImageVideoProvider:
    def __init__(self, config: HttpImageVideoConfig, *, resolve_secret: Callable[[str], str],
                 now=lambda: datetime.now(timezone.utc)):
        try:
            create, poll = urlsplit(config.generation_endpoint), urlsplit(config.poll_endpoint)
            try: local = ipaddress.ip_address(create.hostname or "").is_loopback
            except ValueError: local = False
            valid = (type(config) is HttpImageVideoConfig and config.protocol == "media_job_json_v1"
                     and re.fullmatch(r"http-media:[0-9a-f]{64}", config.provider_identity) is not None
                     and _ascii(config.generation_endpoint, 4096) and _ascii(config.poll_endpoint, 4096)
                     and _ascii(config.model, 256) and _ascii(config.credential_reference, 256)
                     and re.fullmatch(r"[a-z][a-z0-9_]{0,63}", config.provider_profile_key) is not None
                     and config.capability in CAPABILITIES and type(config.development_loopback) is bool
                     and create.hostname and create.port != 0 and create.path.startswith("/")
                     and create.path != "/" and not create.username and not create.password
                     and not create.query and not create.fragment
                     and (create.scheme == "https" or create.scheme == "http" and config.development_loopback and local)
                     and (not config.development_loopback or local)
                     and (create.scheme, create.hostname, create.port) == (poll.scheme, poll.hostname, poll.port)
                     and not poll.username and not poll.password and not poll.query and not poll.fragment
                     and poll.path.startswith("/") and poll.path != "/"
                     and type(config.timeout_seconds) in (int, float) and math.isfinite(config.timeout_seconds)
                     and 0 < config.timeout_seconds <= 120 and type(config.max_request_bytes) is int
                     and 1 <= config.max_request_bytes <= 262144 and type(config.max_response_bytes) is int
                     and 1 <= config.max_response_bytes <= MAX_JSON_BYTES and type(config.max_in_flight) is int
                     and 1 <= config.max_in_flight <= 4 and callable(resolve_secret) and callable(now))
        except (TypeError, ValueError, AttributeError): valid = False
        if not valid: raise ValueError("image_video_configuration_invalid")
        self.config, self.identity = config, config.provider_identity
        self.development_only = config.development_loopback
        self._create, self._poll, self._resolve, self._now = create, poll, resolve_secret, now
        self._slots = BoundedSemaphore(config.max_in_flight)

    def execute(self, request):
        auth, data = request["authorization"], request["input"]
        try:
            if (auth["providerIdentity"] != self.identity or auth["providerModelKey"] != self.config.model
                    or auth["providerProfileKey"] != self.config.provider_profile_key
                    or auth["capability"] != self.config.capability): raise ValueError()
            until = datetime.fromisoformat(auth["expiresAt"].replace("Z", "+00:00"))
            seconds = min(self.config.timeout_seconds, (until - self._now()).total_seconds())
            if seconds <= 0: raise ValueError()
            end = time.monotonic() + seconds
            mode = data["kind"]
            if mode == "generate":
                if set(data) != {"kind", "prompt", "parameters", "sourceHash", "outputRightsHash"}: raise ValueError()
                if not isinstance(data["prompt"], str) or not 0 < len(data["prompt"].encode()) <= 65536: raise ValueError()
                if any(re.fullmatch(r"sha256:[0-9a-f]{64}", data[key]) is None for key in ("sourceHash", "outputRightsHash")): raise ValueError()
                p = data["parameters"]
                if type(p) is not dict: raise ValueError()
                if self.config.capability.endswith("image"):
                    if (set(p) != {"kind", "width", "height"} or p["kind"] != "image"
                            or any(type(p[k]) is not int or not 256 <= p[k] <= 2048 or p[k] % 64 for k in ("width", "height"))): raise ValueError()
                else:
                    if (set(p) != {"kind", "width", "height", "durationMs", "framesPerSecond", "mimeType"}
                            or p["kind"] != "video" or type(p["width"]) is not int or not 256 <= p["width"] <= 1280 or p["width"] % 16
                            or type(p["height"]) is not int or not 256 <= p["height"] <= 720 or p["height"] % 16
                            or type(p["durationMs"]) is not int or not 1000 <= p["durationMs"] <= 8000
                            or type(p["framesPerSecond"]) is not int or p["framesPerSecond"] not in (24, 30)
                            or p["mimeType"] not in ("video/mp4", "video/webm")
                            or p["durationMs"] * p["framesPerSecond"] > 240000): raise ValueError()
                payload = {"schemaVersion": "1", "model": self.config.model, "capability": self.config.capability,
                           "input": {"prompt": data["prompt"], "sourceHash": data["sourceHash"]},
                           "parameters": data["parameters"], "outputRightsHash": data["outputRightsHash"]}
                body = json.dumps(payload, ensure_ascii=False, allow_nan=False, separators=(",", ":")).encode()
                if not 0 < len(body) <= self.config.max_request_bytes: raise ValueError()
                method, endpoint, path = "POST", self._create, self._create.path
            elif mode == "poll":
                if set(data) != {"kind", "jobId", "originalProviderCallId", "originalRequestHash"}: raise ValueError()
                if re.fullmatch(r"[A-Za-z0-9_-]{16,128}", data["jobId"]) is None: raise ValueError()
                method, endpoint, path, body = "GET", self._poll, self._poll.path.rstrip("/") + "/" + quote(data["jobId"], safe=""), None
            else: raise ValueError()
        except Exception: raise ImageVideoObservation("not_sent", "request_unavailable") from None
        if not self._slots.acquire(blocking=False): raise ImageVideoObservation("not_sent", "local_capacity_unavailable")
        done, cancelled, result = Event(), Event(), []

        def invoke():
            try: result.append((True, self._call(auth, data, method, endpoint, path, body, end, cancelled)))
            except BaseException as error: result.append((False, error))
            finally: self._slots.release(); done.set()
        try: Thread(target=invoke, name="dreamecho-media-bridge", daemon=True).start()
        except Exception:
            self._slots.release(); raise ImageVideoObservation("not_sent", "local_capacity_unavailable") from None
        if not done.wait(max(0, end - time.monotonic())):
            cancelled.set(); raise ImageVideoObservation("unknown", "deadline_elapsed")
        ok, value = result[0]
        if ok: return value
        if isinstance(value, ImageVideoObservation): raise value from None
        raise ImageVideoObservation("unknown", "transport_unavailable")

    def _call(self, auth, data, method, endpoint, path, body, end, cancelled):
        connection, response, sent = None, None, False
        raw = bytearray()

        def remaining():
            left = end - time.monotonic()
            if cancelled.is_set() or left <= 0: raise TimeoutError()
            return left
        try:
            secret = self._resolve(self.config.credential_reference)
            if not _ascii(secret, 8192): raise ValueError()
            cls = http.client.HTTPSConnection if endpoint.scheme == "https" else http.client.HTTPConnection
            options = {"timeout": remaining()}
            if cls is http.client.HTTPSConnection: options["context"] = ssl.create_default_context()
            connection = cls(endpoint.hostname, endpoint.port, **options)
            connection.connect(); remaining()
            headers = {"Accept": "application/json", "Authorization": "Bearer " + secret,
                       "Idempotency-Key": auth["providerIdempotencyKey"],
                       "X-DreamEcho-Provider-Call-Id": auth["providerCallId"]}
            if method == "POST": headers["Content-Type"] = "application/json"
            # Uncertain before the first HTTP socket write. There is no HTTP
            # status/parse/timeout shortcut to an independently known negative.
            sent = True; connection.sock.settimeout(remaining())
            connection.request(method, path, body=body, headers=headers)
            connection.sock.settimeout(remaining()); response = connection.getresponse()
            values = response.getheaders()
            if len(values) > 64 or sum(len(k) + len(v) for k, v in values) > 16384: raise ValueError()
            for name in ("content-type", "content-length", "content-encoding", "transfer-encoding"):
                if sum(1 for key, _ in values if key.lower() == name) > 1: raise ValueError()
            if (response.status != 200 or response.getheader("Content-Encoding", "identity").lower() != "identity"
                    or response.getheader("Content-Type", "").split(";")[0].strip().lower() != "application/json"): raise ValueError()
            length = response.getheader("Content-Length")
            if length is not None and (response.getheader("Transfer-Encoding") is not None or not length.isascii()
                                       or not length.isdigit() or not 0 < int(length) <= self.config.max_response_bytes): raise ValueError()
            while True:
                if connection.sock is not None: connection.sock.settimeout(remaining())
                else: remaining()
                block = response.read1(min(65536, self.config.max_response_bytes + 1 - len(raw)))
                if not block: break
                raw.extend(block)
                if len(raw) > self.config.max_response_bytes: raise ValueError()
            remaining()
            if not raw or length is not None and len(raw) != int(length): raise ValueError()
            value = _json(bytes(raw))
            if type(value) is not dict: raise ValueError()
            kind = value.get("kind")
            if kind == "accepted" and method == "POST":
                if set(value) != {"kind", "jobId"} or re.fullmatch(r"[A-Za-z0-9_-]{16,128}", value["jobId"]) is None: raise ValueError()
                return {"kind": "pending", "jobId": value["jobId"], "providerResponseHash": "sha256:" + hashlib.sha256(raw).hexdigest(), "providerResponseBytes": len(raw)}
            if kind == "pending" and method == "GET":
                if set(value) != {"kind", "jobId"} or value["jobId"] != data["jobId"]: raise ValueError()
                return {**value, "providerResponseHash": "sha256:" + hashlib.sha256(raw).hexdigest(), "providerResponseBytes": len(raw)}
            expected = {"kind", "mimeType", "bodyBase64"} | ({"jobId"} if method == "GET" else set())
            if kind != "complete" or set(value) != expected: raise ValueError()
            if method == "GET" and value["jobId"] != data["jobId"]: raise ValueError()
            allowed = ("image/png", "image/jpeg") if self.config.capability.endswith("image") else ("video/mp4", "video/webm")
            if value["mimeType"] not in allowed or not isinstance(value["bodyBase64"], str): raise ValueError()
            encoded = value["bodyBase64"]
            if len(encoded) > 4 * ((MAX_BYTES + 2) // 3): raise ValueError()
            decoded = base64.b64decode(encoded, validate=True)
            if not 0 < len(decoded) <= MAX_BYTES or base64.b64encode(decoded).decode() != encoded: raise ValueError()
            return {"kind": "complete", "jobId": data.get("jobId"), "mimeType": value["mimeType"],
                    "body": decoded, "contentHash": "sha256:" + hashlib.sha256(decoded).hexdigest(),
                    "providerResponseHash": "sha256:" + hashlib.sha256(raw).hexdigest(), "providerResponseBytes": len(raw)}
        except Exception:
            raise ImageVideoObservation("unknown" if sent else "not_sent", "transport_unavailable" if sent else "connection_unavailable") from None
        finally:
            for index in range(len(raw)): raw[index] = 0
            if response is not None: response.close()
            if connection is not None: connection.close()
