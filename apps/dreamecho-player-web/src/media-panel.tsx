import { useEffect, useRef, useState } from 'react';
import { AuthorizedMediaClient, type MediaHandle } from '../../../packages/dreamecho-client-core/src/media.ts';
import type { AssetRef, ClientCapabilities, PresentationPlan } from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import type { PlaybackSnapshot } from '../../../packages/dreamecho-presentation/src/index.ts';
import type { PlayerRuntime, PlayerState } from './runtime.ts';
import './media.css';

type MediaRuntime = Pick<PlayerRuntime, 'session' | 'network'>;
type Props = Readonly<{
  runtime: MediaRuntime; state: PlayerState; enabled: boolean; capabilities: ClientCapabilities;
  playbackEpoch?: number; suppressed?: boolean; registerStop?: (stop: () => void) => () => void;
}>;
const zh = (locale: string) => locale.toLowerCase().startsWith('zh');

/** Media never owns, replaces or clears the already-approved dialogue text. */
export function PlayerMediaPanel({ runtime, state, enabled, capabilities, playbackEpoch = 0, suppressed = false, registerStop }: Props) {
  const [client, setClient] = useState<AuthorizedMediaClient | null>(null);
  const [audio, setAudio] = useState(false);
  const plan = state.plan, playback = state.playback, connected = state.mode === 'connected';
  const capabilityKey = JSON.stringify(capabilities), locale = plan?.locale ?? capabilities.locale, chinese = zh(locale);
  useEffect(() => {
    setClient(null);
    if (!enabled || !connected || !plan || suppressed || !plan.assetManifest.assets.length) return;
    let media: AuthorizedMediaClient;
    try { media = new AuthorizedMediaClient(runtime.session, runtime.network, plan, capabilities); } catch { return; }
    const release = registerStop?.(() => { media.dispose(); setClient(current => current === media ? null : current); });
    setClient(media);
    return () => { release?.(); media.dispose(); };
    // The capability snapshot is immutable; its serialized value avoids making
    // new clients when a parent renders the same original admitted capability.
  }, [runtime, plan, enabled, connected, capabilityKey, playbackEpoch, suppressed, registerStop]);
  if (!enabled || !connected || !plan || !playback || !plan.assetManifest.assets.length) return null;
  return <section className="player-media" aria-label={chinese ? '故事媒体' : 'Story media'}>
    {client && playback.background && <MediaItem key={`background:${playback.background.cueId}`} client={client} asset={playback.background.asset} kind="background" locale={locale} fit={playback.background.fit} />}
    <div className="player-media-actions"><button type="button" aria-pressed={audio} disabled={capabilities.audio === 'none' || suppressed} onClick={() => setAudio(value => !value)}>{chinese ? audio ? '关闭声音' : '开启声音' : audio ? 'Mute audio' : 'Enable audio'}</button><span>{chinese ? '播放、跳过与重播使用原素材' : 'Playback, skip and replay use the original media'}</span></div>
    {client && audio && capabilities.audio !== 'none' && <MediaAudio client={client} plan={plan} playback={playback} locale={locale} />}
  </section>;
}
function MediaAudio({ client, plan, playback, locale }: { client: AuthorizedMediaClient; plan: PresentationPlan; playback: PlaybackSnapshot; locale: string }) {
  const voice = playback.voice, subtitle = voice ? plan.orderedCues.find(cue => cue.cueId === voice.subtitleCueId && cue.type === 'dialogue') : undefined;
  return <div className="player-media-audio">
    {voice?.availability === 'ready' && <MediaItem key={`voice:${voice.cueId}`} client={client} asset={voice.asset} kind="voice" locale={locale} segmentStartMs={voice.segmentStartMs} segmentEndMs={voice.segmentEndMs} subtitle={subtitle?.type === 'dialogue' ? subtitle.approvedText : ''} />}
    {Object.values(playback.sounds).map(sound => sound && <MediaItem key={`sound:${sound.channel}:${sound.cueId}`} client={client} asset={sound.asset} kind={sound.channel} locale={locale} volume={sound.volumePercent / 100} loop={sound.loop} />)}
  </div>;
}
type ItemProps = Readonly<{ client: AuthorizedMediaClient; asset: AssetRef; kind: 'background' | 'voice' | 'music' | 'effect' | 'ambient'; locale: string; fit?: 'cover' | 'contain'; volume?: number; loop?: boolean; segmentStartMs?: number; segmentEndMs?: number; subtitle?: string }>;
function clearElement(element: HTMLMediaElement | HTMLImageElement | null): void {
  if (!element) return;
  if (element instanceof HTMLMediaElement) element.pause();
  element.removeAttribute('src');
  if (element instanceof HTMLMediaElement) element.load();
}
function MediaItem({ client, asset, kind, locale, fit = 'cover', volume = 1, loop = false, segmentStartMs = 0, segmentEndMs, subtitle }: ItemProps) {
  const [handle, setHandle] = useState<MediaHandle | null>(null), [failed, setFailed] = useState(false), [retry, setRetry] = useState(0);
  const node = useRef<HTMLMediaElement | HTMLImageElement | null>(null);
  const assetKey = JSON.stringify(asset), chinese = zh(locale);
  useEffect(() => {
    let current = true, media: MediaHandle | undefined, release: (() => void) | undefined;
    setFailed(false); setHandle(null);
    const expire = () => { clearElement(node.current); if (current) { setHandle(null); setFailed(true); } };
    void client.load(asset).then(value => {
      if (!current) { value.dispose(); return; } media = value;
      release = value.subscribeExpired(expire);
      if (!value.active) { expire(); return; } setHandle(value);
    }).catch(() => { if (current) setFailed(true); });
    return () => { current = false; clearElement(node.current); release?.(); media?.dispose(); };
  }, [client, assetKey, retry]);
  const label = chinese ? kind === 'voice' ? '角色语音' : kind === 'background' ? '场景素材' : kind === 'music' ? '背景音乐' : kind === 'ambient' ? '环境音' : '音效' : kind === 'voice' ? 'Character voice' : kind === 'background' ? 'Scene media' : kind === 'music' ? 'Music' : kind === 'ambient' ? 'Ambience' : 'Sound effect';
  if (failed) return <div className="player-media-unavailable" role="status"><span>{chinese ? `${label}暂不可用，已提交文字保留。` : `${label} unavailable. Your committed text is preserved.`}</span><button type="button" onClick={() => setRetry(value => value + 1)}>{chinese ? '重新读取原素材' : 'Read original media again'}</button></div>;
  if (!handle) return <span className="player-media-loading" role="status">{chinese ? `正在读取${label}…` : `Loading ${label.toLowerCase()}…`}</span>;
  if (kind === 'background' && handle.contentType.startsWith('image/')) return <img ref={element => { node.current = element; }} className="player-media-background" src={handle.url} alt={label} style={{ objectFit: fit }} onError={() => { clearElement(node.current); handle.dispose(); setFailed(true); }} />;
  const video = handle.contentType.startsWith('video/');
  if (kind !== 'background' && !handle.contentType.startsWith('audio/') || kind === 'background' && !video) return <span role="status">{chinese ? '素材类型无法播放，文字保留。' : 'This media type cannot play. Text is preserved.'}</span>;
  const events = {
    onLoadedMetadata: () => { const element = node.current; if (element instanceof HTMLMediaElement) { element.volume = Math.max(0, Math.min(1, volume)); if (segmentStartMs) { try { element.currentTime = segmentStartMs / 1000; } catch { setFailed(true); } } } },
    onTimeUpdate: () => { const element = node.current; if (element instanceof HTMLMediaElement && segmentEndMs !== undefined && element.currentTime * 1000 >= segmentEndMs) element.pause(); },
    onError: () => { clearElement(node.current); handle.dispose(); setFailed(true); },
  };
  return <figure className={`player-media-item is-${kind}`}>
    <figcaption>{label}</figcaption>
    {video ? <video ref={element => { node.current = element; }} src={handle.url} controls playsInline preload="metadata" {...events} /> : <audio ref={element => { node.current = element; }} src={handle.url} controls autoPlay loop={loop} preload="metadata" {...events} />}
    {subtitle && <p className="player-media-subtitle">{subtitle}</p>}
  </figure>;
}
