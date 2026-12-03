import { useEffect } from 'react';
import { useQueryClient } from '@tanstack/react-query';

import { getSharedWebSocketClient } from '@/api/websocket';
import { keys } from '@/api/queryKeys';
import { isRecentLocalInvalidate } from '@/api/invalidationTracker';

type Handler = (payload: unknown) => void;

// The panel pushes "proxies" as a bare change signal (throttled to 2 s server-side)
// and "fleet" as the full betterWaking status.
export function useWebSocketBridge() {
  const queryClient = useQueryClient();

  useEffect(() => {
    const client = getSharedWebSocketClient();
    let proxiesTimer: number | undefined;

    const refetchProxies = () => {
      if (proxiesTimer !== undefined) return;
      proxiesTimer = window.setTimeout(() => {
        proxiesTimer = undefined;
        if (!isRecentLocalInvalidate()) {
          void queryClient.invalidateQueries({ queryKey: keys.proxies.list() });
        }
      }, 200);
    };

    const onProxies: Handler = () => refetchProxies();

    const onFleet: Handler = (payload) => {
      if (!payload || typeof payload !== 'object') return;
      queryClient.setQueryData(keys.bw.status(), payload);
    };

    const onGroups: Handler = () => {
      void queryClient.invalidateQueries({ queryKey: keys.groups.root() });
    };

    const onInvalidate: Handler = (payload) => {
      const p = payload as { type?: string } | undefined;
      if (p?.type === 'proxies') refetchProxies();
      if (p?.type === 'groups') onGroups(undefined);
    };

    client.on('proxies', onProxies);
    client.on('fleet', onFleet);
    client.on('groups', onGroups);
    client.on('invalidate', onInvalidate);
    client.connect();

    return () => {
      client.off('proxies', onProxies);
      client.off('fleet', onFleet);
      client.off('groups', onGroups);
      client.off('invalidate', onInvalidate);
      clearTimeout(proxiesTimer);
    };
  }, [queryClient]);
}
