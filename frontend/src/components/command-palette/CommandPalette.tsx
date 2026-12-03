import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { useNavigate } from 'react-router';
import { useTranslation } from 'react-i18next';
import { ConfigProvider, Tag, Tooltip, message } from 'antd';
import {
  CheckCircleFilled,
  CloseCircleFilled,
  CopyOutlined,
  DesktopOutlined,
  FieldTimeOutlined,
  LinkOutlined,
  MinusCircleFilled,
  MoonOutlined,
  PlayCircleOutlined,
  SafetyOutlined,
  SearchOutlined,
  SettingOutlined,
  SunOutlined,
} from '@ant-design/icons';

import { ClipboardManager, HttpUtil } from '@/utils';
import { activateOnKey } from '@/utils/a11y';
import { displayName, useProxies, type Proxy } from '@/api/fleet';
import { themeModeKey, useTheme } from '@/hooks/useTheme';
import { PANEL_ROUTES } from '@/routes/panelRoutes';
import { commandPaletteStore, useCommandPalette } from './useCommandPalette';
import './CommandPalette.css';

interface PaletteItem {
  id: string;
  category: 'proxies' | 'navigation' | 'settings' | 'actions';
  title: string;
  subtitle?: string;
  keywords?: string[];
  icon: ReactNode;
  tag?: ReactNode;
  action: () => void | Promise<void>;
  secondaryAction?: {
    label: string;
    icon: ReactNode;
    execute: (e: React.MouseEvent) => void;
  };
}

// The search terms of every panel page, so the palette finds it by what it
// does rather than by its title.
export const PALETTE_KEYWORDS: Record<string, string[]> = {
  '/': ['overview', 'dashboard', 'cpu', 'ram', 'memory', 'queue', '2b2t'],
  '/proxies': ['proxies', 'accounts', 'zenithproxy', 'status', 'ip', 'token', 'zenlace', 'link'],
  '/groups': ['groups', 'bases', 'farm'],
  '/betterwaking': ['betterwaking', 'queue', 'plan', 'schedule', 'session', 'prio'],
  '/zenith': ['zenith', 'commands', 'discord', 'console', 'admin', 'modules'],
  '/settings': ['settings', 'config', 'port', 'password', 'ssl', '2fa'],
};

function proxyIcon(p: Proxy): ReactNode {
  if (!p.linkUp) return <MinusCircleFilled aria-hidden style={{ color: '#8c8c8c' }} />;
  if (p.state?.online) return <CheckCircleFilled aria-hidden style={{ color: '#52c41a' }} />;
  if (p.state?.inQueue) return <FieldTimeOutlined aria-hidden style={{ color: '#faad14' }} />;
  return <CloseCircleFilled aria-hidden style={{ color: '#ff4d4f' }} />;
}

