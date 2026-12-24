import js from '@eslint/js';
import tseslint from 'typescript-eslint';

export default [
  { ignores: ['dist/**', 'dist-ssr/**', 'build/**', '.next/**', 'node_modules/**', 'coverage/**'] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  // These run in the browser as they are, without a build.
  { files: ['public/*.js'], languageOptions: { globals: { document: 'readonly', localStorage: 'readonly', window: 'readonly' } } },
];
