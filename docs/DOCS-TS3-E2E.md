# Tests E2E TeamSpeak 3 / TeamSpeak 6

La suite E2E lance un vrai client TeamSpeak 3 3.6.2 avec le plugin, connecte à un vrai serveur TeamSpeak 6, et pilote l'interface Qt injectée comme Playwright pilote une application web.

Aucun binaire TeamSpeak n'est versionné. Le client, le serveur et les profils de test restent dans `runtime/`, ignoré par Git.

## Configuration

Copier `.env.example` vers `.env` puis adapter :

```dotenv
TS3_INSTALL_DIR=C:/Program Files/TeamSpeak 3 Client
TS6_SERVER_MODE=local
TS3_TEST_SERVER=127.0.0.1
TS3_TEST_PORT=9987
TS3_TEST_PROFILE=
```

- `TS3_INSTALL_DIR` : dossier contenant `ts3client_win64.exe` (3.6.2 uniquement).
- `TS6_SERVER_MODE` : `local` pour lancer le serveur TS6 dans `runtime/ts6-server-e2e/`, `external` pour utiliser un serveur existant.
- `TS3_TEST_SERVER` : IP ou `hote:port` du serveur TS6 (port `TS3_TEST_PORT` par défaut).
- `TS3_TEST_PROFILE` : optionnel, dossier de profil TS3 servant de modèle (sinon `runtime/ts3-e2e/profile`). Le script crée toujours une copie muette dans `runtime/ts3-e2e/profile-muted` avant les tests.

Le fichier `.env` est ignoré par Git.

## Installation de l'environnement de test

```bat
scripts\relai.bat test-ts3 setup --accept-ts6-license
scripts\relai.bat test-ts3 check
scripts\relai.bat test-ts3 run
```

`setup` :

- utilise le client TS3 officiel de `TS3_INSTALL_DIR` s'il est présent ;
- avec `--download-ts3-client`, télécharge l'installateur officiel TeamSpeak 3.6.2, vérifie son SHA256 et le lance (l'acceptation de la licence TeamSpeak reste manuelle) ;
- télécharge le serveur TeamSpeak 6 officiel `v6.0.0-beta15.1` depuis GitHub, vérifie son SHA256, l'extrait dans `runtime/ts6-server-e2e/server/` ;
- sans `--accept-ts6-license`, le téléchargement est possible mais le serveur n'est pas marqué comme accepté et `run` refuse de démarrer ;
- initialise un profil TS3 local muet : soundpack `nosounds` et volume de lecture à zéro.

`check` vérifie le client TS3, le profil, les binaires `dist\relai` et la présence du serveur local ou de l'adresse externe.

`run` démarre le serveur TS6 local avec une base SQLite neuve, sur `127.0.0.1` uniquement, puis exécute les tests Go `ts3e2e`. Les logs et captures sont conservés dans `runtime/ts3-e2e/artifacts/<date>/`.

Le client TeamSpeak 3 officiel porte un manifeste `uiAccess` et doit être lancé via ShellExecute (`Start-Process`), ce qui ne transmet pas les variables d'environnement du test. L'isolation repose donc sur les options natives du client et des marqueurs de test, sans élévation ni modification du profil utilisateur :

- `-localconfig -configname=<chemin relatif au dossier client>` place `settings.db`, les plugins, les logs et le cache dans le dossier de travail temporaire de chaque test ;
- le fichier `test_data_dir` placé à côté de `relai.dll` dans le dossier plugins de test redirige les données Relai (`config.json`, `plugin.log`, `qt.log`, pont E2E) vers le dossier temporaire du test ;
- le marqueur `test_quit` dans le dossier de données demande au plugin de fermer proprement TeamSpeak 3 : le module Qt ferme les dialogues puis la fenêtre principale, avec repli `WM_CLOSE` si Qt n'est pas actif ; le marqueur `test_force_exit` sert uniquement de filet de sécurité au nettoyage en cas d'échec d'un test.

Côté serveur TS6 local, `setup`/`run` initialise une base neuve puis `scripts/lib/prepare_ts6_server_db.py` retire la clé ServerAdmin auto-générée (pour éviter le dialogue modal « Utiliser la clé de privilège » dans les captures) et relève les seuils anti-flood locaux, car la suite enchaîne plusieurs connexions depuis `127.0.0.1` en quelques secondes.

