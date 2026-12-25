import { Form } from 'antd';
import { FormProvider, useForm } from 'react-hook-form';
import { describe, expect, it, vi } from 'vitest';
import { fireEvent, screen } from '@testing-library/react';

import AmneziawgFields from '@/pages/inbounds/form/protocols/amneziawg';
import { HttpUtil, Msg } from '@/utils';
import { makeTestQueryClient, renderWithProviders } from './test-utils';

function Harness({ onGenerate }: { onGenerate: (version?: string) => void }) {
  const form = useForm({
    defaultValues: {
      settings: { server: { kernelMode: false, jc: 5, s1: 30, s2: 45 } },
    },
  });
  return (
    <FormProvider {...form}>
      <Form>
        <AmneziawgFields
          awgPubKey="public-key"
          regenInboundAwg={() => {}}
          regenInboundAwgObfuscation={onGenerate}
        />
      </Form>
    </FormProvider>
  );
}

describe('AmneziaWG obfuscation version selector', () => {
  it('calls the generator with the selected client version', async () => {
    vi.spyOn(HttpUtil, 'get').mockResolvedValue(
      new Msg(true, '', { ready: true, blockers: [] }) as never,
    );
    const onGenerate = vi.fn();
    renderWithProviders(<Harness onGenerate={onGenerate} />, {
      queryClient: makeTestQueryClient(),
    });

    fireEvent.click(await screen.findByText('1.0'));
    expect(onGenerate).toHaveBeenCalledWith('1.0');
  });
});
