import { Alert, Descriptions, Typography } from 'antd';

import type { CommandResult } from '@/api/fleet';
import './EmbedView.css';

// ZenithProxy formats embed text with Discord markdown; keep it readable as plain text.
function cleanMarkdown(text: string | undefined): string {
  if (!text) return '';
  return text
    .replace(/\*\*(.+?)\*\*/g, '$1')
    .replace(/__(.+?)__/g, '$1')
    .replace(/`{1,3}([^`]+)`{1,3}/g, '$1')
    .replace(/<t:(\d+)(?::\w)?>/g, (_, unix: string) =>
      new Date(Number(unix) * 1000).toLocaleString(),
    );
}

export default function EmbedView({ result }: { result: CommandResult }) {
  if (!result.ok) {
    return <Alert type="error" showIcon title={result.error || 'Error'} />;
  }
  const embed = result.embed;
  const lines = result.lines ?? [];
  return (
    <div className="zenith-embed" style={{ borderInlineStartColor: embed?.color || undefined }}>
      {embed && (
        <>
          <Typography.Title level={5} className="zenith-embed-title">
            {cleanMarkdown(embed.title)}
          </Typography.Title>
          {embed.description && (
            <Typography.Paragraph className="zenith-embed-desc">
              {cleanMarkdown(embed.description)}
            </Typography.Paragraph>
          )}
          {embed.fields.length > 0 && (
            <Descriptions
              size="small"
              column={{ xs: 1, sm: 2, md: 3 }}
              items={embed.fields.map((f, i) => ({
                key: `${i}`,
                label: cleanMarkdown(f.name),
                span: f.inline ? 1 : 'filled',
                children: <span className="zenith-embed-value">{cleanMarkdown(f.value)}</span>,
              }))}
            />
          )}
          {embed.image && <img className="zenith-embed-image" src={embed.image} alt="" />}
          {embed.footer && <div className="zenith-embed-footer">{cleanMarkdown(embed.footer)}</div>}
        </>
      )}
      {lines.length > 0 && <pre className="zenith-embed-lines">{lines.join('\n')}</pre>}
      {!embed && lines.length === 0 && <Typography.Text type="secondary">OK</Typography.Text>}
    </div>
  );
}
