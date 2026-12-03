import { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  Button,
  Card,
  Col,
  Collapse,
  Empty,
  Form,
  Input,
  Row,
  Select,
  Space,
  Tag,
  Typography,
} from 'antd';
import { CodeOutlined, SearchOutlined, SendOutlined } from '@ant-design/icons';

import PageShell from '@/layouts/PageShell';
import { selectTagRender } from '@/components/form';
import EmbedView from '@/components/zenith/EmbedView';
import {
  displayName,
  runCommand,
  runCommandMany,
  useCommandTree,
  useProxies,
  type CommandResult,
} from '@/api/fleet';
import {
  buildLine,
  categoriesOf,
  findCommand,
  validateVariant,
  variantsOf,
  type ArgValue,
  type TreeCommand,
} from '@/lib/zenith/commandTree';
import ArgInput from './ArgInput';
import '@/styles/fleet-pages.css';

interface RunOutput {
  at: number;
  line: string;
  results: { id: number; result: CommandResult }[];
}

const HISTORY_LIMIT = 20;

function parseIds(raw: string | null): number[] {
  return (raw ?? '')
    .split(',')
    .map((s) => Number(s))
    .filter((n) => Number.isInteger(n) && n > 0);
}

export default function ZenithPage() {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const { data: proxies = [], isLoading } = useProxies();
  const ids = parseIds(params.get('proxy'));
  const online = proxies.filter((p) => p.linkUp);
  const treeSource = ids.find((id) => online.some((p) => p.id === id)) ?? null;
  const { data: tree, isFetching: treeLoading, error: treeError } = useCommandTree(treeSource);

  const [filter, setFilter] = useState('');
  const [commandName, setCommandName] = useState<string>('');
  const [variantKey, setVariantKey] = useState<string>('');
  const [values, setValues] = useState<Record<number, ArgValue>>({});
  const [freeLine, setFreeLine] = useState('');
  const [running, setRunning] = useState(false);
  const [outputs, setOutputs] = useState<RunOutput[]>([]);

  const byId = useMemo(() => new Map(proxies.map((p) => [p.id, p])), [proxies]);
  const mixedTrees = useMemo(() => {
    const hashes = new Set(ids.map((id) => byId.get(id)?.treeHash).filter(Boolean));
    return hashes.size > 1;
  }, [ids, byId]);

  const command: TreeCommand | undefined = findCommand(tree, commandName);
  const variants = useMemo(() => (command ? variantsOf(command) : []), [command]);
  const variant = variants.find((v) => v.key === variantKey) ?? variants[0];
  const errors = variant ? validateVariant(variant, values) : {};
  const line = variant ? buildLine(variant, values) : '';

  const grouped = useMemo(() => {
    const q = filter.trim().toLowerCase();
    return categoriesOf(tree)
      .map((cat) => ({
        cat,
        commands: (tree?.commands ?? [])
          .filter((c) => c.category === cat)
          .filter(
            (c) =>
              !q ||
              c.name.toLowerCase().includes(q) ||
              c.description.toLowerCase().includes(q) ||
              c.aliases?.some((a) => a.toLowerCase().includes(q)),
          )
          .sort((a, b) => a.name.localeCompare(b.name)),
      }))
      .filter((g) => g.commands.length > 0);
  }, [tree, filter]);

  const selectCommand = (name: string) => {
    setCommandName(name);
    setVariantKey('');
    setValues({});
  };

  const execute = async (raw: string) => {
    const cmdLine = raw.trim().replace(/^\./, '');
    if (!cmdLine || ids.length === 0) return;
    setRunning(true);
    let results: RunOutput['results'];
    if (ids.length === 1) {
      results = [{ id: ids[0], result: await runCommand(ids[0], cmdLine) }];
    } else {
      const many = await runCommandMany(ids, cmdLine);
      results = many.map((r) => ({ id: r.id, result: r.result ?? { ok: false, error: r.error } }));
    }
    setRunning(false);
    setOutputs((prev) =>
      [{ at: Date.now(), line: cmdLine, results }, ...prev].slice(0, HISTORY_LIMIT),
    );
  };

  return (
    <PageShell pageClass="zenith-page" loading={isLoading}>
      {() => (
        <div className="fleet-stack">
          <Card
            title={
              <Space>
                <CodeOutlined aria-hidden />
                {t('menu.zenith')}
              </Space>
            }
          >
            <Typography.Paragraph type="secondary">{t('pages.zenith.desc')}</Typography.Paragraph>
            <Select<number[]>
              mode="multiple"
              allowClear
              style={{ width: '100%' }}
              aria-label={t('pages.zenith.pickProxies')}
              tagRender={selectTagRender}
              placeholder={t('pages.zenith.pickProxies')}
              optionFilterProp="label"
              value={ids}
              onChange={(next) =>
                setParams(next.length ? { proxy: next.join(',') } : {}, { replace: true })
              }
              options={proxies.map((p) => ({
                value: p.id,
                label: displayName(p),
                disabled: !p.linkUp,
              }))}
            />
            {mixedTrees && (
              <Alert
                style={{ marginTop: 12 }}
                type="warning"
                showIcon
                title={t('pages.zenith.mixedTrees')}
              />
            )}
          </Card>

          {ids.length === 0 ? (
            <Card>
              <Empty description={t('pages.zenith.noProxy')} />
            </Card>
          ) : (
            <Row gutter={[16, 16]}>
              <Col xs={24} lg={9} xl={8}>
                <Card
                  title={t('pages.zenith.commands')}
                  loading={treeLoading && !tree}
                  extra={tree && <span className="fleet-sub">{tree.commands.length}</span>}
                >
                  {treeError ? (
                    <Alert type="error" showIcon title={t('pages.proxies.toasts.noTree')} />
                  ) : (
                    <>
                      <Input
                        allowClear
                        prefix={<SearchOutlined aria-hidden />}
                        aria-label={t('pages.zenith.searchCommands')}
                        placeholder={t('pages.zenith.searchCommands')}
                        value={filter}
                        onChange={(e) => setFilter(e.target.value)}
                        style={{ marginBottom: 12 }}
                      />
                      <Collapse
                        size="small"
                        defaultActiveKey={filter ? grouped.map((g) => g.cat) : undefined}
                        key={filter ? 'filtered' : 'all'}
                        items={grouped.map((g) => ({
                          key: g.cat,
                          label: (
                            <span>
                              {g.cat} <span className="fleet-sub">({g.commands.length})</span>
                            </span>
                          ),
                          children: (
                            <Space size={[6, 6]} wrap>
                              {g.commands.map((c) => (
                                <Tag.CheckableTag
                                  key={c.name}
                                  checked={command?.name === c.name}
                                  onChange={() => selectCommand(c.name)}
                                >
                                  {c.name}
                                </Tag.CheckableTag>
                              ))}
                            </Space>
                          ),
                        }))}
                      />
                    </>
                  )}
                </Card>
              </Col>
              <Col xs={24} lg={15} xl={16}>
                <div className="fleet-stack">
                  <Card title={command ? `.${command.name}` : t('pages.zenith.pickCommand')}>
                    {!command ? (
                      <Empty
                        image={Empty.PRESENTED_IMAGE_SIMPLE}
                        description={t('pages.zenith.pickCommandDesc')}
                      />
                    ) : (
                      <>
                        {command.description && (
                          <Typography.Paragraph style={{ whiteSpace: 'pre-wrap' }}>
                            {command.description}
                          </Typography.Paragraph>
                        )}
                        {command.aliases?.length > 0 && (
                          <Typography.Paragraph type="secondary">
                            {t('pages.zenith.aliases')}: {command.aliases.join(', ')}
                          </Typography.Paragraph>
                        )}
                        {variants.length === 0 ? (
                          <Alert type="info" showIcon title={t('pages.zenith.noVariants')} />
                        ) : (
                          <Form layout="vertical">
                            <Form.Item label={t('pages.zenith.variant')} htmlFor="zenith-variant">
                              <Select<string>
                                id="zenith-variant"
                                showSearch
                                value={variant?.key}
                                onChange={(k) => {
                                  setVariantKey(k);
                                  setValues({});
                                }}
                                options={variants.map((v) => ({ value: v.key, label: v.label }))}
                              />
                            </Form.Item>
                            <Row gutter={16}>
                              {variant?.tokens.map((tok, i) =>
                                tok.kind === 'argument' ? (
                                  <Col xs={24} md={12} key={`${variant.key}-${i}`}>
                                    <Form.Item
                                      label={tok.name}
                                      htmlFor={`zenith-arg-${i}`}
                                      validateStatus={
                                        errors[i] && values[i] !== undefined ? 'error' : undefined
                                      }
                                      help={
                                        errors[i] && values[i] !== undefined
                                          ? t(errors[i], { min: tok.type.min, max: tok.type.max })
                                          : tok.type.type === 'custom'
                                            ? tok.type.class
                                            : undefined
                                      }
                                    >
                                      <ArgInput
                                        id={`zenith-arg-${i}`}
                                        label={tok.name}
                                        type={tok.type}
                                        value={values[i]}
                                        onChange={(v) => setValues((prev) => ({ ...prev, [i]: v }))}
                                      />
                                    </Form.Item>
                                  </Col>
                                ) : null,
                              )}
                            </Row>
                            <Space.Compact style={{ width: '100%' }}>
                              <div className="zenith-preview" style={{ flex: 1 }}>
                                .{line}
                              </div>
                              <Button
                                type="primary"
                                icon={<SendOutlined aria-hidden />}
                                loading={running}
                                disabled={Object.keys(errors).length > 0}
                                onClick={() => void execute(line)}
                              >
                                {t('pages.zenith.run')}
                              </Button>
                            </Space.Compact>
                          </Form>
                        )}
                      </>
                    )}
                  </Card>

                  <Card title={t('pages.zenith.console')}>
                    <Space.Compact style={{ width: '100%' }}>
                      <Input
                        prefix="."
                        aria-label={t('pages.zenith.console')}
                        placeholder="status"
                        value={freeLine}
                        onChange={(e) => setFreeLine(e.target.value)}
                        onPressEnter={() => void execute(freeLine)}
                      />
                      <Button
                        type="primary"
                        icon={<SendOutlined aria-hidden />}
                        loading={running}
                        disabled={!freeLine.trim()}
                        onClick={() => void execute(freeLine)}
                      >
                        {t('pages.zenith.run')}
                      </Button>
                    </Space.Compact>
                  </Card>

                  {outputs.map((out) => (
                    <Card
                      key={out.at}
                      size="small"
                      title={<span className="fleet-mono">.{out.line}</span>}
                      extra={
                        <span className="fleet-sub">{new Date(out.at).toLocaleTimeString()}</span>
                      }
                    >
                      <div className="fleet-stack">
                        {out.results.map((r) => (
                          <div key={r.id}>
                            {out.results.length > 1 && (
                              <Typography.Text strong>
                                {byId.get(r.id) ? displayName(byId.get(r.id)!) : `#${r.id}`}
                              </Typography.Text>
                            )}
                            <EmbedView result={r.result} />
                          </div>
                        ))}
                      </div>
                    </Card>
                  ))}
                </div>
              </Col>
            </Row>
          )}
        </div>
      )}
    </PageShell>
  );
}
