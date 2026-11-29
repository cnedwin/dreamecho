"""Explicit additive Runtime TEXT inventory, separate from every authoring inverse."""
import copy


RUNTIME_TEXT_DEFS = frozenset({
    'RuntimeTextUsageAbsentV1',
    'RuntimeTextUsageReportedV1',
    'RuntimeTextUsageObservationV1',
    'RuntimeTextTransportNotSentV1',
    'RuntimeTextTransportResponseV1',
    'RuntimeTextTransportUnknownV1',
    'RuntimeTextTransportObservationV1',
    'RuntimeTextExecutionObservationV1',
    'RuntimeTextExecutionResultV1',
})


def without_runtime_text_definitions(definitions):
    """Remove exactly the nine declared additions for an explicitly older baseline.

    This helper changes no retained definition. The R05 inverse deliberately does
    not call it: a post-Runtime, pre-R05 baseline must retain all nine types.
    """
    missing = RUNTIME_TEXT_DEFS - definitions.keys()
    if missing:
        raise AssertionError('missing declared Runtime TEXT definitions: ' + repr(sorted(missing)))
    return copy.deepcopy({name: body for name, body in definitions.items() if name not in RUNTIME_TEXT_DEFS})
