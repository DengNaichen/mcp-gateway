# sv

Everything you need to build a Svelte project, powered by [`sv`](https://github.com/sveltejs/cli).

## Creating a project

If you're seeing this, you've probably already done this step. Congrats!

```sh
# create a new project
npx sv create my-app
```

To recreate this project with the same configuration:

```sh
# recreate this project
npx sv@1.7.1 create --template minimal --types ts --add tailwindcss="plugins:none" sveltekit-adapter="adapter:static" --no-download-check --install npm /Users/nd/Developer/mcp-gateway/.worktrees/prototype-landing-page/landing
```

## Adding features

Add features to your project with `sv add`:

```sh
npx sv add
```

For example, to add Tailwind CSS:

```sh
npx sv add tailwindcss
```

## Developing

Once you've created a project and installed dependencies with `npm install` (or `pnpm install` or `yarn`), start a development server:

```sh
npm run dev

# or start the server and open the app in a new browser tab
npm run dev -- --open
```

## Building

To create a production version of your app:

```sh
npm run build
```

You can preview the production build with `npm run preview`.

## Deploying

The [CI workflow](../.github/workflows/ci.yml) checks and builds the site on
pull requests that change it. The [deployment workflow](../.github/workflows/landing.yml)
builds and deploys to Vercel production when the site or deployment workflow
changes on `main`. It can also be run manually from `main`.

In the repository's GitHub Actions settings, set the `VERCEL_TOKEN` secret
with deployment access to the `mcp-gateway` project in Daniel's projects.
