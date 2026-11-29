"""Remove only the six exact, independently append-only workbench transfer definitions."""
from copy import deepcopy
import hashlib
import rfc8785
CONTENT_TRANSFER_DIGESTS={
 'ContentTransferSourceReferenceV1':'7e8a2c40bc3c932abd6b69cded4ad4ab13f0a17a7f269cf4a50e2a0f9f89035e',
 'ContentTransferPreservedFieldV1':'16506097071c5267d756f02dcc41361d8b00fc1267e3ac180e2850cb717a1b6c',
 'ContentTransferDiagnosticV1':'02eef5bf4660d413680ba1177a1c952d35d59c5a028326477040c69af7e03d1f',
 'ContentTransferReferenceBindingV1':'1be1caa1491e100f6a63f6fde1de8502c04daa10ecff9790fc87ab1e83b851a4',
 'ContentTransferSidecarV1':'5a78988ffcb2a5403d1c68ec215544428a7f8f6170c680db94c5a290ee1eeef9',
 'ContentTransferEnvelopeV1':'30619792d4b7d85895a6f526a95c03926aa60f6cdb017d6624807ebcd1362e28',
}
def restore_pre_content_transfer_definitions(definitions):
 result=deepcopy(definitions);present=set(CONTENT_TRANSFER_DIGESTS)&result.keys()
 if not present:return result
 if present!=set(CONTENT_TRANSFER_DIGESTS):raise AssertionError('partial transfer inventory')
 for name,digest in CONTENT_TRANSFER_DIGESTS.items():
  if hashlib.sha256(rfc8785.dumps(result[name])).hexdigest()!=digest:raise AssertionError('edited transfer definition '+name)
  del result[name]
 return result
