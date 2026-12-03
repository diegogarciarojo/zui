import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { keys } from '@/api/queryKeys';
import { HttpUtil, Msg } from '@/utils';
import type { CommandTree } from '@/lib/zenith/commandTree';

// Mirrors of the Go types in internal/web/service (proxy.go, betterwaking.go) and internal/bw.

export type Phase = 'playing' | 'queued' | 'held' | 'reconnecting' | 'idle' | 'unknown' | 'excluded';
export type BwMode = 'maxPlaytime' | 'spread' | 'together' | 'staggered';
export type PrioMode = 'auto' | 'prio' | 'regular';

export interface LiveState {
  username?: string;
  uuid?: string;
  connected?: boolean;
  inQueue?: boolean;
  online?: boolean;
  queuePosition?: number;
  queueRegular?: number;
  queueInvestedSeconds?: number;
  onlineSeconds?: number;
  sessionLimitSeconds?: number;
  prio?: boolean;
  prioKnown?: boolean;
  autoReconnecting?: boolean;
  autoReconnectEnabled?: boolean;
  activeHoursEnabled?: boolean;
  playerConnected?: boolean;
  on2b2t?: boolean;
  holdAfterKickUntil?: number;
  pendingConnectAt?: number;
  endSessionAtRemaining?: number;
  server?: string;
  [extra: string]: unknown;
}

export interface Proxy {
  id: number;
  instanceId: string;
  username: string;
  uuid: string;
  remark: string;
  groupId: number;
  sortIndex: number;
  linkedAt: number;
  lastSeen: number;
  prioOverride: PrioMode;
  bwEnabled: boolean;
  pluginVersion: string;
  zenithVersion: string;
  mcVersion: string;
  treeHash: string;
  avatarHash: string;
  favorites: string;
  groupName: string;
  linkUp: boolean;
  remoteIp: string;
  connectedAt: number;
  stateAt: number;
  state: LiveState | null;
  prio: boolean;
  prioSource: 'manual' | 'zenith' | '2b2t.vc' | 'unknown';
  phase: Phase;
  phaseReason: string;
  lastDisconnect: number;
  disconnectClass: string;
  disconnectReason: string;
  hasAvatar: boolean;
}

export interface BwConfig {
  mode: BwMode;
  spacingMin: number;
  anchors: string[] | null;
  resetMaxInvestMin: number;
  dailyBudgetMin: number;
  actionCooldownMin: number;
  idleConnectMin: number;
  toleranceMin: number;
}

export const DEFAULT_BW_CONFIG: BwConfig = {
  mode: 'spread',
  spacingMin: 30,
  anchors: [],
  resetMaxInvestMin: 15,
  dailyBudgetMin: 60,
  actionCooldownMin: 10,
  idleConnectMin: 3,
  toleranceMin: 20,
};

export interface ProxyGroup {
  id: number;
  name: string;
  remark: string;
  bwEnabled: boolean;
  bwConfig: string;
  createdAt: number;
}

export interface ProxyEvent {
  id: number;
  proxyId: number;
  at: number;
  source: string;
  kind: string;
  class: string;
  detail: string;
}

export interface Slot {
  accountId: number;
  phase: Phase;
  nextStart: string;
  offsetSeconds: number;
  status: string;
}

export interface Decision {
  accountId: number;
  action: string;
  until?: number;
  remaining?: number;
  wait?: number;
  maxInvest?: number;
  disruptive: boolean;
  reason: string;
}

export interface PlanView {
  groupId: number;
  name: string;
  enabled: boolean;
  config: BwConfig;
  at: number;
  note: string;
  plan: { slots: Slot[] | null; decisions: Decision[] | null };
}

export interface ModelView {
  factor: number;
  pow: number;
  velocity: number;
  regular: number;
  prio: number;
  queueAt: number;
  newWaitSeconds: number;
  cycleSeconds: number;
  sessionLimitSeconds: number;
  source: string;
}

export interface BwStatus {
  enabled: boolean;
  config: BwConfig;
  timeZone: string;
  model: ModelView;
  stormUntil: number;
  pauseUntil: number;
  startedAt: number;
  lastTick: number;
  plans: PlanView[] | null;
  lastError: string;
}

export interface QueueSnapshot {
  queue: { prio: number; regular: number; time: string } | null;
  queueAt: number;
  equation: { factor: number; pow: number } | null;
  sessionLimitHours: number;
  tablistAt: number;
  tablistPlayers: number;
  lastError: string;
}

export interface ZenlaceToken {
  id: number;
  tokenId: string;
  createdAt: number;
  expiresAt: number;
  revoked: boolean;
  uses: number;
}

export interface TokenInfo {
  token: ZenlaceToken | null;
  panelUrl: string;
  pinCert: boolean;
  generated?: string;
}

export interface EmbedField {
  name: string;
  value: string;
  inline: boolean;
}

export interface CommandEmbed {
  title: string;
  description?: string;
  url?: string;
  color?: string;
  thumbnail?: string;
  image?: string;
  footer?: string;
  fields: EmbedField[];
}

export interface CommandResult {
  ok: boolean;
  embed?: CommandEmbed;
  lines?: string[];
  error?: string;
}

