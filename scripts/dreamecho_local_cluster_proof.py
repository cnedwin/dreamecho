"""Partial evidence checks for a future owned-cluster launcher.

Not an authorization mechanism: only a trusted launcher holding the original
child-process handle and private nonce can construct meaningful evidence. This
module does not create, start, stop, remove, or authorize a cluster.
"""
from dataclasses import dataclass
import json
import os
from pathlib import Path
import re
import stat

@dataclass(frozen=True)
class ClusterProof:
    work_root: Path
    cluster_root: Path
    data_directory: Path
    marker: Path
    nonce: str
    system_identifier: str
    process: object

def _plain_path(value):
    path = Path(value)
    if not path.is_absolute() or '..' in path.parts:
        raise ValueError('absolute non-traversing path required')
    for part in (path, *path.parents):
        metadata = os.lstat(part)
        if stat.S_ISLNK(metadata.st_mode) or getattr(metadata, 'st_file_attributes', 0) & 0x400:
            raise ValueError('links and reparse points refused')
    if path.resolve(strict=True) != path:
        raise ValueError('redirected path refused')
    return path

def verify_cluster_proof(proof, server_data_directory, server_system_identifier):
    try:
        root = _plain_path(proof.work_root)
        cluster = _plain_path(proof.cluster_root)
        data = _plain_path(proof.data_directory)
        marker = _plain_path(proof.marker)
        pid_file = _plain_path(data / 'postmaster.pid')
        server_data = _plain_path(server_data_directory)
        if cluster.parent != root or data.parent != cluster or marker != cluster/'owner.json' or server_data != data:
            raise ValueError('cluster directory identity mismatch')
        if not re.fullmatch(r'[0-9a-f]{64}',proof.nonce) or not re.fullmatch(r'[0-9]{1,20}',proof.system_identifier) or server_system_identifier != proof.system_identifier:
            raise ValueError('cluster system identity mismatch')
        if type(proof.process.pid) is not int or proof.process.pid < 1 or proof.process.poll() is not None:
            raise ValueError('owned process is not running')
        if marker.stat().st_size > 1024 or pid_file.stat().st_size > 4096:
            raise ValueError('cluster proof exceeds bounds')
        def unique(items):
            out = {}
            for k,v in items:
                if k in out: raise ValueError('duplicate marker key')
                out[k] = v
            return out
        marker_data = json.loads(marker.read_text(encoding='utf-8'), object_pairs_hook=unique)
        if marker_data != {'schemaVersion':1,'nonce':proof.nonce,'systemIdentifier':proof.system_identifier,'pid':proof.process.pid} or type(marker_data.get('pid')) is not int or type(marker_data.get('schemaVersion')) is not int:
            raise ValueError('cluster marker mismatch')
        if pid_file.read_text(encoding='utf-8').splitlines()[0] != str(proof.process.pid):
            raise ValueError('cluster process mismatch')
    except (OSError, UnicodeError, IndexError, TypeError, AttributeError, json.JSONDecodeError) as exc:
        raise ValueError('cluster proof unavailable') from exc
