import { describe, expect, it } from 'vitest';
import { zoneSaveIntent } from './editor-state.js';

describe('zoneSaveIntent', () => {
  it('creates when no saved zone is selected', () => {
    expect(zoneSaveIntent(null, { id: 'draft-1' })).toBe('create');
  });

  it('updates when editing the selected saved boundary', () => {
    expect(zoneSaveIntent({ id: 'zone-1' }, { id: 'zone-1' })).toBe('update');
  });

  it('detects a newly drawn boundary while a saved zone remains selected', () => {
    expect(zoneSaveIntent({ id: 'zone-1' }, { id: 'draft-2' })).toBe('replace');
  });
});
