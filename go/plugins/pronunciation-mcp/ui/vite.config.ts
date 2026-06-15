import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

const apiTarget = process.env.VITE_LEARNING_API_BASE || 'http://127.0.0.1:18765';

export default defineConfig({
  plugins: [react()],
  server: {
    allowedHosts: ['english.autobytaste.uk'],
    proxy: {
      '/v1': apiTarget,
      '/assess': apiTarget,
      '/assess-transcript': apiTarget,
      '/transcribe': apiTarget,
      '/test-data': apiTarget,
      '/health': apiTarget,
    },
  },
});
