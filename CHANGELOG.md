# CHANGELOG

## 1.0.1 (2026-12-27)

- Infobulles d'onglets de flux : `qt/stream_page.cpp` passe les trois titres distants par `toHtmlEscaped()` dans `setTabToolTip` (création, mise à jour du libellé, rafraîchissement des titres) pour empêcher Qt d'interpréter du HTML (`<img src=...>`) au survol ; test headless `qt/viewer_fullscreen_test.cpp` étendu (création et mise à jour avec un titre HTML : `&lt;img`/`&lt;b&gt;` présents, tags bruts absents). Vérification locale non rejouée : Qt 5.15.2 est absent de l'environnement. Rollback : revert du commit.
- Limite de spectateurs : `helper/internal/native` ajoute `joinReq.slotReserved` et `publishViewerCountLocked()` pour compter les acceptations en cours (auto et manuelles via `OnAccept`) en plus de `pubPeers` ; `onJoinRequest` réserve le créneau avant l'acceptation asynchrone et `callAccept` libère la réservation en cas d'échec ou de demande invalide, empêchant des demandes simultanées sur un flux public de dépasser `viewer_limit` ; tests `TestPublicViewerLimitCountsPendingAcceptances` (deux demandes simultanées, limite 1 : une seule réservée, l'autre refusée avec `decision=0`) et assertions de libération dans `TestCoverCallsAcceptCandidateWatchAndAnswer`. Exécution locale non rejouée : Go est absent de l'environnement. Rollback : revert du commit.

## 1.0.0 (2026-12-26)

- Version publique initiale de Relai : partage d'ecran TeamSpeak 6 (WebRTC P2P) natif dans TeamSpeak 3.
- Plugin `relai.dll`, interface Qt `relai-qt.dll`, capture audio `relai-audio.exe`, encodage et decodage FFmpeg.
- Actions personnalisees dans la barre d'outils TeamSpeak 3, filtre des logs apres lancement du stream, rafraichissement des spectateurs a la connexion WebRTC.
- Build et tests via CMake/CTest et `scripts\relai.bat`.
