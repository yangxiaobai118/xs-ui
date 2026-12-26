import { useTranslation } from 'react-i18next';
import { Pagination, Popover, Tag } from 'antd';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';

import { keys } from '@/api/queryKeys';
import { InboundBadgePageSchema } from '@/generated/zod';
import { HttpUtil } from '@/utils';
import { SUMMARY_REFRESH_INTERVAL_MS } from '../summaryQuery';
import type { ClientBadgeCategory } from './types';

function ClientBadgeEmails({ emails }: { emails: string[] }) {
  return (
    <div className="client-badge-emails">
      {emails.map((email, index) => (
        <div key={`${email}:${index}`}>{email}</div>
      ))}
    </div>
  );
}

function ClientBadgeDetails({ id, category }: { id: number; category: ClientBadgeCategory }) {
  const { t } = useTranslation();
  const [{ page, revision }, setPage] = useState({ page: 1, revision: '' });
  const details = useQuery({
    queryKey: keys.inbounds.badge(id, category, page, revision),
    queryFn: async ({ signal }) => {
      const msg = await HttpUtil.get(
        `/panel/api/inbounds/${id}/clients`,
        { category, page, ...(revision && { revision }) },
        { signal, silent: true },
      );
      if (!msg?.success) throw new Error(msg?.msg || 'Failed to fetch inbound badge');
      return InboundBadgePageSchema.parse(msg.obj);
    },
    gcTime: 0,
    refetchInterval: SUMMARY_REFRESH_INTERVAL_MS,
    refetchIntervalInBackground: false,
  });
  if (details.isPending) return <div role="status">{t('loading')}</div>;
  if (details.isError) return <div role="alert">{t('somethingWentWrong')}</div>;
  if (details.data.stale && page > 1) {
    setPage({ page: 1, revision: '' });
    return <div role="status">{t('loading')}</div>;
  }
  if (!details.data.available) return <div>{t('pages.nodes.statusValues.unknown')}</div>;
  const currentRevision = details.data.revision;
  return (
    <>
      <div className="client-badge-emails">
        {details.data.items.map((item, index) => (
          <div key={`${item.email}:${index}`} title={item.comment}>
            {item.email}
          </div>
        ))}
      </div>
      {(page > 1 || details.data.hasMore) && (
        <Pagination
          size="small"
          current={page}
          total={details.data.total}
          pageSize={details.data.pageSize}
          showSizeChanger={false}
          onChange={(next) => setPage({ page: next, revision: next === 1 ? '' : currentRevision })}
        />
      )}
    </>
  );
}

export function ClientEmailBadge({
  emails,
  title,
  color,
  suffix,
  count = emails.length,
  id,
  category,
  paged,
}: {
  emails: string[];
  title: string;
  color?: string;
  suffix?: string;
  count?: number;
  id: number;
  category: ClientBadgeCategory;
  paged: boolean;
}) {
  const [open, setOpen] = useState(false);
  const queryClient = useQueryClient();
  const changeOpen = (next: boolean) => {
    setOpen(next);
    if (!next && paged) {
      void queryClient.cancelQueries({ queryKey: keys.inbounds.badgeCategory(id, category) });
    }
  };
  const badge = (
    <Tag
      color={color}
      className="client-count-tag"
      style={{ margin: 0, marginRight: 4, padding: '0 2px' }}
      role={paged && count ? 'button' : undefined}
      tabIndex={paged && count ? 0 : undefined}
      aria-expanded={paged && count ? open : undefined}
      onKeyDown={(event) => {
        if (!paged || !count || !['Enter', ' ', 'Escape'].includes(event.key)) return;
        event.preventDefault();
        changeOpen(event.key !== 'Escape' && !open);
      }}
    >
      {count}
      {suffix && ` ${suffix}`}
    </Tag>
  );
  if (paged ? count === 0 : emails.length === 0) return badge;
  return (
    <Popover
      title={title}
      trigger={paged ? 'click' : 'hover'}
      open={open}
      onOpenChange={changeOpen}
      fresh={paged}
      destroyOnHidden
      content={
        open &&
        (paged ? (
          <ClientBadgeDetails key={`${id}:${category}`} id={id} category={category} />
        ) : (
          <ClientBadgeEmails emails={emails} />
        ))
      }
    >
      {badge}
    </Popover>
  );
}
