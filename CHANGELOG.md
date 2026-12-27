# CHANGELOG

## 1.0.1 (2026-12-27)

- Infobulles d'onglets de flux : `qt/stream_page.cpp` passe les trois titres distants par `toHtmlEscaped()` dans `setTabToolTip` (creation, mise a jour du libelle, rafraichissement des titres) pour empecher Qt d'interpreter du HTML (`<img src=...>`) au survol ; test headless `qt/viewer_fullscreen_test.cpp` etendu (creation et mise a jour avec un titre HTML : `&lt;img`/`&lt;b&gt;` presents, tags bruts absents). Verification locale non rejouee : Qt 5.15.2 est absent de l'environnement. Rollback : revert du commit.

## 1.0.0 (2026-12-26)

- Version publique initiale de Relai : partage d'ecran TeamSpeak 6 (WebRTC P2P) natif dans TeamSpeak 3.
- Plugin `relai.dll`, interface Qt `relai-qt.dll`, capture audio `relai-audio.exe`, encodage et decodage FFmpeg.
- Actions personnalisees dans la barre d'outils TeamSpeak 3, filtre des logs apres lancement du stream, rafraichissement des spectateurs a la connexion WebRTC.
- Build et tests via CMake/CTest et `scripts\relai.bat`.
