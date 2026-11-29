export type PrivatePlaytestUiLocale='en-US'|'zh-CN';
export const playtestPlayerCatalog={
 choiceHeading:{en:'Choose an option',zh:'请选择'},choiceReview:{en:'Review the quote before confirming.',zh:'确认前请先核对报价。'},credits:{en:'credits',zh:'积分'},quoteReview:{en:'Core quote · no funds reserved yet',zh:'Core 报价 · 尚未预留资金'},cancelQuote:{en:'Cancel',zh:'取消'},confirmResponse:{en:'Confirm response',zh:'确认回复'},
 descriptor:{en:'Check playtest information',zh:'核验试演信息'},
 details:{en:'Playtest details',zh:'试演详情'},accessReady:{en:'Read access active.',zh:'读取访问有效。'},expiredContinue:{en:'Read access expired. Continue reading below to restore this story; no response is sent again.',zh:'读取期限已到。请使用下方续读按钮恢复原故事，不会重发回复。'},interfaceLanguage:{en:'Interface language',zh:'界面语言'},grantId:{en:'Grant ID',zh:'授权 ID'},contentHash:{en:'Content fingerprint',zh:'内容指纹'},worldId:{en:'World ID',zh:'世界 ID'},
 title:{en:'Private playtest',zh:'私有试演'},boundary:{en:'Your paired author granted one exact saved version. Entering creates one private world; it does not submit a story response.',zh:'配对作者授权了一个确切已保存版本。入场会创建一个私有世界，不会提交故事回复。'},disabled:{en:'Private playtest is waiting for the local safety checks.',zh:'私有试演正在等待本机安全验证。'},version:{en:'Granted revision',zh:'已授权版本'},open:{en:'Enter private playtest',zh:'进入私有试演'},inspect:{en:'Inspect original opening',zh:'核验原开局'},refresh:{en:'Refresh playtest access',zh:'刷新试演访问'},original:{en:'Original opening reference',zh:'原开局引用'},paste:{en:'Inspect a copied original reference',zh:'核验已复制的原操作引用'},invalid:{en:'Invalid original opening reference.',zh:'原开局引用格式无效。'},world:{en:'World created',zh:'世界已创建'},revision:{en:'Current revision',zh:'当前版本'},expires:{en:'Grant expires',zh:'授权截止'},noBody:{en:'Private scene',zh:'私有场景'},setting:{en:'Enter and submit a response to read the authorized scene.',zh:'入场并提交回复后，读取已授权场景。'},static:{en:'PRIVATE PLAYTEST · STATIC 2D',zh:'私有试演 · 静态二维舞台'},
 ready:{en:'Review this version before entering.',zh:'入场前请核对版本。'},checking:{en:'Checking current access…',zh:'正在核验当前访问…'},unavailable:{en:'This playtest body is unavailable. Original creation proof is retained.',zh:'试演正文当前不可用，原开局证明仍保留。'},launching:{en:'Submitting the original opening…',zh:'正在提交原开局…'},unknown:{en:'The original outcome is unresolved. Inspect it; another opening will not be sent.',zh:'原开局结果尚未确定。请核验原操作，系统不会再次开局。'},not_located:{en:'The original was not located. Keep checking; this is not proof of failure.',zh:'尚未找到原操作。请继续核验，这不能证明开局失败。'},opened:{en:'World creation confirmed. Access is limited by the current read leases.',zh:'世界创建已确认，正文访问受当前读取期限限制。'},expired:{en:'Read access expired. Refresh access to continue; your input is preserved.',zh:'读取期限已到，请刷新访问后继续。你的输入已保留。'},rejected:{en:'Core rejected this playtest request.',zh:'Core 拒绝了此试演请求。'},disposed:{en:'Session cleared.',zh:'会话已清除。'}
} as const;
export function playtestPlayerText(locale:PrivatePlaytestUiLocale,key:keyof typeof playtestPlayerCatalog):string{return playtestPlayerCatalog[key][locale==='zh-CN'?'zh':'en'];}

