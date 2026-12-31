# Architecture

Relai apporte le partage d'écran et le visionnage TeamSpeak 6 (WebRTC P2P) à TeamSpeak 3 3.6.2 sous Windows x64, sans bot ni second client. Le plugin s'injecte dans le processus TeamSpeak 3, réutilise la session existante et ajoute une interface Qt dans le panneau droit.

## Vue d'ensemble

| Composant | Rôle |
|---|---|
| `relai.dll` | Plugin TeamSpeak 3 (Go `-buildmode=c-shared` + shim C) : hooks de la session TS3, protocole stream TS6, WebRTC Pion, orchestration média |
| `relai-qt.dll` | Interface Qt 5.15.2 chargée par le plugin dans le processus TS3 : onglets `Informations` et `Stream`, lecteurs, dialogues |
| `relai-audio.exe` | Capture audio système hors processus TeamSpeak (WASAPI process loopback) |
| `ffmpeg.exe` | Capture, encodage et décodage vidéo/audio (H.264, VP8, VP9, AV1, Opus) |
| `relai-video.dll` | Pipeline de publication vidéo natif pour les sources moniteur/écran avec NVENC |

Les données utilisateur sont stockées dans `%APPDATA%\relai` (`config.json`, `plugin.log`, `qt.log`). Seul TeamSpeak 3.6.2 build 1695203293 est accepté par le verrou de version du plugin. Les RVA, hooks et offsets internes dépendant du binaire TS3 sont isolés dans la table de compatibilité `helper/cmd/ts3plugin/ts3_compat.c` (une entrée par version TS3, sélectionnée par chaîne de version et couverte par les tests C, Go et Qt).

Au chargement, `relai.dll` est épinglée dans le processus (`GetModuleHandleExW` avec `GET_MODULE_HANDLE_EX_FLAG_PIN`) : TeamSpeak 3 ne peut pas démonter le module Go pendant que ses threads runtime sont encore actifs.

À l'arrêt, `qtToolbarShutdown()` retire les actions Relai de la table TS3 sans appeler `RebuildToolbar`, qui n'est pas sûr pendant la fermeture du client.

## Topologie d'exécution

```text
ts3client_win64.exe (processus TeamSpeak 3, Qt 5.15.2)
  +-- relai-qt.dll (C++/Qt)
  |     - panneau droit : onglets Informations | Stream
  |     - page Stream, lecteurs, pastille LIVE, dialogues partage/réglages
  |     - pont C vers Go : relaiqt_set_state/frame/..., relaiqt_command/free
  +-- relai.dll (Go c-shared + shim C)
        +-- plugin.c : exports TS3, hooks de session, pont C
        +-- cmd/ts3plugin : cycle de vie, routeur multi-sessions, pont Qt
        +-- internal/native : protocole TS6 sur la session TS3
        +-- internal/media : WebRTC Pion, FFmpeg, Opus, audio, trames vidéo
        +-- internal/protocol, internal/streamspec, internal/config, internal/desktop
  +-- processus externes lancés par le plugin
        - ffmpeg.exe
        - relai-audio.exe
```

## Modules Go

| Module | Responsabilité |
|---|---|
| `internal/protocol` | DTO des commandes et notifications stream TS6, type `PublishSource` |
| `internal/streamspec` | Valeurs, bornes, listes canoniques et normalisation des options de publication |
| `internal/appdirs` | Résolution et migration du dossier de données utilisateur |
| `internal/config` | Schéma, valeurs par défaut et lecture/écriture atomique de `config.json` |
| `internal/media` | Moteur média : publication, visionnage, WebRTC, encodeurs, audio, trame courante, statistiques |
| `internal/native` | Session TS6 sur la connexion TS3 : parsing, commandes, état des flux, clients et demandes |
| `internal/desktop` | Énumération des moniteurs et fenêtres Windows pour les sources de capture |
| `internal/archtest` | Garde-fous d'architecture exécutés par `go test` |

