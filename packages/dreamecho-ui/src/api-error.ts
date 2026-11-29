export class ApiError extends Error {
  performanceGenerationCode?:string;
  performanceQuoteCode?:string;
  performanceAccountCode?:string;
  playtestCode?:string;
  playtestDetails?:Readonly<Record<string,unknown>>;
  readonly kind: 'authentication' | 'forbidden' | 'conflict' | 'unavailable' | 'invalid_response' | 'rejected' | 'suppressed' | 'exhausted';
  readonly status: number | undefined;
  readonly errorCode: 'DREAMECHO_PROFILE_REVISION_CONFLICT' | 'DREAMECHO_PROFILE_FACT_NOT_ACTIVE' | undefined;
  constructor(kind: ApiError['kind'], message: string, status?: number, errorCode?: ApiError['errorCode']) { super(message); this.name='ApiError'; this.kind=kind; this.status=status; this.errorCode=errorCode; }
}
