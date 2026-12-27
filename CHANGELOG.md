# CHANGELOG

## 1.0.1 (2026-12-27)

- Infobulles d'onglets de flux : `qt/stream_page.cpp` passe les trois titres distants par `toHtmlEscaped()` dans `setTabToolTip` (création, mise à jour du libellé, rafraîchissement des titres) pour empêcher Qt d'interpréter du HTML (`<img src=...>`) au survol ; test headless `qt/viewer_fullscreen_test.cpp` étendu (création et mise à jour avec un titre HTML : `&lt;img`/`&lt;b&gt;` présents, tags bruts absents). Vérification locale non rejouée : Qt 5.15.2 est absent de l'environnement. Rollback : revert du commit.
- Limite de spectateurs : `helper/internal/native` ajoute `joinReq.slotReserved` et `publishViewerCountLocked()` pour compter les acceptations en cours (auto et manuelles via `OnAccept`) en plus de `pubPeers` ; `onJoinRequest` réserve le créneau avant l'acceptation asynchrone et `callAccept` libère la réservation en cas d'échec ou de demande invalide, empêchant des demandes simultanées sur un flux public de dépasser `viewer_limit` ; tests `TestPublicViewerLimitCountsPendingAcceptances` (deux demandes simultanées, limite 1 : une seule réservée, l'autre refusée avec `decision=0`) et assertions de libération dans `TestCoverCallsAcceptCandidateWatchAndAnswer`. Exécution locale non rejouée : Go est absent de l'environnement. Rollback : revert du commit.
- Signalisation WebRTC distante : `helper/internal/native/events.go` ignore les messages d'un client qui n'est pas un spectateur accepté ou en cours d'acceptation ; `helper/internal/media/signaling_limits.go`, `publish_peers.go` et `view.go` bornent les réponses et candidats précoces, les files par spectateur et les candidats de visionnage (64 pairs, 32 candidats en attente, 64 candidats acceptés, SDP 16 Kio, candidat 2048 octets). Tests de régression dans `signaling_limits_test.go` et `signaling_access_test.go`. Rollback : `git revert b86ec5e 1805027`.
- Visionnage multi-pistes : `viewSession.admitTrack` et `handleViewTrack` n'acceptent qu'une piste vidéo et une piste audio par session, les pistes surnuméraires étant ignorées avant de démarrer `ffmpeg.exe` ; test de régression `view_track_limits_test.go` et journalisation des lancements dans le helper média. Rollback : `git revert 532cf4b`.
- Analyse des périphériques DirectShow : `parseDShowDevices` calcule les indices de parenthèses sur la chaîne déjà passée en minuscules ; test de régression `cameras_security_test.go` sur un nom contenant `U+0130`. Rollback : `git revert 3d741c4`.
- Audit de sécurité applicatif : rapport `docs/dev/SECURITY-AUDIT.md`, `docs/dev/evidence-map.md`, `docs/dev/metrics-baseline.md` et ADR 0001 à 0003 dans `docs/dev/adr/`. Vérifications exécutées : `scripts\relai.bat test` (Go, C, Qt 5/5), `race`, `lint` (0 problème), `build`, fuzzing Go ciblé et requête OSV (0 avis sur les modules épinglés).

## 1.0.0 (2026-12-26)

- Version publique initiale de Relai : partage d'ecran TeamSpeak 6 (WebRTC P2P) natif dans TeamSpeak 3.
- Plugin `relai.dll`, interface Qt `relai-qt.dll`, capture audio `relai-audio.exe`, encodage et decodage FFmpeg.
- Actions personnalisees dans la barre d'outils TeamSpeak 3, filtre des logs apres lancement du stream, rafraichissement des spectateurs a la connexion WebRTC.
- Build et tests via CMake/CTest et `scripts\relai.bat`.