`cmd/ts3plugin` compose ces modules et gère le cycle de vie du plugin, le pont Qt, les outils de développement et le contrôle des mises à jour GitHub (`update_check.go`, `update_state.go`, `update_install.go`, `update_zip.go`, `update_repo.go`). `plugin.c` fournit les exports TeamSpeak 3, les hooks de session et le menu `Plugins > Relai vX.Y.Z`.

Règles de dépendances :

- aucun paquet `internal/*` n'importe `cmd/*` ni `qt` ;
- `internal/protocol`, `internal/appdirs` et `internal/streamspec` n'importent aucun autre paquet interne ;
- `internal/config` ne dépend que de `internal/streamspec` ;
- `internal/media` ne dépend que de `internal/appdirs`, `internal/protocol` et `internal/streamspec` ;
- `internal/appdirs` est l'unique propriétaire des noms de dossiers utilisateur ;
- `internal/ui` n'existe pas : l'interface canonique est `qt/`.

## Module Qt

Le module `qt/relai-qt.dll` utilise Qt 5.15.2 (MSVC 2019 x64) sans `moc` ni `Q_OBJECT`.

| Fichier | Responsabilité |
|---|---|
| `qt/relaiqt.cpp` | Runtime du module : files état/frame, timers, exports C `relaiqt_*` |
| `qt/qt_bridge.cpp/.h` | Dossier de données Qt, logs, envoi des commandes vers Go |
| `qt/qt_panels.cpp/.h` | Injection dans les panneaux TeamSpeak, distribution état/frame, onglets et lecteurs |
| `qt/live_tree.cpp/.h` | Pastille de direct dans l'arbre des canaux |
| `qt/stream_page.cpp`, `qt/stream_settings.cpp` | Onglet Stream, onglets lecteurs, paramètres du stream |
| `qt/stream_tab_label.cpp/.h` | Libellé de l'onglet `Stream (Relai vX.Y.Z)` et alerte de mise à jour |
| `qt/stream_fullscreen.cpp/.h` | Lecteur plein écran embarqué |
| `qt/widgets.cpp/.h`, `qt/theme.cpp/.h` | Widgets vidéo et thème TeamSpeak |
| `qt/dialogs.cpp`, `qt/context_menu.cpp`, `qt/viewer_menu.cpp`, `qt/video_info.cpp` | Dialogues de partage/réglages, menus contextuels, informations vidéo |
| `qt/stream_options.h`, `qt/stream_options_generated.h` | Options et conversions de débit générées depuis `internal/streamspec` |
| `qt/qt_contract_generated.h` | Constantes, DTO et parseurs du pont Go/Qt générés depuis `docs/contracts/qt-bridge.json` |

`CMakeLists.txt` (`set(RELAI_QT_SOURCES)`) est la liste canonique des sources du module.

Le panneau droit injecté n'impose aucune taille minimale au splitter TS3 (`CollapsiblePane`). Les piles `ActivePageStack` ne dimensionnent le conteneur que d'après la page courante et les pages `ScrollPage` défilent verticalement lorsque leur hauteur disponible devient insuffisante, y compris la page `Informations` qui héberge l'`InfoFrame` et les pages de l'onglet `Stream` (liste, lecteur, paramètres, réglages, statistiques et logs).

## Flux de données

- Paquet TS3 déchiffré → hook C → worker Go → `native.App.OnPacket` → mise à jour de l'état → notification → `pushQtState()` → `relaiqt_set_state` → interface.
- Image décodée → `media.Manager.setFrame` → `relaiqt_set_frame` → timer GUI 8 ms → `QImage` → lecteur de l'onglet actif.
- Action utilisateur → commande Qt → `goTs3QtCommand` → routeur de sessions → `native.App` → `media.Manager` ou commande TS6 → notification → état poussé.
- Chargement du plugin → initialisation du dossier runtime → chargement de `relai-qt.dll` depuis le dossier des plugins → injection des panneaux dans chaque vue serveur.
- Contrôle des mises à jour : lancement (si `showUpdateAlert`) → GET `https://api.github.com/repos/damienguyot/relai/releases/latest` → parsing du tag `vX.Y.Z-tsA.B.C` → comparaison version TS3 locale puis version plugin → état `updateVersion` → onglet `Stream` jaune. Vérification manuelle → popup native → téléchargement de `relai.zip` depuis le dépôt codé en dur → contrôle SHA256 → extraction sécurisée dans un dossier temporaire → script PowerShell qui attend la fermeture de TeamSpeak, remplace les fichiers du dossier plugins et relance TeamSpeak 3.

