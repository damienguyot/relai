Relai - partage d'ecran TeamSpeak 6 natif dans TeamSpeak 3
=========================================================

Contenu :
  relai.dll                 plugin TeamSpeak 3 natif (protocole TS6, WebRTC, FFmpeg, sans bot)
  relai-qt.dll              interface Qt injectee dans le panneau droit de TeamSpeak 3
  relai\relai-audio.exe     capture du son systeme hors processus TeamSpeak
  relai\ffmpeg.exe          encodage/decodage H.264, VP8/VP9/AV1 et Opus
  relai\*.mp3               banque de sons (defauts : stream-starting.mp3, stream-stopped.mp3)

Fonctionnement :
  Le plugin utilise la session TeamSpeak 3 deja connectee (meme client, meme UID) :
  aucune connexion separee, aucun bot dans le serveur. Le partage et le visionnage
  passent par les commandes stream TS6 injectees dans cette session existante.

Installation :
  1. Fermer completement TeamSpeak 3.
  2. Lancer install.bat (ou copier relai.dll, relai-qt.dll et le dossier relai dans
     %APPDATA%\TS3Client\plugins). Pour une archive telechargee, verifier d'abord son
     empreinte SHA256 publiee dans relai.zip.sha256.
  3. Relancer TeamSpeak 3.

Utilisation :
  Le panneau Relai s'injecte a droite dans TeamSpeak 3 (onglets Informations
  et Stream (Relai v1.2.0)).
  Menu Plugins > Relai v1.2.0 > Reglages... : acceptation auto des demandes,
  son systeme par defaut, exclusion audio TeamSpeak, alerte de mise a jour.
  Menu Plugins > Relai v1.2.0 > Ouvrir le repo GitHub.
  Menu Plugins > Relai v1.2.0 > Verifier les mises a jour : telecharge et
  installe la derniere version compatible apres verification SHA256.
  Dans le panneau : Regarder un flux, Partager (ecran, moniteur ou fenetre),
  Accepter/Refuser les demandes, Son du flux, volume et mode plein ecran.

Prerequis :
  Windows 10 2004+ ou Windows 11 (x64), client TeamSpeak 3 3.6.2 (build 1695203293),
  serveur TeamSpeak 6 (teste jusqu'a 6.0.0-beta15.1).

Licence :
  GNU GPL v3.0 ou ulterieure (voir LICENSE.txt). Relai n'est pas affilie a TeamSpeak Systems.
