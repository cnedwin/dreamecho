import {ImageVideoExecutionPanel,type ImageVideoExecutionPanelProps} from '../../../packages/dreamecho-ui/src/image-video-execution-panel.tsx';
/** Caller supplies the current saved editor projection and explicit input. */
export function StudioImageVideoPanel(props:ImageVideoExecutionPanelProps){
 if(props.client&&props.client.role!=='AUTHOR')throw Error('Creator media role mismatch');
 return <ImageVideoExecutionPanel {...props}/>;
}