## Serveur TS6 local

Le serveur est configuré pour écouter uniquement en local :

- voix UDP sur `127.0.0.1:9987` (`TS3_TEST_PORT`) ;
- file transfer sur `127.0.0.1:30033` (`TS3_TEST_FILETRANSFER_PORT`) ;
- interfaces ServerQuery et métriques désactivées ;
- base SQLite, logs et PID dans `runtime/ts6-server-e2e/`.

Le script arrête le serveur dans son bloc `finally`, y compris en cas d'échec des tests.

## Suite de validation

Tests réels exécutés avec `-tags ts3e2e` dans `helper/integration` :

- `TestTS6ServerReady` : le serveur répond et annonce `STREAM_P2P`.
- `TestRealTS3PublishWatchFlow` : publication automatique depuis TS3 et visionnage par un client Go/Pion avec décodage d'une trame VP8.
- `TestRealTS3ViewerFlow` : un client TS6 (SDK teamspeak-go + Pion) publie un flux VP8 ; le vrai client TS3 avec Relai le regarde (marqueur `test_auto_watch` ciblé sur le nom du flux), se connecte, décode et affiche l'image dans le widget Qt du lecteur ; l'arrêt du flux ferme le décodeur `ffmpeg.exe` et TS3 se ferme proprement.
- `TestRealTS3TS6ClientWatchPublishFlow` : un même client TS6 regarde le flux publié par TS3 tout en publiant son propre flux pendant que TS3 visionne ce second flux ; les deux directions restent actives simultanément (publication TS3, visionnage TS6, visionnage TS3 avec image affichée dans Qt).
- `TestRealTS3AudioPublishFlow` : un ton 440 Hz est joué vers l'endpoint de rendu temporairement muet (`relai-audio --self-test-tone`), capturé par le vrai chemin audio du plugin TS3 (WASAPI système excluant TS3, encodage Opus, piste WebRTC), reçu et décodé par le client TS6/Pion ; le PCM obtenu est enregistré temporairement dans un WAV et comparé au ton envoyé (fréquence dominante, pureté, absence de composante hors fréquence).
- `TestRealTS3AudioViewerPlayback` : le client TS6 publie un flux vidéo et un ton Opus 660 Hz ; le vrai TS3 avec Relai le regarde avec la sortie audio active pendant que l'endpoint reste muet (`relai-audio --self-test-mute`), et la sortie du processus TS3 est enregistrée temporairement par `relai-audio --include-pid <pid TS3>` ; le WAV est comparé au ton envoyé (fréquence, pureté, absence de composante hors fréquence).
- `TestRealTS3PluginQtReload` : sur un vrai TS3 connecté, le marqueur `dev_qt_reload` déclenche le déchargement puis le rechargement à chaud du module Qt ; le pont E2E répond de nouveau, l'onglet Stream est réinjecté et TS3 se ferme proprement.
- `TestRealTS3ForceExitCleansChildren` : sortie brutale de TS3 via le marqueur `test_force_exit` pendant une publication active (sans passer par `ts3plugin_shutdown`) ; vérifie qu'aucun processus enfant `ffmpeg.exe` ou `relai-audio.exe` ne survit.
- `TestRealTS3ServerClientVersionMatrix` : vérifie la famille TS6 et l'extension `STREAM_P2P` du serveur, puis publie, liste et arrête un flux avec des clients TS3 3.6.2 (builds 1690976575 et 1695203293) et le client TS6 par défaut du SDK.
- `TestRealTS3ServerSessionRecoveryAfterDisconnect` : le diffuseur se déconnecte sans `Stop`, le serveur retire son flux, puis une nouvelle session avec la même identité se reconnecte et publie un flux de nouveau visible.
- `TestRealTS3UISmokeAndOptions` : onglet `Stream (Relai v1.2.0)`, ouverture des réglages via l'interface, présence et valeur par défaut du toggle d'alerte de mise à jour, désactivation, persistance dans `config.json`, capture d'écran, fermeture propre de TeamSpeak 3 sans processus orphelin.
- `TestRealTS3UIPublishFlow` : partage lancé depuis le dialogue Qt réel, découverte et visionnage par un spectateur Go/Pion, décodage d'une image VP8, arrêt via le bouton de l'interface et disparition du flux.
- `TestRealTS3UIUpdateFlow` : un serveur HTTP local simule l'API GitHub et les téléchargements de release avec un package `relai.zip` construit localement à partir de `dist\relai`; l'alerte de mise à jour apparaît dans l'onglet Stream, la vérification manuelle télécharge le checksum et l'archive, vérifie le SHA256, extrait, valide et lance le script d'installation ; le test vérifie que le package local a été copié dans le dossier plugins isolé et que TS3 s'est arrêté proprement. Le relancement réel de TS3 par le script est neutralisé par le marqueur de test `test_update_no_relaunch`.

