import { createElement, Fragment, useCallback, useEffect, type ReactElement } from 'react';
import { useTranslation } from 'react-i18next';
import { type BlockerFunction, useBlocker } from 'react-router';
import { Modal } from 'antd';

export type NavigationPredicate = BlockerFunction;

export interface UnsavedChangesGuardOptions {
  dirty: boolean;
  shouldBlock?: NavigationPredicate;
}

const defaultShouldBlock: NavigationPredicate = ({ currentLocation, nextLocation }) =>
  currentLocation.pathname !== nextLocation.pathname;

export function useUnsavedChangesGuard({
  dirty,
  shouldBlock = defaultShouldBlock,
}: UnsavedChangesGuardOptions): { modalHolder: ReactElement } {
  const { t } = useTranslation();
  const [modal, modalContextHolder] = Modal.useModal();
  const blockerFn = useCallback<BlockerFunction>(
    (args) => dirty && shouldBlock(args),
    [dirty, shouldBlock],
  );
  const blocker = useBlocker(blockerFn);

  useEffect(() => {
    if (!dirty) return;
    const onBeforeUnload = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = '';
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [dirty]);

  useEffect(() => {
    if (blocker.state !== 'blocked') return;
    if (!dirty) {
      blocker.reset();
      return;
    }
    const instance = modal.confirm({
      title: t('unsavedChanges.title'),
      content: t('unsavedChanges.discardMessage'),
      okText: t('unsavedChanges.leave'),
      okButtonProps: { danger: true },
      cancelText: t('cancel'),
      onOk: () => blocker.proceed(),
      onCancel: () => blocker.reset(),
    });
    return () => instance.destroy();
  }, [blocker, dirty, modal, t]);

  return {
    modalHolder: createElement(Fragment, { key: 'unsaved-changes-guard' }, modalContextHolder),
  };
}
