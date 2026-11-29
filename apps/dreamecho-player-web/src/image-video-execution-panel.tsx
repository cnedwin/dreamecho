import {ImageVideoExecutionPanel,type ImageVideoExecutionPanelProps} from '../../../packages/dreamecho-ui/src/image-video-execution-panel.tsx';
/** Caller supplies only an actually committed delivery/cue source. */
export function PlayerImageVideoPanel(props:ImageVideoExecutionPanelProps){
 if(props.client&&props.client.role!=='PLAYER')throw Error('Player media role mismatch');
 const {authorInput,...playerProps}=props;
 if(authorInput!==undefined)throw Error('Player media cannot include an author instruction');
 return <ImageVideoExecutionPanel {...playerProps}/>;
}
