# Credits & Third-Party Notices

Freelands is made possible in large part by generous creators sharing high-quality open assets. The structured machine-readable version of this file lives in [data/credits.json](data/credits.json).

---

## 3D Assets & Animations

### Quaternius

- **Website:** <https://quaternius.com>
- **Support on Patreon:** <https://www.patreon.com/quaternius>
- **License:** [CC0 1.0 Universal (Public Domain Dedication)](https://creativecommons.org/publicdomain/zero/1.0/)

Although CC0 does not legally require attribution, we warmly credit **Quaternius** for creating the stylized medieval fantasy kits, characters, and animations that bring Freelands to life.

| Pack | Edition | Used In | Modifications |
|---|---|---|---|
| **Medieval Village MegaKit** | Standard | `data/stages/coastal_town_square/`, `data/stages/inn/` | Kitbashed and assembled into stages, decimated, merged by material, texture-compressed, quantized (`KHR_mesh_quantization`), and re-exported as `.glb`. |
| **Fantasy Props MegaKit** | Standard | `data/stages/coastal_town_square/`, `data/stages/inn/` | Placed and assembled into stages, decimated, merged by material, texture-compressed, quantized (`KHR_mesh_quantization`), and re-exported as `.glb`. |
| **Stylized Nature MegaKit** | Standard | `data/stages/coastal_town_square/` | Placed across terrain (bark decimated; foliage cards preserved), merged by material, texture-compressed with alpha `MASK` patching, quantized, and re-exported as `.glb`. |
| **Universal Base Characters** | Standard | `data/assets/characters/` | Combined with modular outfits (hidden body geometry trimmed), joined into single `SkinnedMesh` presets, decimated (~11k → ~4k tris), texture-compressed, and re-exported as `.glb`. |
| **Modular Character Outfits - Fantasy** | Standard | `data/assets/characters/` | Fitted onto base character rigs, joined into single `SkinnedMesh` presets, decimated (~11k → ~4k tris), texture-compressed, and re-exported as `.glb`. |
| **Universal Animation Library** | Standard | `data/assets/characters/animations.glb` | Selected shared gameplay clips, stripped unused finger animation tracks, and re-exported as `animations.glb`. |

---

## Typography

| Font | Creator | Package | License |
|---|---|---|---|
| **Cinzel** | [Natanael Gama](https://fonts.google.com/specimen/Cinzel) | `@fontsource/cinzel` | [SIL Open Font License 1.1](https://openfontlicense.org/) |
| **Inter** | [Rasmus Andersson](https://rsms.me/inter/) | `@fontsource/inter` | [SIL Open Font License 1.1](https://openfontlicense.org/) |

---

## Maintaining Credits

When adding or replacing third-party assets (3D kits, textures, audio, or fonts):

1. Update [data/credits.json](data/credits.json) so future in-game Credits screens stay accurate.
2. Mirror the update in this file (`CREDITS.md`).
3. Keep raw downloaded third-party source packs inside `data/kitbash/` (which is gitignored) so non-redistributable raw archives are never committed.
