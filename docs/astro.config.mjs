// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import starlightLlmsTxt from 'starlight-llms-txt';
import icon from 'astro-icon';

export default defineConfig({
  site: 'https://dxai.dev',
  trailingSlash: 'ignore',
  integrations: [
    icon({
      include: {
        'simple-icons': [
          'cursor',
          'claude',
          'openai',
          'googlegemini',
          'visualstudiocode',
          'githubcopilot',
          'google',
        ],
        lucide: ['terminal'],
      },
    }),
    starlight({
      title: 'dxai',
      description:
        'Start any coding agent with a safe, ready-made setup: skills, plugins and MCP servers from verified publishers.',
      logo: { src: './src/assets/dxai-logo.png', alt: 'dxai' },
      favicon: '/favicon-512.png',
      head: [
        // Apple touch icon (home-screen bookmark).
        {
          tag: 'link',
          attrs: { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' },
        },
        // Open Graph / Twitter link-preview card. Absolute URLs are required by
        // crawlers — the full brand logo on a dark card.
        {
          tag: 'meta',
          attrs: { property: 'og:image', content: 'https://dxai.dev/og.png' },
        },
        { tag: 'meta', attrs: { property: 'og:image:width', content: '1200' } },
        { tag: 'meta', attrs: { property: 'og:image:height', content: '630' } },
        { tag: 'meta', attrs: { name: 'twitter:card', content: 'summary_large_image' } },
        {
          tag: 'meta',
          attrs: { name: 'twitter:image', content: 'https://dxai.dev/og.png' },
        },
      ],
      customCss: [
        '@fontsource/ibm-plex-sans/400.css',
        '@fontsource/ibm-plex-sans/500.css',
        '@fontsource/ibm-plex-sans/600.css',
        '@fontsource/ibm-plex-mono/400.css',
        '@fontsource/ibm-plex-mono/500.css',
        '@fontsource/ibm-plex-mono/600.css',
        './src/styles/landing.css',
      ],
      components: {
        Hero: './src/components/Hero.astro',
        Banner: './src/components/Banner.astro',
      },
      social: [
        { icon: 'github', label: 'GitHub', href: 'https://github.com/nandha-kumar-hajari/dxai' },
      ],
      editLink: {
        baseUrl: 'https://github.com/nandha-kumar-hajari/dxai/edit/main/docs/',
      },
      lastUpdated: true,
      plugins: [
        starlightLlmsTxt({
          exclude: ['guide/**', 'reference/**', 'registry/**', 'internals/**', 'changelog'],
          demote: ['guide/**', 'reference/**', 'registry/**', 'internals/**', 'changelog'],
        }),
      ],
      sidebar: [
        {
          label: 'Start',
          items: [
            { slug: 'start/install' },
            { slug: 'start/first-session' },
            { slug: 'start/your-setup' },
            { slug: 'start/projects' },
            { slug: 'start/editors' },
            { slug: 'start/safety' },
          ],
        },
        {
          label: 'Reference',
          items: [
            { slug: 'start/commands' },
            { slug: 'start/agents' },
            { slug: 'start/troubleshooting' },
            { slug: 'start/from-1x' },
          ],
        },
        {
          label: 'Contributing and dev mode',
          link: 'https://github.com/nandha-kumar-hajari/dxai/blob/main/CONTRIBUTING.md',
        },
        // The retired npm version. Its pages keep their addresses, and
        // Banner.astro marks each of them.
        {
          label: 'dxai-cli 1.x (retired)',
          collapsed: true,
          items: ['guide', 'reference', 'registry', 'internals'].map((directory) => ({
            label: { guide: 'Guide', reference: 'Reference', registry: 'Registry', internals: 'Internals' }[directory],
            collapsed: true,
            autogenerate: { directory },
          })),
        },
        { label: 'Changelog', slug: 'changelog' },
      ],
    }),
  ],
});
