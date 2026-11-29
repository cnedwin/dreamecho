"""Local-only Windows Credential Manager entry for the DreamEcho DeepSeek test key.

Run `python scripts/dreamecho_deepseek_credential.py setup` in an interactive
Windows console. The resolver is deliberately not connected to any runtime.
"""
import argparse
import ctypes
from ctypes import wintypes
import getpass
import os
import re
import sys
import warnings

CREDENTIAL_REFERENCE = 'DreamEcho/DeepSeek/local-test/v1'
_GENERIC = 1
_LOCAL_MACHINE = 2  # Credential persistence within this user's logon credentials.

class _FILETIME(ctypes.Structure):
    _fields_ = [('low', wintypes.DWORD), ('high', wintypes.DWORD)]

class _CREDENTIAL(ctypes.Structure):
    _fields_ = [('Flags', wintypes.DWORD), ('Type', wintypes.DWORD),
                ('TargetName', wintypes.LPWSTR), ('Comment', wintypes.LPWSTR),
                ('LastWritten', _FILETIME), ('CredentialBlobSize', wintypes.DWORD),
                ('CredentialBlob', ctypes.POINTER(ctypes.c_ubyte)), ('Persist', wintypes.DWORD),
                ('AttributeCount', wintypes.DWORD), ('Attributes', ctypes.c_void_p),
                ('TargetAlias', wintypes.LPWSTR), ('UserName', wintypes.LPWSTR)]

class _WindowsAPI:
    def __init__(self):
        if os.name != 'nt':
            raise OSError('windows_required')
        self.dll = ctypes.WinDLL('Advapi32', use_last_error=True)
        self.dll.CredReadW.argtypes = [wintypes.LPCWSTR, wintypes.DWORD, wintypes.DWORD, ctypes.POINTER(ctypes.POINTER(_CREDENTIAL))]
        self.dll.CredReadW.restype = wintypes.BOOL
        self.dll.CredWriteW.argtypes = [ctypes.POINTER(_CREDENTIAL), wintypes.DWORD]
        self.dll.CredWriteW.restype = wintypes.BOOL
        self.dll.CredFree.argtypes = [ctypes.c_void_p]
        self.dll.CredFree.restype = None

    def read(self, target, kind):
        ptr = ctypes.POINTER(_CREDENTIAL)()
        if not self.dll.CredReadW(target, kind, 0, ctypes.byref(ptr)):
            if ctypes.get_last_error() == 1168:
                return None
            raise OSError('credential_read_failed')
        try:
            return ctypes.string_at(ptr.contents.CredentialBlob, ptr.contents.CredentialBlobSize)
        finally:
            self.dll.CredFree(ptr)

    def write(self, target, blob, kind, persistence):
        buffer = (ctypes.c_ubyte * len(blob)).from_buffer_copy(blob)
        credential = _CREDENTIAL(Type=kind, TargetName=target, CredentialBlobSize=len(blob),
                                 CredentialBlob=buffer, Persist=persistence, UserName='DreamEcho local test')
        try:
            return bool(self.dll.CredWriteW(ctypes.byref(credential), 0))
        finally:
            ctypes.memset(buffer, 0, len(blob))

class WindowsCredentialStore:
    def __init__(self, api=None):
        self.api = api if api is not None else _WindowsAPI()

    def read(self):
        blob = self.api.read(CREDENTIAL_REFERENCE, _GENERIC)
        try:
            value = blob.decode('utf-8') if blob is not None else ''
            # Windows Credential Manager's editor stores ASCII API keys as
            # UTF-16LE. Accept only its exact interleaved-zero key shape;
            # malformed blobs and arbitrary embedded NULs still fail closed.
            if '\x00' in value and blob and len(blob) % 2 == 0 and all(v == 0 for v in blob[1::2]):
                candidate = blob.decode('utf-16-le')
                if not re.fullmatch(r'sk-[A-Za-z0-9_-]{16,253}', candidate):
                    raise ValueError('credential_unavailable')
                value = candidate
        except UnicodeError:
            raise ValueError('credential_unavailable') from None
        if not value.strip() or '\x00' in value:
            raise ValueError('credential_unavailable')
        return value

    def write(self, value, *, replace=False):
        if not isinstance(value, str) or not value.strip() or '\x00' in value:
            raise ValueError('credential_invalid')
        blob = value.encode('utf-8')
        if len(blob) > 2560:
            raise ValueError('credential_invalid')
        existing = self.api.read(CREDENTIAL_REFERENCE, _GENERIC)
        if replace is True and existing is None:
            raise ValueError('credential_replacement_requires_existing_entry')
        if replace is not True and existing is not None:
            raise ValueError('credential_already_exists')
        if not self.api.write(CREDENTIAL_REFERENCE, blob, _GENERIC, _LOCAL_MACHINE):
            raise OSError('credential_write_failed')

def resolve_secret(reference, *, backend=None):
    if reference != CREDENTIAL_REFERENCE:
        raise ValueError('credential_reference_invalid')
    value = (backend if backend is not None else WindowsCredentialStore()).read()
    if not isinstance(value, str) or not value.strip() or '\x00' in value:
        raise ValueError('credential_unavailable')
    return value

def main(argv=None):
    parser = argparse.ArgumentParser(description='Save a separate DreamEcho local test credential.', epilog='Existing targets are rejected, but concurrent modification of the same target is not atomically prevented.')
    parser.add_argument('action', choices=['setup', 'replace'])
    args = parser.parse_args(argv)
    if not sys.stdin.isatty() or not sys.stderr.isatty():
        print('Interactive console required.', file=sys.stderr)
        return 1
    try:
        store = WindowsCredentialStore()
        # getpass warns when echo-free input cannot be guaranteed: reject it.
        with warnings.catch_warnings():
            warnings.simplefilter('error', getpass.GetPassWarning)
            value = getpass.getpass('DeepSeek test key: ')
        if args.action == 'replace':
            store.write(value, replace=True)
        else:
            store.write(value)
    except (ValueError, OSError, EOFError, KeyboardInterrupt, getpass.GetPassWarning):
        print('Credential was not saved; verify the console and whether the test credential already exists.', file=sys.stderr)
        return 1
    print('DreamEcho local test credential saved.')
    return 0

if __name__ == '__main__':
    sys.exit(main())

