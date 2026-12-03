import { lazy } from 'react';
import type { ComponentType } from 'react';
import {
  CodeOutlined,
  DashboardOutlined,
  FieldTimeOutlined,
  SettingOutlined,
  TagsOutlined,
  TeamOutlined,
} from '@ant-design/icons';

const IndexPage = lazy(() => import('@/pages/index/IndexPage'));
const ProxiesPage = lazy(() => import('@/pages/proxies/ProxiesPage'));
const GroupsPage = lazy(() => import('@/pages/groups/GroupsPage'));
const BetterWakingPage = lazy(() => import('@/pages/betterwaking/BetterWakingPage'));
const ZenithPage = lazy(() => import('@/pages/zenith/ZenithPage'));
const SettingsPage = lazy(() => import('@/pages/settings/SettingsPage'));

export interface PanelRoute {
  path: string;
  titleKey: string;
  icon: ComponentType;
  component: ComponentType;
}

// The router, the sidebar, the page titles and the command palette all read this list, so a
// page cannot go missing from one of them.
export const PANEL_ROUTES: PanelRoute[] = [
  { path: '/', titleKey: 'menu.dashboard', icon: DashboardOutlined, component: IndexPage },
  { path: '/proxies', titleKey: 'menu.proxies', icon: TeamOutlined, component: ProxiesPage },
  { path: '/groups', titleKey: 'menu.groups', icon: TagsOutlined, component: GroupsPage },
  {
    path: '/betterwaking',
    titleKey: 'menu.betterwaking',
    icon: FieldTimeOutlined,
    component: BetterWakingPage,
  },
  { path: '/zenith', titleKey: 'menu.zenith', icon: CodeOutlined, component: ZenithPage },
  { path: '/settings', titleKey: 'menu.settings', icon: SettingOutlined, component: SettingsPage },
];

export const PANEL_ROUTE_PATHS = PANEL_ROUTES.map((route) => route.path);

export const PANEL_TITLE_KEYS: Record<string, string> = Object.fromEntries(
  PANEL_ROUTES.map((route) => [route.path, route.titleKey]),
);