export default function CommandPalette() {
  const { t } = useTranslation();
  const [messageApi, messageContextHolder] = message.useMessage();
  const navigate = useNavigate();
  const { mode, isDark, isUltra, cycleTheme: advanceTheme, antdThemeConfig } = useTheme();
  const { isOpen, close } = useCommandPalette();
  const { data: proxies = [] } = useProxies();

  const [query, setQuery] = useState('');
  const [activeIndex, setActiveIndex] = useState(0);

  const inputRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    function handleGlobalKeyDown(e: KeyboardEvent) {
      const isK = e.code === 'KeyK' || e.key === 'k' || e.key === 'K';
      if ((e.metaKey || e.ctrlKey) && isK) {
        e.preventDefault();
        if (isOpen) {
          close();
        } else {
          commandPaletteStore.open();
        }
      } else if (e.key === 'Escape' && isOpen) {
        e.preventDefault();
        close();
      }
    }

    window.addEventListener('keydown', handleGlobalKeyDown, { capture: true });
    return () => {
      window.removeEventListener('keydown', handleGlobalKeyDown, { capture: true });
    };
  }, [isOpen, close]);

  const [prevIsOpen, setPrevIsOpen] = useState(isOpen);
  if (isOpen !== prevIsOpen) {
    setPrevIsOpen(isOpen);
    if (!isOpen) {
      setQuery('');
      setActiveIndex(0);
    }
  }

  const [prevQuery, setPrevQuery] = useState(query);
  if (query !== prevQuery) {
    setPrevQuery(query);
    setActiveIndex(0);
  }

  useEffect(() => {
    if (isOpen) {
      setTimeout(() => inputRef.current?.focus(), 50);
    }
  }, [isOpen]);

  const copyIp = useCallback(
    async (p: Proxy) => {
      const ok = await ClipboardManager.copyText(p.remoteIp);
      if (ok) messageApi.success(t('copied'));
    },
    [messageApi, t],
  );

  const runPlanner = useCallback(async () => {
    close();
    const msg = await HttpUtil.post('/panel/api/bw/tick', undefined, { silent: true });
    if (msg?.success) messageApi.success(t('pages.index.plannerRan'));
  }, [close, messageApi, t]);

  const cycleTheme = useCallback(() => {
    advanceTheme();
    close();
  }, [advanceTheme, close]);

  const items = useMemo<PaletteItem[]>(() => {
    const list: PaletteItem[] = [];
    const q = query.trim().toLowerCase();

    const matches = (title: string, subtitle?: string, keywords: string[] = []) => {
      if (!q) return true;
      if (title.toLowerCase().includes(q)) return true;
      if (subtitle && subtitle.toLowerCase().includes(q)) return true;
      return keywords.some((k) => k.toLowerCase().includes(q));
    };

    if (q) {
      proxies
        .filter((p) =>
          [p.username, p.remark, p.groupName, p.remoteIp, p.uuid].some((v) =>
            (v || '').toLowerCase().includes(q),
          ),
        )
        .slice(0, 8)
        .forEach((p) => {
          list.push({
            id: `proxy-${p.id}`,
            category: 'proxies',
            title: displayName(p),
            subtitle: [p.username !== displayName(p) ? p.username : '', p.groupName, p.remoteIp]
              .filter(Boolean)
              .join(' · '),
            icon: proxyIcon(p),
            tag: p.prio ? <Tag color="gold">prio</Tag> : undefined,
            action: () => {
              close();
              navigate(`/proxies?search=${encodeURIComponent(p.username || p.remark)}`);
            },
            secondaryAction: p.remoteIp
              ? {
                  label: t('pages.proxies.copyIp'),
                  icon: <CopyOutlined aria-hidden />,
                  execute: (e) => {
                    e.stopPropagation();
                    void copyIp(p);
                  },
                }
              : undefined,
          });
        });
    }

    const pages = PANEL_ROUTES.map((route) => ({
      path: route.path,
      title: t(route.titleKey),
      keywords: PALETTE_KEYWORDS[route.path] ?? [],
      icon: <route.icon aria-hidden />,
    }));

    pages
      .filter((p) => matches(p.title, undefined, p.keywords))
      .forEach((p) => {
        list.push({
          id: `nav-${p.path}`,
          category: 'navigation',
          title: p.title,
          keywords: p.keywords,
          icon: p.icon,
          action: () => {
            close();
            navigate(p.path);
          },
        });
      });

    const settingsSubSections = [
      {
        path: '/settings#general',
        title: `${t('menu.settings')} · ${t('pages.settings.panelSettings')}`,
        subtitle: t('pages.settings.panelSettings'),
        keywords: ['general', 'webPort', 'webBasePath', 'listenIP', 'ssl', 'certificate'],
        icon: <SettingOutlined aria-hidden />,
      },
      {
        path: '/settings#general',
        title: `${t('menu.settings')} · ${t('pages.settings.zenlace')}`,
        subtitle: t('pages.settings.zenlace'),
        keywords: ['zenlace', 'z-lk', 'public url', 'timezone', 'certificate pin'],
        icon: <LinkOutlined aria-hidden />,
      },
      {
        path: '/settings#security',
        title: `${t('menu.settings')} · ${t('pages.settings.securitySettings')}`,
        subtitle: t('pages.settings.securitySettings'),
        keywords: ['security', 'password', 'username', '2fa', 'two factor', 'api token'],
        icon: <SafetyOutlined aria-hidden />,
      },
    ];

    settingsSubSections
      .filter((s) => matches(s.title, s.subtitle, s.keywords))
      .forEach((s) => {
        list.push({
          id: `setting-${s.path}-${s.title}`,
          category: 'settings',
          title: s.title,
          subtitle: s.subtitle,
          keywords: s.keywords,
          icon: s.icon,
          action: () => {
            close();
            navigate(s.path);
          },
        });
      });

    const actions: PaletteItem[] = [
      {
        id: 'act-run-planner',
        category: 'actions',
        title: t('pages.index.runPlanner'),
        subtitle: 'betterWaking',
        keywords: ['betterwaking', 'plan', 'tick', 'run'],
        icon: <PlayCircleOutlined aria-hidden style={{ color: '#52c41a' }} />,
        action: runPlanner,
      },
      {
        id: 'act-link-proxy',
        category: 'actions',
        title: t('pages.proxies.linkProxy'),
        subtitle: t('menu.proxies'),
        keywords: ['token', 'zenlace', 'link', 'add proxy', 'z-lk'],
        icon: <LinkOutlined aria-hidden style={{ color: '#1677ff' }} />,
        action: () => {
          close();
          navigate('/proxies#token');
        },
      },
      {
        id: 'act-cycle-theme',
        category: 'actions',
        title: t('menu.theme'),
        subtitle: t(themeModeKey(mode, isUltra)),
        keywords: ['theme', 'light', 'dark', 'ultra', 'system', 'auto'],
        icon:
          mode === 'system' ? (
            <DesktopOutlined aria-hidden />
          ) : isDark ? (
            <MoonOutlined aria-hidden />
          ) : (
            <SunOutlined aria-hidden />
          ),
        action: cycleTheme,
      },
    ];

    actions.filter((a) => matches(a.title, a.subtitle, a.keywords)).forEach((a) => list.push(a));

    return list;
  }, [
    query,
    proxies,
    mode,
    isDark,
    isUltra,
    t,
    close,
    navigate,
    copyIp,
    runPlanner,
    cycleTheme,
  ]);

  const clampedActiveIndex = Math.min(activeIndex, Math.max(0, items.length - 1));

  useEffect(() => {
    if (!listRef.current) return;
    const activeEl = listRef.current.querySelector(
      `.command-palette-item[data-index="${clampedActiveIndex}"]`,
    ) as HTMLElement | null;
    if (activeEl) {
      activeEl.scrollIntoView({ block: 'nearest' });
    }
  }, [clampedActiveIndex]);

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setActiveIndex((prev) => (items.length ? (prev + 1) % items.length : 0));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setActiveIndex((prev) => (items.length ? (prev - 1 + items.length) % items.length : 0));
    } else if (e.key === 'Enter') {
      e.preventDefault();
      const current = items[clampedActiveIndex];
      if (current) current.action();
    }
  };

  // Kept mounted while closed: runPlanner closes the palette before its toast.
  if (!isOpen) return messageContextHolder;

  let lastCategory = '';
  const themeModeClass = isUltra ? 'ultra' : isDark ? 'dark' : 'light';

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {messageContextHolder}
      <div
        className={`command-palette-backdrop ${themeModeClass}`}
        role="presentation"
        onClick={(e) => {
          if (e.target === e.currentTarget) close();
        }}
      >
        <div
          className={`command-palette-modal ${themeModeClass}`}
          role="dialog"
          aria-modal="true"
          aria-label={t('commandPalette.title')}
        >
          <div className="command-palette-header">
            <SearchOutlined aria-hidden className="command-palette-search-icon" />
            <input
              ref={inputRef}
              className="command-palette-input"
              type="text"
              placeholder={t('commandPalette.placeholder')}
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
              }}
              onKeyDown={handleKeyDown}
            />
          </div>

          <div className="command-palette-body" ref={listRef}>
            {items.length === 0 && (
              <div className="command-palette-empty">{t('noData')}</div>
            )}

            {items.map((item, index) => {
              const isFirstOfCategory = item.category !== lastCategory;
              lastCategory = item.category;

              const categoryLabel =
                item.category === 'proxies'
                  ? t('menu.proxies')
                  : item.category === 'navigation'
                    ? t('commandPalette.navigation')
                    : item.category === 'settings'
                      ? t('commandPalette.settings') || t('menu.settings')
                      : t('commandPalette.actions');

              return (
                <div key={item.id} className="command-palette-group">
                  {isFirstOfCategory && (
                    <div className="command-palette-group-title">{categoryLabel}</div>
                  )}
                  <div
                    role="button"
                    tabIndex={0}
                    className={`command-palette-item ${index === clampedActiveIndex ? 'active' : ''}`}
                    data-index={index}
                    onClick={() => item.action()}
                    onKeyDown={(e) => {
                      // Enter on the nested copy button must activate that
                      // button, not the row it sits in.
                      if (e.target === e.currentTarget) activateOnKey(() => item.action())(e);
                    }}
                    onMouseEnter={() => setActiveIndex(index)}
                  >
                    <div className="command-palette-item-main">
                      <span className="command-palette-item-icon">{item.icon}</span>
                      <div className="command-palette-item-content">
                        <span className="command-palette-item-title">{item.title}</span>
                        {item.subtitle && (
                          <span className="command-palette-item-subtitle">{item.subtitle}</span>
                        )}
                      </div>
                    </div>

                    <div className="command-palette-item-actions">
                      {item.tag}
                      {item.secondaryAction && (
                        <Tooltip
                          title={item.secondaryAction.label}
                          placement="top"
                          zIndex={2500}
                          rootClassName="command-palette-tooltip"
                        >
                          <button
                            type="button"
                            className="command-palette-action-btn"
                            onClick={item.secondaryAction.execute}
                            aria-label={item.secondaryAction.label}
                          >
                            {item.secondaryAction.icon}
                          </button>
                        </Tooltip>
                      )}
                    </div>
                  </div>
                </div>
              );
            })}
          </div>

          <div className="command-palette-footer">
            <div className="command-palette-kbd-group">
              <span>
                <kbd className="command-palette-kbd">↑</kbd>
                <kbd className="command-palette-kbd">↓</kbd>
                {t('commandPalette.navigate')}
              </span>
              <span>
                <kbd className="command-palette-kbd">↵</kbd>
                {t('commandPalette.select')}
              </span>
              <span>
                <kbd className="command-palette-kbd">Esc</kbd>
                {t('close')}
              </span>
            </div>
            <span>Z-UI Command Palette</span>
          </div>
        </div>
      </div>
    </ConfigProvider>
  );
}
