const studioEntryPath = '/_dreamecho/development/open-studio';

/** A fixed public navigation capability, separate from either session bootstrap. */
export function readStudioEntryHref(markers: readonly unknown[]): string | undefined {
  return markers.length === 1 && markers[0] === studioEntryPath ? studioEntryPath : undefined;
}
