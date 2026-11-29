import type { GenerationProgressPayload, OperationIdentity, RunResult, StreamReadResult } from '../../dreamecho-sdk-typescript/generated/types.ts';

export type SessionCredentials = Readonly<{ principalId: string; sessionEpoch: number; accessToken: string }>;
export type SessionBinding = Readonly<{ principalId: string; sessionEpoch: number }>;
export type NetworkPort = Readonly<{ baseUrl: string; fetch: typeof globalThis.fetch; timeoutMs?: number }>;
/** Local binding before Core has allocated its operationId. It is never a wire OperationIdentity. */
export type LocalPendingIdentity = Readonly<Pick<OperationIdentity, 'ownerPrincipalId' | 'sessionEpoch' | 'payloadHash'> & {
  originalIdempotencyKey: OperationIdentity['idempotencyKey']; target: OperationIdentity['targetId'];
  operationType?: OperationIdentity['operationType']; clientMessageId?: string;
}>;
export type RunClientSnapshot = Readonly<{ runId: string; turnId: string; lastSequence: number; attempt: number; snapshotRequired: boolean; result: RunResult; progress?: GenerationProgressPayload; nextCursor?: string }>;

/** Narrow leaf ports keep stream transport independent of the public barrel. */
export interface SessionOwner {
  capture(): SessionBinding;
  assertCurrent(binding: SessionBinding): void;
  authorization(binding: SessionBinding): string;
  trackDisposal(binding: SessionBinding, dispose: () => void): () => void;
}
export interface RunStreamReducer {
  readonly snapshot: RunClientSnapshot;
  apply(read: StreamReadResult): RunClientSnapshot;
  requestSnapshot(): void;
  dispose(): void;
}
