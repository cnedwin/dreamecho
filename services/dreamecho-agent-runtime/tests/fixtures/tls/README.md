These public, synthetic certificate/key fixtures exist only for local TLS admission tests.
The same self-signed certificate is a test CA, server, and client identity to keep the
test self-contained. Never deploy these fixtures or treat them as service credentials.
The test performs real TLS peer verification and rejects clients with no certificate.
