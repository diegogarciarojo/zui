export const keys = {
  server: {
    status: () => ['server', 'status'] as const,
    networkInterfaces: () => ['server', 'networkInterfaces'] as const,
  },
  settings: {
    root: () => ['settings'] as const,
    all: () => ['settings', 'all'] as const,
    defaults: () => ['settings', 'defaults'] as const,
    factoryDefaults: () => ['settings', 'factoryDefaults'] as const,
  },
  proxies: {
    root: () => ['proxies'] as const,
    list: () => ['proxies', 'list'] as const,
    events: (id: number, limit: number) => ['proxies', 'events', id, limit] as const,
    tree: (id: number) => ['proxies', 'tree', id] as const,
  },
  groups: {
    root: () => ['groups'] as const,
    list: () => ['groups', 'list'] as const,
  },
  bw: {
    root: () => ['bw'] as const,
    status: () => ['bw', 'status'] as const,
  },
  zenlace: {
    token: () => ['zenlace', 'token'] as const,
  },
  queue: () => ['queue'] as const,
} as const;
