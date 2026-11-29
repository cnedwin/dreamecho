import type {DreamEchoCharacterImportFormat} from './character-import-preview.ts';
/** Collection supplies local data, never business authority, target identity or permission to publish. */
export interface CharacterSourceCollector{
 readonly key:string;
 readonly sourceKind:'owned_export'|'authorized_export';
 collect(signal:AbortSignal):Promise<Readonly<{format:DreamEchoCharacterImportFormat;label:string;bytes:Uint8Array}>>;
}
