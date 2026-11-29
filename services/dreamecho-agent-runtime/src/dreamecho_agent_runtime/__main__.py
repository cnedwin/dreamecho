"""Explicitly configured internal Runtime service entry point."""
from .execution.http_server import main

raise SystemExit(main())