## Contrats

### Pont Qt / Go

- Commandes C++ vers Go : `watch`, `leave`, `set_sound`, `set_volume`, `set_options`, `share`, `stop_share`, `toggle_pause`, `accept`, `deny`, `list_sources`, `hardware_codecs`.
- Sorties Go vers Qt : `relaiqt_init` (dossier de données et version TS3 pour sélectionner le profil de compatibilité), `relaiqt_shutdown`, `relaiqt_set_state`, `relaiqt_set_frame`, `relaiqt_show_stream`, `relaiqt_show_info`, `relaiqt_open_options`, `relaiqt_probe`.
- L'état JSON transmis contient l'état de connexion, les flux, les demandes, le visionnage, la publication, l'audio, le volume, `pluginVersion`, `showUpdateAlert` et la version disponible `updateVersion`.
- Les trames vidéo sont en BGRA 32 bits, lignes de bas en haut, copiées sous mutex puis converties en `QImage::Format_RGB32`.
- Le schéma `docs/contracts/qt-bridge.json` est la source unique du pont. Les fichiers `qt/qt_contract_generated.h` et `helper/cmd/ts3plugin/qt_contract_generated.go` sont générés par `scripts\relai.bat contracts`.

### Pont média / natif

`internal/media.Options.Host` reçoit une implémentation de l'interface typée `media.Host` (`PublishStart`, `PublishStop`, `AcceptRequest`, `DenyRequest`, `PublishCandidate`, `Watch`, `Answer`, `ViewCandidate`, `Leave`). Les échanges utilisent les types `internal/protocol` directement, sans JSON ni nom d'action textuel.

### Configuration

`config.json` est le seul format persistant. Champs principaux : `shareAudio`, `excludeTeamSpeak`, `volume`, `playStreamStartSound`, `playStreamStopSound`, `streamStartSoundFile`, `streamStopSoundFile`, `showUpdateAlert`, `iceServers` et `lastStream`. Les clés inconnues des anciennes versions sont ignorées et purgées à la réécriture.

Les valeurs, bornes et listes canoniques de publication vivent dans `internal/streamspec/spec.go`. `internal/media/publish_rules.go` expose les fonctions de normalisation utilisées par le moteur, le natif et la configuration. Les options Qt générées proviennent de la même source.

La normalisation de langue est partagée entre Go et Qt via `docs/contracts/language-normalization.json`.

## Sécurité des frames distantes

Les octets RTP reçus d'un pair distant traversent les dépacketiseurs Pion, l'assembleur IVF/H264, `ffmpeg.exe`, le parseur BMP Go puis le pont vers Qt. Chaque étape applique des bornes :

