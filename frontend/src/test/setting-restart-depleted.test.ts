import { describe, it, expect } from 'vitest';
import { AllSettingSchema, AllSettingResponseSchema } from '@/schemas/setting';
import { AllSetting } from '@/models/setting';

describe('restartXrayOnClientDepleted', () => {
  it('inherits the disable switch when the API value is null', () => {
    for (const inherited of [true, false]) {
      const setting = new AllSetting({
        restartXrayOnClientDisable: inherited,
        restartXrayOnClientDepleted: null,
      });
      expect(setting.restartXrayOnClientDepleted).toBe(inherited);
      expect(AllSettingSchema.safeParse(setting).success).toBe(true);
    }
  });

  it('accepts a null response value and keeps an explicit choice', () => {
    expect(AllSettingResponseSchema.safeParse({ restartXrayOnClientDepleted: null }).success).toBe(
      true,
    );
    const setting = new AllSetting({
      restartXrayOnClientDisable: true,
      restartXrayOnClientDepleted: false,
    });
    expect(setting.restartXrayOnClientDepleted).toBe(false);
  });
});
