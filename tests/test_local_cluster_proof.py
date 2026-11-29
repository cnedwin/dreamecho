import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch
from scripts.dreamecho_local_cluster_proof import ClusterProof, verify_cluster_proof

class Process:
 pid=9123
 def poll(self): return None

class ClusterProofTests(unittest.TestCase):
 def setUp(self):
  self.tmp=tempfile.TemporaryDirectory(); self.addCleanup(self.tmp.cleanup)
  self.root=Path(self.tmp.name); self.cluster=self.root/'owned'; self.cluster.mkdir(); self.data=self.cluster/'data'; self.data.mkdir()
  self.marker=self.cluster/'owner.json'; self.nonce='a'*64
  self.marker.write_text(json.dumps({'schemaVersion':1,'nonce':self.nonce,'systemIdentifier':'12345','pid':9123}),encoding='utf-8')
  (self.data/'postmaster.pid').write_text('9123\n',encoding='utf-8')
  self.proof=ClusterProof(self.root,self.cluster,self.data,self.marker,self.nonce,'12345',Process())
 def check(self, data=None, identifier='12345'):
  verify_cluster_proof(self.proof, data or str(self.data), identifier)
 def test_matching_evidence(self): self.check()
 def test_missing_or_tampered_marker_rejected(self):
  for value in ('{}',json.dumps({'schemaVersion':1,'nonce':'b'*64,'systemIdentifier':'12345','pid':9123})):
   self.marker.write_text(value,encoding='utf-8')
   with self.assertRaises(ValueError): self.check()
  self.marker.unlink()
  with self.assertRaises(ValueError): self.check()
 def test_mismatched_system_or_directory_rejected(self):
  with self.assertRaises(ValueError): self.check(identifier='12346')
  with self.assertRaises(ValueError): self.check(data=str(self.root))
 def test_process_mismatch_or_exit_rejected(self):
  (self.data/'postmaster.pid').write_text('9124\n',encoding='utf-8')
  with self.assertRaises(ValueError): self.check()
  (self.data/'postmaster.pid').write_text('9123\n',encoding='utf-8')
  self.proof.process.poll=lambda: 1
  with self.assertRaises(ValueError): self.check()
 def test_linked_marker_rejected(self):
  target=self.cluster/'other'; target.write_text(self.marker.read_text(),encoding='utf-8'); self.marker.unlink()
  try: self.marker.symlink_to(target)
  except OSError: self.skipTest('symlinks unavailable')
  with self.assertRaises(ValueError): self.check()
 def test_windows_reparse_attribute_rejected_without_symlink_privilege(self):
  import os
  original=os.lstat
  def fake(path):
   result=original(path)
   if Path(path)==self.marker:
    class Reparse:
     st_mode=result.st_mode
     st_file_attributes=0x400
    return Reparse()
   return result
  with patch('scripts.dreamecho_local_cluster_proof.os.lstat',side_effect=fake):
   with self.assertRaises(ValueError): self.check()
