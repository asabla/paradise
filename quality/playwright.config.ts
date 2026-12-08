import { defineConfig } from '@playwright/test';

export default defineConfig({
  use: { baseURL: 'http://127.0.0.1:39761' },
  webServer: {
    command: 'go run ../cmd/paradise-portal --listen 127.0.0.1:39761',
    url: 'http://127.0.0.1:39761/frameworks',
    reuseExistingServer: false
  }
});
