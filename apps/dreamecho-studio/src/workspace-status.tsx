import type {ReactNode} from 'react';

/** The reusable-character directory has its own facts; a selected world remains separate context. */
export function WorkspaceStatus({workspace,children}:{workspace:string;children:ReactNode}){
 if(workspace==='Character Library')return null;
 return <div className="workspace-status">{children}</div>;
}
