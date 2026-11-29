"""Unittest evidence shared by offline and real-database test runners."""


def report_result(result) -> dict:
    failed = len(result.failures) + len(result.errors) + len(result.unexpectedSuccesses)
    partial = len(result.skipped) + len(result.expectedFailures)
    return {'status': 'FAIL' if failed or result.testsRun == 0 else 'PARTIAL' if partial else 'PASS',
            'testsRun': result.testsRun, 'failures': len(result.failures), 'errors': len(result.errors),
            'skipped': len(result.skipped), 'expectedFailures': len(result.expectedFailures),
            'unexpectedSuccesses': len(result.unexpectedSuccesses),
            'skippedCases': [{'test': test.id(), 'reason': reason} for test, reason in result.skipped]}