- trame : 8192 px de côté, 16 Mi pixels, 64 Mio en BGRA ;
- payload RTP : 16 Kio ; NAL, image IVF ou OBU AV1 : 8 Mio ;
- fenêtre de réordonnancement RTP : 2048 paquets, 4 Mio, 350 ms ;
- FFmpeg : `-max_alloc 128M`, `-threads 1` ;
- H.264 : liste blanche des types NAL, rejet des start codes imbriqués, reprise sur IDR après un trou ;
- VP8/VP9/AV1 : abandon de la trame incomplète et demande d'image clé (PLI).
- Signalisation WebRTC : les messages d'un expéditeur non spectateur accepté sont ignorés avant analyse JSON ; les files de réponses et candidats précoces, les candidats par spectateur et les candidats de visionnage sont bornés (64 pairs, 32 candidats en attente, 64 acceptés, SDP 16 Kio, candidat 2048 octets).
- Pistes distantes : une seule piste vidéo et une seule piste audio sont admises par session de visionnage, ce qui borne le nombre de décodeurs `ffmpeg.exe` lancés par un éditeur.
- Renégociation de visionnage : une seule renégociation est en vol à la fois, les sessions remplacées sont fermées, une offre n'est admise qu'après acceptation de la demande (`viewReady`) et les offres dépassant 16 Kio sont ignorées.
- Notifications TS6 : l'état natif est plafonné (256 flux, 2048 clients dont `streaming` sur tous les chemins, 256 demandes en attente, 1024 spectateurs acceptés au maximum, identifiant `setupstream` borné à 256 octets, noms/messages tronqués) et la découverte `requeststreaminfo` est bornée par le nombre de clients suivis. Les valeurs des lignes de plus de 4 Kio sont clonées pour ne pas retenir le payload complet.
- Signalisation et réponses : JSON `streamsignaling` borné à 64 Kio, SDP et offre initiale de visionnage à 16 Kio, messages d'erreur/refus à 1024 octets, 8 notes corrélées par commande en attente ; les offres, réponses et candidats sont validés avant log ou traitement.
- Lecture audio : un échec d'ouverture du décodeur Opus ou de la sortie audio ne relance pas `ffmpeg.exe` à chaque paquet RTP.
- Signalisation ICE : `sdpMid` est borné à 256 octets en plus du candidat (2048 octets) avant tout stockage.
- Offres de visionnage : une offre SDP est limitée à une piste vidéo et une piste audio (sections `m=`), ce qui borne les récepteurs Pion et leurs tampons SRTP de 1 Mio par piste non lue.
- Notifications TS6 : au-delà de 4 Kio de payload, les clés et valeurs des paramètres sont clonées pour chaque ligne d'un paquet multi-lignes, afin qu'une ligne courte ne retienne pas tout le tampon.
- `plugin.log` est plafonné à 4 Mio (`helper/cmd/ts3plugin/log_limit.go`) et les statuts de publication distants sont affichés en texte brut dans les `QLabel` Qt.
- Mises à jour : URL du dépôt et de l'API GitHub codées en dur, réponses API et checksum bornées, archive plafonnée à 256 Mio, SHA256 vérifié avant extraction, chemins `..`/absolus/lecteurs refusés, liens symboliques refusés, nombre d'entrées et taille décompressée bornés. L'archive n'est copiée dans `plugins` que par un script après fermeture de TeamSpeak, puis TeamSpeak est relancé.

Les dimensions et tailles sont revalidées côté C++ avant toute allocation ou copie `QImage`.

## Build et garde-fous

- Point d'entrée unique : `scripts\relai.bat` (`scripts\relai.bat help`). Commandes principales : `build`, `test`, `check`, `test-qt`, `test-real`, `test-ts3`, `cmake`, `contracts`, `format`, `lint`, `coverage`, `bench`.
- Environnement E2E : `scripts/lib/ts3-e2e.ps1` charge `.env` (ignoré), installe le client TS3 officiel 3.6.2 et le serveur TS6 officiel `v6.0.0-beta15.1` dans `runtime/` avec SHA256 épinglés, prépare un profil muet et pilote la suite `helper/integration` (`-tags ts3e2e`). Le pont Qt `qt/qt_e2e.cpp` n'est actif que par marqueur `test_e2e` dans le profil de test.
- `CMakeLists.txt` définit les cibles `relai-qt`, `relai-plugin`, `relai-audio`, les tests Qt (`dialog-test`, `viewer-test`, `context-test`, `i18n-test`, `toolbar-test`) et `dist` pour assembler `dist\relai`.
- `helper/internal/archtest` vérifie les règles d'architecture : imports autorisés, propriétaires uniques des chemins utilisateur, configuration, contrats générés, pont média typé et tailles maximales des sources (1000 lignes par fichier, 200 lignes par fonction Go et C++).
- Les contrats Go/Qt sont vérifiés par `scripts\relai.bat contracts --check`.