export interface CommandManyResult {
  id: number;
  result?: CommandResult;
  error?: string;
}

const JSON_HEADERS = { 'Content-Type': 'application/json' };

async function getObj<T>(url: string, what: string): Promise<T> {
  const msg = await HttpUtil.get<T>(url, undefined, { silent: true });
  if (!msg?.success) throw new Error(msg?.msg || `Failed to load ${what}`);
  return msg.obj as T;
}

export function postJson<T = unknown>(
  url: string,
  body: unknown,
  opts: { silent?: boolean; silentSuccess?: boolean } = {},
): Promise<Msg<T>> {
  return HttpUtil.post<T>(url, body, { headers: JSON_HEADERS, ...opts });
}

export function parseBwConfig(raw: string | undefined): BwConfig {
  if (!raw) return { ...DEFAULT_BW_CONFIG };
  try {
    return { ...DEFAULT_BW_CONFIG, ...(JSON.parse(raw) as Partial<BwConfig>) };
  } catch {
    return { ...DEFAULT_BW_CONFIG };
  }
}

export function useProxies() {
  return useQuery({
    queryKey: keys.proxies.list(),
    queryFn: () => getObj<Proxy[] | null>('/panel/api/proxies/list', 'proxies'),
    select: (rows) => rows ?? [],
    refetchInterval: 30_000,
  });
}

export function useGroups() {
  return useQuery({
    queryKey: keys.groups.list(),
    queryFn: () => getObj<ProxyGroup[] | null>('/panel/api/groups/list', 'groups'),
    select: (rows) => rows ?? [],
  });
}

export function useBwStatus() {
  return useQuery({
    queryKey: keys.bw.status(),
    queryFn: () => getObj<BwStatus>('/panel/api/bw/status', 'betterWaking'),
    refetchInterval: 60_000,
  });
}

export function useQueueSnapshot() {
  return useQuery({
    queryKey: keys.queue(),
    queryFn: () => getObj<QueueSnapshot>('/panel/api/queue', '2b2t.vc'),
    refetchInterval: 60_000,
  });
}

export function useTokenInfo() {
  return useQuery({
    queryKey: keys.zenlace.token(),
    queryFn: () => getObj<TokenInfo>('/panel/api/zenlace/token', 'token'),
  });
}

export function useProxyEvents(id: number | null, limit = 200) {
  return useQuery({
    enabled: id != null,
    queryKey: keys.proxies.events(id ?? 0, limit),
    queryFn: () =>
      getObj<ProxyEvent[] | null>(`/panel/api/proxies/events/${id}?limit=${limit}`, 'history'),
    select: (rows) => rows ?? [],
  });
}

export function useCommandTree(id: number | null) {
  return useQuery({
    enabled: id != null,
    queryKey: keys.proxies.tree(id ?? 0),
    queryFn: () => getObj<CommandTree>(`/panel/api/proxies/tree/${id}`, 'commands'),
    staleTime: 5 * 60_000,
    retry: false,
  });
}

/** Invalidates everything derived from the proxy list after a change. */
export function useFleetInvalidate() {
  const qc = useQueryClient();
  return () => {
    void qc.invalidateQueries({ queryKey: keys.proxies.root() });
    void qc.invalidateQueries({ queryKey: keys.groups.root() });
    void qc.invalidateQueries({ queryKey: keys.bw.root() });
  };
}

export function useProxyUpdate() {
  const invalidate = useFleetInvalidate();
  return useMutation({
    mutationFn: (args: { ids: number[]; patch: Partial<Record<string, unknown>> }) =>
      postJson('/panel/api/proxies/update', args),
    onSettled: invalidate,
  });
}

export function useSetBw() {
  const invalidate = useFleetInvalidate();
  return useMutation({
    mutationFn: (args: { ids: number[]; enabled: boolean }) =>
      postJson('/panel/api/proxies/bw', args),
    onSettled: invalidate,
  });
}

export async function runCommand(id: number, line: string): Promise<CommandResult> {
  const msg = await postJson<CommandResult>(`/panel/api/proxies/command/${id}`, { line }, {
    silentSuccess: true,
  });
  if (!msg.success) return { ok: false, error: msg.msg };
  return (msg.obj as CommandResult) ?? { ok: false, error: 'empty answer' };
}

export async function runCommandMany(ids: number[], line: string): Promise<CommandManyResult[]> {
  const msg = await postJson<CommandManyResult[]>('/panel/api/proxies/commandMany', { ids, line }, {
    silentSuccess: true,
  });
  if (!msg.success) return ids.map((id) => ({ id, error: msg.msg }));
  return msg.obj ?? [];
}

export function avatarUrl(p: Pick<Proxy, 'id' | 'avatarHash'>): string {
  const base = (window.X_UI_BASE_PATH || '/').replace(/\/+$/, '');
  return `${base}/panel/api/proxies/avatar/${p.id}?h=${encodeURIComponent(p.avatarHash)}`;
}

export function displayName(p: Pick<Proxy, 'remark' | 'username' | 'id'>): string {
  return p.remark || p.username || `#${p.id}`;
}
