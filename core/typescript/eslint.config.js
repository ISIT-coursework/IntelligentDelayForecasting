import ts from "typescript-eslint";
import hooks from "eslint-plugin-react-hooks";
import a11y from "eslint-plugin-jsx-a11y";
import importX from "eslint-plugin-import-x";
export default ts.config(
  {
    ignores: [
      "**/dist/**",
      "**/node_modules/**",
      ".yarn/**",
      "libs/api/src/gen/**",
      "**/public/**",
      "**/test-results/**",
    ],
  },
  {
    files: ["{libs,apps}/**/*.{ts,tsx}"],
    extends: ts.configs.recommendedTypeChecked,
    languageOptions: {
      parserOptions: {
        project: ["./apps/web/tsconfig.json", "./libs/api/tsconfig.json"],
        tsconfigRootDir: import.meta.dirname,
      },
    },
    plugins: { "react-hooks": hooks, "jsx-a11y": a11y, "import-x": importX },
    rules: {
      ...a11y.flatConfigs.recommended.rules,
      "react-hooks/rules-of-hooks": "error",
      "react-hooks/exhaustive-deps": "error",
      "no-console": ["error", { allow: ["warn", "error"] }],
      "no-eval": "error",
      "no-restricted-syntax": ["error", 'JSXAttribute[name.name="dangerouslySetInnerHTML"]'],
      "@typescript-eslint/switch-exhaustiveness-check": "error",
      "import-x/no-restricted-paths": [
        "error",
        {
          zones: [
            { target: "./libs", from: "./apps" },
            { target: "./apps/web/src/**/ui/**", from: "./apps/web/src/shared/api" },
          ],
        },
      ],
    },
  },
  {
    files: ["**/ui/**/*.tsx"],
    rules: {
      "no-restricted-imports": [
        "error",
        { patterns: [{ group: ["@/shared/api/*", "@idf/api"], allowTypeImports: true }] },
      ],
    },
  },
);
