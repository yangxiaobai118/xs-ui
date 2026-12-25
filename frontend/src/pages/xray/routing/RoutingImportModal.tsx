import { useMemo, useState } from 'react';
import { Alert, Modal, Radio } from 'antd';
import { useTranslation } from 'react-i18next';

import { isManagedRule } from './helpers';

export type RoutingImportMode = 'merge' | 'replace';

interface RoutingImportRule {
  ruleTag?: string;
  outboundTag?: string;
  inboundTag?: string[];
}

interface RoutingImportModalProps {
  open: boolean;
  rules: RoutingImportRule[];
  existingRules: RoutingImportRule[];
  skippedManaged: number;
  onClose: () => void;
  onConfirm: (mode: RoutingImportMode) => void;
}

export default function RoutingImportModal({
  open,
  rules,
  existingRules,
  skippedManaged,
  onClose,
  onConfirm,
}: RoutingImportModalProps) {
  const { t } = useTranslation();
  const [mode, setMode] = useState<RoutingImportMode>('merge');

  const duplicateCount = useMemo(() => {
    const existing = new Set(existingRules.map((rule) => JSON.stringify(rule)));
    return rules.filter((rule) => existing.has(JSON.stringify(rule))).length;
  }, [rules, existingRules]);

  const managedCount = useMemo(
    () => existingRules.filter((rule) => isManagedRule(rule)).length,
    [existingRules],
  );

  const preview = useMemo(() => {
    if (rules.length === 0) return '[]';
    const limit = 100;
    const content = JSON.stringify(rules.slice(0, limit), null, 2);
    return rules.length > limit ? `${content}\n...` : content;
  }, [rules]);

  return (
    <Modal
      open={open}
      title={t('pages.xray.importPreviewTitle')}
      okText={t('pages.xray.importRules')}
      cancelText={t('cancel')}
      width={640}
      onCancel={onClose}
      onOk={() => onConfirm(mode)}
      okButtonProps={{ disabled: mode === 'replace' && rules.length === 0 }}
      destroyOnHidden
    >
      <Alert
        type={duplicateCount > 0 ? 'warning' : 'info'}
        showIcon
        style={{ marginBottom: 12 }}
        title={t('pages.xray.importPreviewStats', {
          imported: rules.length,
          duplicates: duplicateCount,
          managed: managedCount,
          skipped: skippedManaged,
        })}
        description={t('pages.xray.importModeHint')}
      />
      <Radio.Group
        value={mode}
        onChange={(event) => setMode(event.target.value as RoutingImportMode)}
        style={{ display: 'flex', flexDirection: 'column', gap: 6, marginBottom: 12 }}
      >
        <Radio value="merge">{t('pages.xray.importModeMerge')}</Radio>
        <Radio value="replace">{t('pages.xray.importModeReplace')}</Radio>
      </Radio.Group>
      <pre className="routing-import-preview">{preview}</pre>
    </Modal>
  );
}
