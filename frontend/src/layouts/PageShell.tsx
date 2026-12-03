import { useEffect } from 'react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { ConfigProvider, Layout, Modal, Spin, message } from 'antd';
import type { MessageInstance } from 'antd/es/message/interface';
import type { HookAPI as ModalHookAPI } from 'antd/es/modal/useModal';

import { useTheme } from '@/hooks/useTheme';
import { setMessageInstance } from '@/utils/messageBus';
import AppSidebar from '@/layouts/AppSidebar';

interface PageShellProps {
  /** The page class (`proxies-page`, ...) the shared page-shell CSS keys on. */
  pageClass: string;
  loading?: boolean;
  children: (api: { messageApi: MessageInstance; modal: ModalHookAPI }) => ReactNode;
}

// The layout every panel page repeats: themed ConfigProvider, sidebar, content card area.
export default function PageShell({ pageClass, loading = false, children }: PageShellProps) {
  const { t } = useTranslation();
  const { isDark, isUltra, antdThemeConfig } = useTheme();
  const [messageApi, messageContextHolder] = message.useMessage();
  const [modal, modalContextHolder] = Modal.useModal();

  useEffect(() => {
    setMessageInstance(messageApi);
  }, [messageApi]);

  const className = [pageClass, isDark ? 'is-dark' : '', isUltra ? 'is-ultra' : '']
    .filter(Boolean)
    .join(' ');

  return (
    <ConfigProvider theme={antdThemeConfig}>
      {messageContextHolder}
      {modalContextHolder}
      <Layout className={className}>
        <AppSidebar />
        <Layout className="content-shell">
          <Layout.Content id="content-layout" className="content-area">
            <Spin
              aria-live="off"
              spinning={loading}
              delay={200}
              description={t('loading')}
              size="large"
            >
              {children({ messageApi, modal })}
            </Spin>
          </Layout.Content>
        </Layout>
      </Layout>
    </ConfigProvider>
  );
}
