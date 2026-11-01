# Art and font credits

Everything here is served from this site; nothing is fetched from another host.
The code that uses these files is under the repository's Apache-2.0 licence.

## Paper grain: `paper.webp`

- What: seamless paper grain tile for the page background, 512x512, greyscale.
- Source: [Paper 002](https://ambientcg.com/view?id=Paper002) from ambientCG,
  file `Paper002_1K-JPG.zip`, downloaded 2026-11-02.
- Author: ambientCG (no individual creator is named on the asset page).
- Licence: [CC0 1.0 Universal](https://docs.ambientcg.com/license/).
- Credit: Created using Paper 002 from ambientCG.com, licensed under the
  Creative Commons CC0 1.0 Universal License.
- Changes: colour map converted to greyscale, resized to 512x512, large-scale
  shading removed, contrast doubled, mean centred on mid-grey, encoded as WebP.

## Display font: `../fonts/oan-quan-display-*.woff2`

- What: Lora Bold, Latin and Vietnamese subsets, under the name Oan Quan Display.
- Source: [Lora](https://fonts.google.com/specimen/Lora), files from the npm
  package [`@fontsource/lora`](https://www.npmjs.com/package/@fontsource/lora)
  5.3.0.
- Author: The Lora Project Authors; designer Cyreal.
- Licence: SIL Open Font License 1.1, with Reserved Font Name "Lora". The full
  text is in [`../fonts/OFL-Lora.txt`](../fonts/OFL-Lora.txt).
- Changes: a modified version (subsetted webfont) must not present the reserved
  name, so the family and font names were replaced by "Oan Quan Display". Glyphs,
  character map and copyright record are unchanged. This font stays under the
  OFL, not the repository's licence.

## AI-generated images

`ground.webp` and `nia.webp` are AI-generated. They are not the work of a human
artist and do not copy a named print or artist.

- Tool: Antigravity CLI (`agy`) 1.4.12, image-generator subagent, generated
  2026-11-02. The model is `gemini-3.1-flash-image` as named in the tool's quota
  message; not otherwise confirmed.
- Licence: distributed under the repository's Apache-2.0 licence to the extent
  any rights exist, since AI output may not be copyrightable in some
  jurisdictions.

### `ground.webp`

Packed-earth ground under the board and the home hero, 1400x560. Edited: cropped
to 5:2, resized, lightly sharpened, encoded as WebP. Prompt:

> A completely flat, top-down painted texture of packed, swept bare earth in a traditional village yard, filling the entire 16:9 frame edge to edge with seamless background texture. Dominant color is very dark umber brown, earthy deep raw umber (#482c1b), with subtle organic variations. Fine sandy grain texture with soft, cloudy mottling of slightly lighter and darker matte brown, resembling dry compacted soil dabbed with a matte sponge. Gentle, very faint, wide, low-contrast sweeping arcs suggesting a swept dirt courtyard. Extremely low contrast throughout the entire image, perfectly uniform and evenly lit diffuse ambient illumination without any hot spots, vignette, specular shine, or cast shadows. Folk art illustration printmaking aesthetic, matte gouache woodblock print texture, completely flat 2D surface. Strictly avoid any stones, pebbles, gravel, grass, cracks, distinct lines, grid, wood grain, leather grain, scratches, white specks, fabric weaves, orange hues, 3D rendering, or photographic realism. Completely borderless and frameless, no text, no watermark, no signatures.

### `nia.webp`

Woven nia basket in the score bars, 180x120 with transparency. Edited: green
background replaced by an oval mask, centre of the weave enlarged 2.1 times and
rim widened so both read at 60x40, dark outlines added, contrast raised 1.15
times, resized, encoded as WebP. Prompt:

> A single empty, shallow, clearly elongated oval woven bamboo winnowing tray (traditional Vietnamese nia), viewed from directly above with a very slight tilt angle. The tray has a distinct elongated oval shape with width approximately 1.5 times its height. The interior base features a meticulous, tight crosshatch basketweave pattern with interwoven pale natural bamboo and darker bamboo strips. The perimeter has a neat, thin bound bent-bamboo rim stitched with fine cane ties. The empty tray is centrally composed and fills the landscape frame almost edge to edge. The background is a completely flat, pure, solid uniform bright chroma green (#00FF00), with zero cast shadows, no ground plane, no gradient, and no reflections under the tray. Style: traditional Vietnamese folk woodblock print art style, flat matte earthy gouache colours, soft woodblock texture, completely flat even lighting, zero gloss, not a 3D render, not a photo, no text, no letters, no numbers, no watermark, no signature, no border.
