import { defineConfig } from 'vitest/config';

export default defineConfig({
  test: {
    environment: 'jsdom',
    coverage: {
      enabled: true,
      clean: false, // Each runner creates a fresh directory containing run metadata.
      provider: 'v8',
      include: ['src/**/*.{ts,tsx}'],
      exclude: ['src/**/*.test.{ts,tsx}', 'src/**/*.d.ts', 'src/openapi-types.ts'],
      reportsDirectory: process.env.UI_COVERAGE_DIR || '../../.run/verification/react',
      reporter: ['text', 'json', 'json-summary', 'html', 'lcov'],
    },
  },
});
