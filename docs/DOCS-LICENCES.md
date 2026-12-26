# Licences et conformité GPL-3.0-or-later

Relai est distribué sous **GNU General Public License v3.0 ou ultérieure** (`GPL-3.0-or-later`, texte dans `LICENSE`).

## Dépendances

| Composant | Version / source | Licence | Compatible GPLv3 |
|---|---|---|---|
| Code Relai (`helper/`, `qt/`, `native/`, `plugin/`, `scripts/`) | dépôt Relai | GPL-3.0-or-later | oui |
| Go | 1.27.5 | BSD-3-Clause | oui |
| `github.com/honeybbq/teamspeak-go` | v1.0.0-beta.29 | MIT | oui |
| `github.com/pion/*` (webrtc, ice, turn, rtp, dtls, sctp, srtp, sdp, stun, ...) | versions de `helper/go.mod` | MIT | oui |
| `github.com/google/uuid` | v1.6.0 | BSD-3-Clause | oui |
| `github.com/oasisprotocol/curve25519-voi` | 2026-11-24 | BSD-3-Clause | oui |
| `github.com/tink-crypto/tink-go/v2` | v2.9.0 | Apache-2.0 | oui |
| `github.com/wlynxg/anet` | v0.0.5 | BSD-3-Clause | oui |
| `golang.org/x/*`, `google.golang.org/protobuf` | versions de `helper/go.mod` | BSD-3-Clause | oui |
| `github.com/stretchr/testify` | v1.12.1 (tests) | MIT | oui |
| Qt 5.15.2 (Core, Gui, Widgets, Sql) | DLL dynamiques `msvc2019_64` | LGPL-3.0 | oui (liaison dynamique) |
| FFmpeg (`ffmpeg.exe`, `relai-video.dll`) | 9.1, configuré avec `--enable-gpl` | GPL-2.0-or-later | oui (clause « or later ») |
| x264 (lié statiquement dans `ffmpeg.exe` et `relai-video.dll`) | commit `c24e06c2` | GPL-2.0-or-later | oui |
| libvpx, libaom, dav1d, Opus | versions dans `docs/DOCS-FFMPEG.md` | BSD (2 ou 3 clauses) | oui |
| nv-codec-headers | 13.1.15.0 | MIT | oui |

## Points de conformité

- **FFmpeg GPL** : `ffmpeg.exe` et `relai-video.dll` sont des œuvres dérivées GPL (liaison statique de x264 et de composants activés par `--enable-gpl`). Toute distribution des binaires doit être accompagnée du code source correspondant ou d'une offre de code source, y compris les modifications locales décrites dans `docs/DOCS-FFMPEG.md` (`scale_d3d11`, `vsrc_ddagrab.c`) avec les versions et empreintes des sources amont.
- **Qt LGPLv3** : les DLL Qt restent séparées (`Qt5Core.dll`, `Qt5Gui.dll`, `Qt5Widgets.dll`, `Qt5Sql.dll`), ce qui permet la reliaison. Ne pas lier Qt statiquement sans revoir cette analyse.
- **Assets audio** (`assets/stream-*.mp3`) : encodés avec LAME 3.100, sans tag d'auteur ni source tierce.
- **Marque** : Relai n'est pas affilié à TeamSpeak Systems.