# Web Agent Notes

- This is an independent pnpm Vue 3/Rsbuild app; it has no current integration with the root Go module.
- `src/index.ts` mounts the app and installs the router; route definitions start in `src/router/index.ts`.
- Install with `pnpm install --frozen-lockfile`. Run `pnpm run dev` for the browser-opening server at `http://localhost:3000`.
- Verify with `pnpm run lint`, then `pnpm run build`; build includes `vue-tsc`. There is no test script.
- Use `pnpm exec prettier --check . --end-of-line crlf` for a non-mutating format check. The tree uses CRLF line endings, so the default (LF) flags every file on EOL alone; with `--end-of-line crlf` the only genuine baseline failure is `rsbuild.config.ts`. `pnpm run format` rewrites the whole subtree.
- Do not edit `dist/` or `node_modules/`; both are generated and ignored.
