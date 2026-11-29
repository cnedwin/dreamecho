"""Exact additive D0 quote inventory; no acceptance or execution declarations."""
QUOTE_DEFS = {
    'PerformanceRetailQuoteId', 'PerformanceVoiceGrantId',
    'PerformanceRetailQuoteTagV1', 'PerformanceEditorDraftKeyV1',
    'PerformanceTextParametersV1', 'PerformanceTagParametersV1',
    'PerformanceSpeechParametersV1', 'PerformanceImageParametersV1',
    'PerformanceVideoParametersV1', 'PerformanceVoiceCloneParametersV1',
    'PerformanceParameterSetV1', 'PerformanceEditorTargetV1',
    'PerformanceQuotePurposeV1', 'PerformanceRetailTaskV1',
    'CreatePerformanceRetailQuoteRequest', 'PerformanceRetailPriceV1',
    'PerformanceQuoteQuotaWindowV1', 'PerformanceQuoteQuotaSnapshotV1',
    'PerformanceQuoteEntitlementSnapshotV1', 'PerformanceRetailQuoteTermsV1',
    'PerformanceRetailQuoteMetadataV1', 'PerformanceRetailQuoteV1',
    'PerformanceRetailQuoteReceiptV1', 'PerformanceRetailQuoteWriteResultV1',
    'PerformanceRetailQuoteOriginalReadQueryV1', 'PerformanceRetailQuoteOriginalReadResultV1',
}
QUOTE_ERROR_CODES = [
    'DREAMECHO_PERFORMANCE_QUOTE_INVALID',
    'DREAMECHO_PERFORMANCE_QUOTE_REVIEW_REQUIRED',
    'DREAMECHO_PERFORMANCE_QUOTA_EXHAUSTED',
    'DREAMECHO_PERFORMANCE_QUOTA_CONFIGURATION_UNSUPPORTED',
    'DREAMECHO_PERFORMANCE_EXECUTION_NOT_CONFIGURED',
]
QUOTE_OPERATIONS = [
    ('performance-quotes', 'post', 'createPerformanceRetailQuote', 'PLAYER', 'CreatePerformanceRetailQuoteRequest', 'PerformanceRetailQuoteWriteResultV1', '201'),
    ('performance-quote-original-read-queries', 'post', 'readOriginalPerformanceRetailQuote', 'PLAYER', 'PerformanceRetailQuoteOriginalReadQueryV1', 'PerformanceRetailQuoteOriginalReadResultV1', '200'),
    ('authoring-performance-quotes', 'post', 'createAuthoringPerformanceRetailQuote', 'AUTHOR', 'CreatePerformanceRetailQuoteRequest', 'PerformanceRetailQuoteWriteResultV1', '201'),
    ('authoring-performance-quote-original-read-queries', 'post', 'readOriginalAuthoringPerformanceRetailQuote', 'AUTHOR', 'PerformanceRetailQuoteOriginalReadQueryV1', 'PerformanceRetailQuoteOriginalReadResultV1', '200'),
    ('authoring-performance-account', 'get', 'getAuthoringPerformanceAccountState', 'AUTHOR', None, 'CustomerPerformanceAccountStateV1', '200'),
]
