import { AutoComplete, Input, InputNumber, Select, Switch } from 'antd';

import type { ArgType, ArgValue } from '@/lib/zenith/commandTree';

// One input per brigadier argument type; unknown types fall back to free text.
export default function ArgInput({
  id,
  label,
  type,
  value,
  onChange,
  status,
}: {
  id: string;
  label: string;
  type: ArgType;
  value: ArgValue;
  onChange: (v: ArgValue) => void;
  status?: 'error';
}) {
  switch (type.type) {
    case 'toggle':
      return (
        <Switch
          id={id}
          aria-label={label}
          checked={value === true}
          checkedChildren="on"
          unCheckedChildren="off"
          onChange={(v) => onChange(v)}
        />
      );
    case 'bool':
      return (
        <Switch
          id={id}
          aria-label={label}
          checked={value === true}
          checkedChildren="true"
          unCheckedChildren="false"
          onChange={(v) => onChange(v)}
        />
      );
    case 'integer':
    case 'number':
      return (
        <InputNumber<number>
          id={id}
          aria-label={label}
          style={{ width: '100%' }}
          status={status}
          min={type.min}
          max={type.max}
          precision={type.type === 'integer' ? 0 : undefined}
          value={typeof value === 'number' ? value : value ? Number(value) : null}
          placeholder={type.examples?.[0]}
          onChange={(v) => onChange(v ?? undefined)}
        />
      );
    case 'enum':
      return (
        <Select<string>
          id={id}
          aria-label={label}
          showSearch
          status={status}
          value={value ? String(value) : undefined}
          options={(type.values ?? []).map((v) => ({ value: v, label: v }))}
          onChange={(v) => onChange(v)}
        />
      );
    default: {
      const examples = type.examples ?? [];
      if (examples.length > 0) {
        return (
          <AutoComplete
            id={id}
            aria-label={label}
            status={status}
            value={value ? String(value) : ''}
            options={examples.map((e) => ({ value: e }))}
            onChange={(v: string) => onChange(v)}
            placeholder={examples[0]}
          />
        );
      }
      return (
        <Input
          id={id}
          aria-label={label}
          status={status}
          value={value ? String(value) : ''}
          onChange={(e) => onChange(e.target.value)}
        />
      );
    }
  }
}
