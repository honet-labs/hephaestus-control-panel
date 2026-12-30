// Flat config. Correctness rules only: Prettier owns formatting, so lint and
// format never fight over the same lines.
import js from '@eslint/js';
import pluginVue from 'eslint-plugin-vue';
import globals from 'globals';
import tseslint from 'typescript-eslint';

export default [
  { ignores: ['dist/**', 'node_modules/**'] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  ...pluginVue.configs['flat/recommended'],
  {
    files: ['**/*.{ts,vue,mjs}'],
    languageOptions: {
      ecmaVersion: 'latest',
      sourceType: 'module',
      // { browser, node } because a few utilities touch Buffer/process.
      globals: { ...globals.browser, ...globals.node },
    },
    rules: {
      // Dynamic HTML is rendered in a few reviewed places (ANSI container logs,
      // JSON highlighters). Review any new v-html; see docs/OSS-ROADMAP.md.
      'vue/no-v-html': 'off',
      'vue/multi-word-component-names': 'off',
      'vue/require-default-prop': 'off',
      // Layout rules would duplicate Prettier.
      'vue/max-attributes-per-line': 'off',
      'vue/singleline-html-element-content-newline': 'off',
      'vue/html-self-closing': 'off',
      'vue/attributes-order': 'off',
      'vue/html-indent': 'off',
      'vue/html-closing-bracket-newline': 'off',
      'vue/first-attribute-linebreak': 'off',
      '@typescript-eslint/no-explicit-any': 'off',
      '@typescript-eslint/no-unused-vars': [
        'error',
        { argsIgnorePattern: '^_', varsIgnorePattern: '^_', caughtErrors: 'none' },
      ],
      'no-empty': ['error', { allowEmptyCatch: true }],
      // ANSI escape and JSON highlighters legitimately match control characters.
      'no-control-regex': 'off',
      // Quoting is Prettier's job; some placeholders need single quotes.
      'vue/html-quotes': 'off',
    },
  },
  {
    files: ['**/*.vue'],
    languageOptions: { parserOptions: { parser: tseslint.parser } },
  },
  {
    // Terminal worker runs in a Worker scope.
    files: ['public/**/*.js'],
    languageOptions: { globals: { ...globals.worker } },
  },
];
