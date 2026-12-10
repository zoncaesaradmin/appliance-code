import assert from 'node:assert/strict';
import test from 'node:test';
import { compose } from './lib.mjs';
import { providerSettingsOutputs } from './provider-settings.mjs';

test('settings artifacts accept a new section and validate its typed fields offline', async () => {
  const spec = compose();
  spec.components.schemas.ProviderSettings.properties.preferences = {
    type: 'object',
    additionalProperties: false,
    required: ['enabled', 'name', 'limit', 'mode'],
    properties: {
      enabled: { type: 'boolean' },
      name: { type: 'string', minLength: 2 },
      limit: { type: 'integer', minimum: 1, maximum: 50 },
      mode: { type: 'string', enum: ['pickup', 'delivery'] },
    },
  };
  const outputs = await providerSettingsOutputs(spec);
  const [, source] = outputs.find(([path]) => path.endsWith('.mjs'));
  const { settingsSchema, validate } = await import(`data:text/javascript,${encodeURIComponent(source)}`);
  const preferences = { enabled: false, name: 'OK', limit: 20, mode: 'pickup' };
  assert.equal(settingsSchema.properties.preferences.properties.enabled.type, 'boolean');
  assert.equal(validate({ preferences }), true);
  for (const invalid of [{ enabled: 'false' }, { name: '😀' }, { limit: 2.5 }, { mode: 'unknown' }, { extra: true }]) {
    assert.equal(validate({ preferences: { ...preferences, ...invalid } }), false);
  }
});
