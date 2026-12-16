import { defineConfig } from 'vitest/config';

// maxWorkers: several teams' runs share one machine
export default defineConfig({ test: { environment: 'node', include: ['test/**/*.test.ts'], maxWorkers: 2 } });