Pour rejouer uniquement certains tests : `RELAI_TEST_TS3_RUN=TestRealTS3UIUpdateFlow scripts\relai.bat test-ts3 run`.

Le pont de test Qt (`qt/qt_e2e.cpp`) n'est actif que si le marqueur `test_e2e` existe dans le dossier de données du profil de test. Il permet de lire l'état des widgets et de cliquer/sélectionner des contrôles de l'interface Relai, sans modifier le client TeamSpeak.

Les marqueurs de test ne sont lus que si le mode développement est actif (`dev_dir` non vide dans le dossier de données ou build tag `relaidev`). Les fichiers `test_data_dir`, `test_no_audio`, `test_audio_playback` (autorise exceptionnellement la sortie waveOut pendant que l'endpoint est muet), `test_share_audio`, `test_quit`, `test_force_exit`, `test_exit_ms`, `test_e2e`, `test_auto_watch` (nom du flux à regarder, ou `1` pour le premier) et les marqueurs de mise à jour (`test_update_base_url`, `test_update_auto_confirm`, `test_update_no_relaunch`, `test_update_check`) sont posés uniquement dans les dossiers temporaires des tests. Le marqueur `test_e2e` désactive aussi les aperçus de sources synchrones du dialogue de partage pour garder le pont Qt réactif. Les tests audio réels muets utilisent `relai-audio.exe --self-test-mute` et `--self-test-tone` : le mute de l'endpoint par défaut est restauré à la sortie du processus de garde (fermeture stdin ou fin de délai), et les enregistrements WAV restent dans les dossiers temporaires des tests. Le test de sortie brutale TS3 (`test_force_exit`) s'exécute en dernier dans la suite pour ne pas laisser de session fantôme côté serveur.

Limite de la mise à jour E2E : le téléchargement réel depuis GitHub et le relancement réel de TeamSpeak après installation ne sont pas exercés par la suite ; le package local, le checksum, l'extraction, la copie par le script d'installation et l'arrêt propre sont couverts.

## Audio muet

Les tests sont silencieux :

- `RELAI_TEST_NO_AUDIO=1` est positionné dans l'environnement des tests et le marqueur `test_no_audio` l'active dans le processus du plugin (l'environnement du client TS3 lancé par ShellExecute n'est pas personnalisé) ;
- le partage audio est désactivé et les sons de démarrage/arrêt du plugin sont désactivés dans `config.json` ;
- le profil TS3 copié a le soundpack `nosounds` et le volume de lecture à zéro ;
- le partage vidéo de test est lancé sans piste audio.

## Dépannage

- **Client TS3 non lance** : le client officiel exige ShellExecute (`Start-Process`, manifeste `uiAccess`) ; verifier que `ts3client_win64.exe` est installe dans `TS3_INSTALL_DIR` et que le lecteur du dossier client et le dossier temporaire des tests partagent la meme lettre de disque (`-configname` utilise un chemin relatif).
- **Version TS3 non supportee** : utiliser exactement TeamSpeak 3.6.2 build 1695203293.
- **Port 9987 occupe** : changer `TS3_TEST_PORT` dans `.env`.
- **Test externe** : passer `TS6_SERVER_MODE=external` et renseigner `TS3_TEST_SERVER` ; verifier que le serveur annonce `STREAM_P2P`.