/** Finite UI resources. Unknown service text never becomes private-player copy. */
export const privateRuntimeStatusCatalog:Readonly<Record<string,string>>={
 'Development session connected. Enter the story to request an authorized world.':'开发会话已连接。请进入故事，读取已授权世界。',
 'Session disconnected. Private dialogue, queued operations and audio handles have been cleared.':'会话已断开，私有对白、本地操作和音频句柄已清除。',
 'Session expired. Private display, input and local operation references were cleared. Original operations remain in Core; reconnect to inspect them.':'会话已到期，私有展示、输入和本地操作引用已清除。原操作仍保存在 Core，重新连接后可核验。',
 'Refresh private playtest access before requesting a story response.':'请先刷新私有试演访问，再请求故事回复。',
 'Refresh private playtest access before confirming this response.':'请先刷新私有试演访问，再确认此回复。',
 'Enter an authorized world before submitting an intent.':'请先进入已授权世界，再提交故事动作。',
 'Inspect the original turn before another story action.':'请先核验原回合，再提交新的故事动作。',
 'Private source capabilities are unavailable.':'私测来源的演出能力当前不可用，请刷新访问。',
 'Private playtest access expired.':'私有试演访问已到期，请刷新访问。',
 'Checking the original quote…':'正在核验原报价…',
 'The original quote is still unresolved. Repeat your action to inspect it again; no new quote was requested.':'原报价尚未确定。再次操作只会核验原报价，不会申请新报价。',
 'Your original quote was recovered. Review it before submitting the original story action.':'已找到原报价，请核对后再提交原故事动作。',
 'The original quote identity could not be verified.':'无法验证原报价身份，请继续核验原操作。',
 'Core quote identity or action binding is invalid or expired.':'Core 报价身份或动作绑定无效，或报价已到期。',
 'Review this Core quote. No story action has been submitted.':'请核对 Core 报价，尚未提交故事动作。',
 'The quote was dismissed. A later action can request a new quote.':'报价已取消，之后可为新动作申请报价。',
 'The quote expired. Request a fresh quote.':'报价已到期，请申请新报价。',
 'The development host must install the Core-compatible turn fingerprint adapter before submission.':'提交前需要由开发主机配置与 Core 一致的回合指纹适配器。',
 'Invalid Core payload fingerprint.':'Core 请求指纹无效，未提交新的故事动作。',
 'The original outcome is unknown. Inspect it without resubmitting.':'原操作结果未知，请核验原操作，不要再次提交。',
 'The original acknowledgment requires read-only recovery.':'原操作回执需要通过只读核验恢复。',
 'The original outcome is unknown. Use Inspect original; it will never resend the turn.':'原操作结果未知。请核验原操作，系统不会重发此回合。',
 'Turn accepted by Core. Waiting for the committed result.':'Core 已接收回合，正在等待提交结果。',
 'Core has not resolved the original outcome. No new turn was sent.':'Core 尚未确定原操作结果，未发送新回合。',
 'Core committed the turn. Its authorized presentation is still pending.':'Core 已提交回合，已授权演出仍在准备中。',
 'This presentation requires an upgraded client.':'此演出需要升级客户端。',
 'Live authorization changed or expired. Refresh the authorized snapshot to continue; the original receipt is preserved.':'实时授权已变化或到期，请刷新已授权快照后继续。原回执已保留。',
 'The live read lease ended. Refresh the authorized snapshot to continue; no turn was resent.':'实时读取期限已结束，请刷新已授权快照后继续，未重发回合。',
 'This story body was erased. Its settlement receipt remains available.':'故事正文已删除，结算回执仍可核验。',
 'Access to this story body was revoked. Its settlement receipt remains available.':'故事正文访问权已撤销，结算回执仍可核验。',
 'Core committed the turn. Awaiting an authorized presentation delivery from the host adapter.':'Core 已提交回合，正在等待主机适配器交付已授权演出。',
 'Core aborted this turn. The canonical receipt records its settlement.':'Core 已中止此回合，结算结果记录在原回执中。',
 'The presentation authorization expired. Refresh the authorized snapshot to continue; the original receipt is preserved.':'演出授权已到期，请刷新已授权快照后继续。原回执已保留。',
 'Private presentation is not bound to the committed original.':'私有演出与已提交原操作不一致，已停止展示。',
 'Private presentation capabilities or requirements admission changed.':'私有演出的能力或要求回执不一致，已停止展示。',
 'Private delivery admission changed.':'私有演出的交付授权已变化，请刷新访问。',
 'Private entry lease expired.':'私有入口读取期限已到，请刷新访问。',
 'Invalid private playtest proof':'私有试演证明无效，请刷新访问或核验原操作。',
 'Playing the approved committed presentation.':'正在播放已批准且已提交的演出。',
 'Core returned an invalid playtest response.':'Core 返回的试演响应无效，请核验原操作。',
 'Core returned an invalid playtest problem.':'Core 返回的试演错误证明无效，请核验原操作。',
 'Core returned an invalid playtest proof.':'Core 返回的试演证明无效，请核验原操作。',
 'Core could not complete this playtest request. Inspect the original operation when its outcome is uncertain.':'Core 未能完成试演请求。结果不确定时，请核验原操作。',
 'Core is unavailable or the session changed. Inspect the original playtest operation.':'Core 不可用或会话已变化，请核验原试演操作。',
 'Core is unavailable or the session changed. Reconnect or inspect the original request.':'Core 不可用或会话已变化，请重新连接或核验原请求。',
 'This session does not have permission for this workspace.':'此会话没有当前工作区的访问权限。',
 'The session has expired. Reconnect through the development host.':'会话已到期，请通过开发主机重新连接。',
 'Core is unavailable. Your displayed preview has not changed.':'Core 当前不可用，已显示的预览未被修改。',
 'Core returned an unsupported response.':'Core 返回了不支持的响应，请核验原操作。',
 'Core returned invalid JSON text.':'Core 返回的响应文字无效，请核验原操作。',
 'Core returned an invalid object.':'Core 返回的响应对象无效，请核验原操作。',
 'Core returned an invalid response proof.':'Core 返回的响应证明无效，请核验原操作。',
 'Core request timed out. The original outcome may require inspection.':'Core 请求超时，可能需要核验原操作结果。',
 'A fresh authorized stream is required.':'需要重新建立已授权的实时读取。',
 'Text-only playback is active. No authorized voice or music asset adapter is installed.':'当前使用纯文字播放，尚未配置已授权的语音或音乐资源适配器。',
 'Fullscreen is unavailable in this browser.':'当前浏览器不支持全屏。'
};
const originalStates={queued:'等待发送',sending:'正在发送',unknown:'结果未知',accepted:'已接收',committed:'已提交',aborted:'已中止',disposed:'已清除'} as const;
const bodyStates={erased:'已删除',revoked:'已撤销',unavailable:'不可用',blocked:'已阻止'} as const;
export function localizePrivateRuntimeStatus(message:string,locale:PrivatePlaytestUiLocale):string{
 if(!message)return '';const zh=locale==='zh-CN';if(Object.hasOwn(privateRuntimeStatusCatalog,message))return zh?privateRuntimeStatusCatalog[message]!:message;
 const state=/^Original operation: (queued|sending|unknown|accepted|committed|aborted|disposed)\.$/.exec(message)?.[1] as keyof typeof originalStates|undefined;if(state)return zh?`原操作：${originalStates[state]}。`:message;
 const body=/^This presentation body is (erased|revoked|unavailable|blocked); its receipt remains available\.$/.exec(message)?.[1] as keyof typeof bodyStates|undefined;if(body)return zh?`演出正文${bodyStates[body]}，原回执仍可核验。`:message;
 if(message.startsWith('The original quote remains unresolved.'))return zh?'原报价尚未确定。请继续核验原报价，系统不会再次申请报价。':'The original quote remains unresolved. Inspect it again; no new quote will be requested.';
 if(/^Core rejected the request \((400|403|404|409|412|422|428|429|503)\)\.$/.test(message))return zh?'Core 拒绝了此请求，请核对当前授权和原操作。':'Core rejected this request. Review current access and inspect the original operation.';
 return zh?'操作未能完成。请刷新访问或核验原操作，系统不会重发原回合。':'The action could not be completed. Refresh access or inspect the original operation; the original turn will not be resent.';
}
