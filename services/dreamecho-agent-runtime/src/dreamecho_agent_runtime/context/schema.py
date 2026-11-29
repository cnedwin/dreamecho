"""Strict canonical contract validation. Schema resolution is always offline."""
from copy import deepcopy
import json
from pathlib import Path
from typing import Any

from jsonschema import Draft202012Validator, FormatChecker
from jsonschema.exceptions import SchemaError, ValidationError
from referencing import Registry
from referencing.exceptions import NoSuchResource, Unresolvable


class BoundaryViolation(ValueError):
    """Safe error code only: never include private input or validator messages."""


def _deny_remote(uri: str) -> Any:
    raise NoSuchResource(ref=uri)


class CanonicalValidator:
    """Validate complete canonical definitions, not a home-grown schema subset."""

    def __init__(self, schema_path: Path | str):
        self._configure(json.loads(Path(schema_path).read_text(encoding="utf-8")))

    @classmethod
    def from_document(cls, document: dict[str, Any]) -> "CanonicalValidator":
        instance = cls.__new__(cls)
        instance._configure(document)
        return instance

    def _configure(self, document: dict[str, Any]) -> None:
        self._schema = deepcopy(document)
        try:
            Draft202012Validator.check_schema(self._schema)
        except SchemaError:
            raise BoundaryViolation("invalid_schema") from None
        self._registry = Registry(retrieve=_deny_remote)

    def validate(self, definition: str, value: Any) -> None:
        if definition not in self._schema.get("$defs", {}):
            raise BoundaryViolation("unknown_contract")
        document = {**self._schema, "$ref": f"#/$defs/{definition}"}
        try:
            Draft202012Validator(document, registry=self._registry,
                                 format_checker=FormatChecker()).validate(value)
        except (ValidationError, Unresolvable):
            raise BoundaryViolation("schema_invalid") from None
