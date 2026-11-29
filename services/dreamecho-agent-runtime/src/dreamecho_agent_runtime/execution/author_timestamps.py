"""Exact RFC 3339 instants for AUTHOR authorization comparisons."""
from datetime import datetime
import re


_TIMESTAMP = re.compile(
    r"(?P<year>[0-9]{4})-(?P<month>[0-9]{2})-(?P<day>[0-9]{2})"
    r"[Tt](?P<hour>[0-9]{2}):(?P<minute>[0-9]{2}):(?P<second>[0-9]{2})"
    r"(?:\.(?P<fraction>[0-9]{1,9}))?(?P<zone>[Zz]|[+-][0-9]{2}:[0-9]{2})\Z"
)
_EPOCH = datetime(1970, 1, 1)


def timestamp_nanos(value: str) -> int:
    if not isinstance(value, str):
        raise ValueError("invalid timestamp")
    match = _TIMESTAMP.fullmatch(value)
    if match is None:
        raise ValueError("invalid timestamp")
    date = datetime(*(int(match.group(name)) for name in ("year", "month", "day", "hour", "minute", "second")))
    zone = match.group("zone")
    offset = 0
    if zone not in ("Z", "z"):
        hours, minutes = int(zone[1:3]), int(zone[4:6])
        if hours > 23 or minutes > 59:
            raise ValueError("invalid timestamp offset")
        offset = (hours * 60 + minutes) * 60 * (1 if zone[0] == "+" else -1)
    delta = date - _EPOCH
    fraction = (match.group("fraction") or "").ljust(9, "0")
    return (delta.days * 86400 + delta.seconds - offset) * 1_000_000_000 + int(fraction or "0")
