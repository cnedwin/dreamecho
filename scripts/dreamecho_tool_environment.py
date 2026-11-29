"""Pure credential projection shared by verification tools.

Callers own the exact entrypoint/argument authorization. This helper neither
launches a process nor interprets runner paths or database connection strings.
"""

_SAFE_VARIABLES = {'PATH', 'SYSTEMROOT', 'WINDIR', 'SYSTEMDRIVE', 'TEMP', 'TMP', 'TMPDIR',
                   'USERPROFILE', 'HOME', 'APPDATA', 'LOCALAPPDATA', 'COMSPEC', 'PATHEXT',
                   'NUMBER_OF_PROCESSORS', 'PROCESSOR_ARCHITECTURE', 'LANG', 'LC_ALL',
                   'LC_CTYPE', 'TZ', 'GOCACHE', 'GOMODCACHE', 'DREAMECHO_KOTLIN_JAVA_HOME',
                   'DREAMECHO_KOTLIN_CACHE', 'DREAMECHO_BUILD_TIMESTAMP'}


def child_environment(source: dict[str, str], *, allow_database: bool = False) -> dict[str, str]:
    clean = {key: value for key, value in source.items() if key.upper() in _SAFE_VARIABLES}
    clean['PYTHONUTF8'] = '1'
    if allow_database is True and 'DREAMECHO_TEST_DATABASE_URL' in source:
        clean['DREAMECHO_TEST_DATABASE_URL'] = source['DREAMECHO_TEST_DATABASE_URL']
    return clean
