"""Filesystem boundaries for engineering tools; no symlinks/junctions as inputs."""
from pathlib import Path


def plain_path(root: Path, path: Path) -> Path:
    root = root.absolute()
    path = path.absolute()
    try:
        relative = path.relative_to(root)
    except ValueError as exc:
        raise ValueError('path escape outside project: ' + str(path)) from exc
    if '..' in relative.parts:
        raise ValueError('path escape through parent traversal: ' + str(path))
    current = root
    for part in relative.parts:
        current = current / part
        if current.is_symlink() or current.is_junction():
            raise ValueError('symbolic link/junction is not a canonical path: ' + str(current))
    if not path.resolve().is_relative_to(root.resolve()):
        raise ValueError('resolved path escape outside project: ' + str(path))
    return path
