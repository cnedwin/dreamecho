"""Single ordered inventory used by both manifest generation and SQL execution."""
from pathlib import Path
import re
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from scripts.dreamecho_paths import plain_path


def canonical_migrations(root: Path) -> list[Path]:
    folder = plain_path(root, root / 'migrations')
    files = sorted(p for p in folder.rglob('*') if p.suffix.lower() == '.sql')
    if not files:
        raise ValueError('migration inventory is empty')
    for n, path in enumerate(files, 1):
        plain_path(root, path)
        if path.parent != folder or not re.fullmatch(rf'{n:04d}_[a-z][a-z0-9_]*\.sql', path.name):
            raise ValueError('unrecognized, nested or noncontiguous migration: ' + path.name)
    return files
