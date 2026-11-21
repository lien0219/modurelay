# Homepage canvas workspace screenshots

`canvas-workspace-light.webp` and `canvas-workspace-dark.webp` are captures of
ModuRelay's actual Infinite Canvas workspace, rendered from the existing
`third_party/infinite-canvas/web/dist` application on 2026-11-16.

The local example project contains text nodes, connections, and two reference
images imported through the application's file input. These screenshots do not
represent a live model request or generated output. No customer data is shown.

Reference images are the existing ThreeUI Community assets
`card-ethos.jpg` and `card-ecostove.jpg`, from
`/threeui/sylva/inner-green-assets/`. Their MIT copyright and license notices
are retained in `/threeui/sylva/licenses/THREEUI-LICENSE.txt`; asset provenance
is documented in `/threeui/sylva/licenses/ASSET-LICENSES.md`.

The application and its bundled dependency notices remain in the existing
Infinite Canvas vendor directory. These raster captures introduce no runtime
dependency or external image requests.

## Homepage provider marks

`providers/openai.svg`, `providers/anthropic.svg`, `providers/gemini.svg`, and
`providers/deepseek.svg` are homepage-local copies of the provider mark paths
already sourced from `@lobehub/icons` Mono.js in
`frontend/src/components/common/ModelIcon.vue`. The package is MIT-licensed;
the resolved version is `@lobehub/icons@4.0.2` from
`https://github.com/lobehub/lobe-icons`, and its notice remains with the
frontend dependency. The package license covers its code; brand display
permission was separately confirmed by the project owner on 2026-11-19. The
files are served from the local frontend bundle and do not load images from
provider domains.

The mapping in `frontend/src/components/home/homeProviderLogos.ts` associates
Claude with Anthropic, Sora with OpenAI, and Veo with Gemini. Other model names
remain text-first until an approved local mark is added. Provider marks are
identifiers only and do not imply endorsement or partnership.
