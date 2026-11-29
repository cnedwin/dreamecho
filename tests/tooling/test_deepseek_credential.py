import importlib.util
import pathlib
import unittest
from unittest import mock

PATH = pathlib.Path(__file__).resolve().parents[2] / 'scripts' / 'dreamecho_deepseek_credential.py'
spec = importlib.util.spec_from_file_location('credential_tool', PATH)
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)

class CredentialTests(unittest.TestCase):
    def test_windows_manager_unicode_key_and_native_utf8_remain_readable(self):
        api=mock.Mock();store=m.WindowsCredentialStore(api=api)
        key='sk-synthetic-key-for-encoding-only'
        for encoded in (key.encode('utf-8'),key.encode('utf-16-le')):
            api.read.return_value=encoded
            self.assertEqual(store.read(),key)
        for encoded in ('other\x00secret'.encode('utf-16-le'),'sk-short'.encode('utf-16-le'),b's\x00k\x00-\x00\xff'):
            api.read.return_value=encoded
            with self.assertRaises(ValueError):store.read()

    def test_explicit_replacement_updates_only_the_fixed_existing_entry(self):
        api=mock.Mock();api.read.return_value=b'old-synthetic';api.write.return_value=True
        store=m.WindowsCredentialStore(api=api)
        store.write('new-synthetic',replace=True)
        api.write.assert_called_once_with(m.CREDENTIAL_REFERENCE,b'new-synthetic',1,2)
        api.read.return_value=None
        with self.assertRaises(ValueError):store.write('new-synthetic',replace=True)
        self.assertEqual(api.write.call_count,1)

    def test_replace_requires_hidden_interactive_input_and_never_prints_key(self):
        backend=mock.Mock()
        with mock.patch.object(m.sys.stdin,'isatty',return_value=True),mock.patch.object(m.sys.stderr,'isatty',return_value=True),mock.patch.object(m.getpass,'getpass',return_value='new-synthetic'),mock.patch.object(m,'WindowsCredentialStore',return_value=backend),mock.patch.object(m,'print') as output:
            self.assertEqual(m.main(['replace']),0)
        backend.write.assert_called_once_with('new-synthetic',replace=True)
        self.assertNotIn('new-synthetic',str(output.call_args_list))

    def test_resolver_accepts_only_exact_reference_and_nonempty_value(self):
        backend = mock.Mock()
        backend.read.return_value = 'synthetic-key'
        self.assertEqual(m.resolve_secret(m.CREDENTIAL_REFERENCE, backend=backend), 'synthetic-key')
        with self.assertRaises(ValueError): m.resolve_secret('other', backend=backend)
        backend.read.return_value = '  '
        with self.assertRaises(ValueError): m.resolve_secret(m.CREDENTIAL_REFERENCE, backend=backend)

    def test_setup_requires_tty_and_never_passes_secret_to_output(self):
        backend = mock.Mock()
        with mock.patch.object(m.sys.stdin, 'isatty', return_value=True), mock.patch.object(m.sys.stderr, 'isatty', return_value=True), mock.patch.object(m.getpass, 'getpass', return_value='synthetic-key'), mock.patch.object(m, 'WindowsCredentialStore', return_value=backend), mock.patch.object(m, 'print') as output:
            self.assertEqual(m.main(['setup']), 0)
        backend.write.assert_called_once_with('synthetic-key')
        self.assertNotIn('synthetic-key', str(output.call_args_list))
        with mock.patch.object(m.sys.stdin, 'isatty', return_value=False):
            self.assertNotEqual(m.main(['setup']), 0)

    def test_hidden_input_warning_and_write_error_do_not_expose_secret(self):
        with mock.patch.object(m.sys.stdin, 'isatty', return_value=True), mock.patch.object(m.sys.stderr, 'isatty', return_value=True), mock.patch.object(m, 'WindowsCredentialStore') as factory, mock.patch.object(m.getpass, 'getpass', side_effect=m.getpass.GetPassWarning()), mock.patch.object(m, 'print') as output:
            self.assertEqual(m.main(['setup']), 1)
            factory.return_value.write.assert_not_called()
        with mock.patch.object(m.sys.stdin, 'isatty', return_value=True), mock.patch.object(m.sys.stderr, 'isatty', return_value=True), mock.patch.object(m, 'WindowsCredentialStore') as factory, mock.patch.object(m.getpass, 'getpass', return_value='synthetic-key'), mock.patch.object(m, 'print') as output:
            factory.return_value.write.side_effect = OSError('synthetic-key')
            self.assertEqual(m.main(['setup']), 1)
            self.assertNotIn('synthetic-key', str(output.call_args_list))
    def test_store_uses_generic_current_user_credential_and_frees_read(self):
        api = mock.Mock()
        store = m.WindowsCredentialStore(api=api)
        api.write.return_value = True
        api.read.return_value = None
        store.write('synthetic-key')
        args = api.write.call_args.args
        self.assertEqual(args[0], m.CREDENTIAL_REFERENCE)
        self.assertEqual(args[1], b'synthetic-key')
        self.assertEqual(args[2:], (1, 2))
        api.read.return_value = b'synthetic-key'
        self.assertEqual(store.read(), 'synthetic-key')
        self.assertEqual(api.read.call_args_list, [mock.call(m.CREDENTIAL_REFERENCE, 1), mock.call(m.CREDENTIAL_REFERENCE, 1)])
        with self.assertRaises(ValueError): store.write('another-synthetic-key')
        self.assertEqual(api.write.call_count, 1)

    def test_missing_and_invalid_bytes_fail_closed(self):
        api = mock.Mock()
        store = m.WindowsCredentialStore(api=api)
        for value in (None, b'', b'\xff'):
            api.read.return_value = value
            with self.assertRaises(ValueError): store.read()
        for value in ('', '  ', 'x\x00y'):
            with self.assertRaises(ValueError): store.write(value)



class WindowsAPITests(unittest.TestCase):
    def test_winapi_read_and_write_use_fixed_blob_and_free(self):
        dll = mock.Mock()
        payload = (m.ctypes.c_ubyte * 13).from_buffer_copy(b'synthetic-key')
        record = m._CREDENTIAL(CredentialBlobSize=13, CredentialBlob=payload)
        record_ptr = m.ctypes.pointer(record)
        def read(target, kind, flags, out):
            m.ctypes.cast(out, m.ctypes.POINTER(m.ctypes.POINTER(m._CREDENTIAL)))[0] = record_ptr
            return True
        dll.CredReadW.side_effect = read
        dll.CredWriteW.return_value = True
        with mock.patch.object(m.os, 'name', 'nt'), mock.patch.object(m.ctypes, 'WinDLL', return_value=dll, create=True):
            api = m._WindowsAPI()
        self.assertEqual(api.read(m.CREDENTIAL_REFERENCE, 1), b'synthetic-key')
        dll.CredFree.assert_called_once()
        self.assertTrue(api.write(m.CREDENTIAL_REFERENCE, b'synthetic-key', 1, 2))
        dll.CredWriteW.assert_called_once()

if __name__ == '__main__': unittest.main()


