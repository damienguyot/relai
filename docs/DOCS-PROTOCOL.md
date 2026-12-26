# Protocole de partage d'écran TeamSpeak 6

TeamSpeak ne documente pas publiquement le protocole de partage d'écran de TeamSpeak 6. Ce document décrit le sous-ensemble utilisé par Relai, établi à partir de bibliothèques open source (`teamspeak-go`, `teamspeak-js`) et du comportement observé du serveur TeamSpeak 6 (testé jusqu'à 6.0.0-beta15.1) et du client TeamSpeak 3 3.6.2.

## 1. Transport

- Le client se connecte au serveur sur le port voix UDP (9987 par défaut). L'échange utilise le protocole binaire TeamSpeak : handshake, puzzle RSA, ECDH, puis transport chiffré (EAX) portant des lignes de commande texte de la forme `cmd cle=valeur ...`.
- L'identité client est une clé ECDSA. Le serveur TeamSpeak 6 exige un niveau de sécurité minimal (le niveau 0 est refusé, code 519) ; un niveau 8 fonctionne.
- L'identifiant client (UID) est un SHA-256 de la clé publique sur TeamSpeak 6 (SHA-1 sur TeamSpeak 3).
- La réponse `initserver` annonce les capacités du serveur dans `extensions`. Un serveur stock annonce `FILETIME` et `STREAM_P2P`.
- Une ligne de commande dépassant environ 9,2 Ko est ignorée par le serveur. Les offres SDP et candidats ICE sont donc transmis dans une commande `streamsignaling` unique, maintenue sous cette limite (Relai borne à 9150 octets).

## 2. Modèle des flux

Un flux est identifié par un `id` (`session_id` côté serveur), appartient à un client éditeur (`clid`) et vit dans un canal. Le serveur ne relaie que la signalisation ; le média circule directement entre l'éditeur et chaque spectateur en WebRTC pair-à-pair (P2P).

Modes de transport : `STREAM_MODE_UNSPECIFIED=0`, `NONE`, `P2P=1`, `SFU=2`. Un serveur stock n'annonce que `STREAM_P2P` et `setupstream` n'accepte que le mode 1. Le mode SFU n'est pas utilisé par Relai.

Champs d'un flux :

| Champ | Signification |
|---|---|
| `name` | Nom affiché du flux |
| `source` (`type` dans `setupstream`) | 0 inconnu, 1 caméra, 2 écran, 3 fenêtre, 4 session |
| `bitrate` | Débit demandé en bits/s ; le serveur renvoie une autre valeur et ne l'applique pas, le limiteur réel est l'encodeur de l'éditeur |
| `accessibility` | 0 aucun, 1 public, 2 contacts, 3 privé ; le serveur ne filtre rien, l'éditeur décide |
| `mode` | 1 = P2P |
| `viewer_limit` | 0 = illimité ; le serveur ne l'applique pas, c'est l'éditeur qui refuse les demandes au-delà |
| `audio` | Booléen : le flux transporte de l'audio |
| `client_is_streaming` | Drapeau positionné par le serveur quand un client diffuse ; il déclenche la découverte du flux par les autres clients |

## 3. Commandes

Les paramètres sont séparés par des espaces et échappés selon les règles TeamSpeak (`\s`, `\p`, etc.).

| Commande | Paramètres | Rôle |
|---|---|---|
| `setupstream` | `name`, `type`, `bitrate`, `accessibility`, `mode` (=1), `viewer_limit`, `audio` (0/1) | Annonce un flux dans le canal courant. Les 7 paramètres sont obligatoires ; `return_code` donne l'issue. |
| `stopstream` | `id`, `reason` | Termine un flux. Le serveur accepte que n'importe quel client arrête un flux (pas de contrôle d'ownership). |
| `updatestream` | Attributs du flux | Mise à jour d'un flux existant. |
| `requeststreaminfo` | `clid` | Demande les flux actifs d'un client ; réponse `notifystreaminfo`. |
| `joinstreamrequest` | `id`, `clid` (éditeur), `msg`, `is_remove` (0/1) | Demande de visionnage (`is_remove=0`), annulation ou départ (`is_remove=1`). |
| `respondjoinstreamrequest` | `id`, `clid` (spectateur), `msg`, `offer` (SDP), `decision` (1 accepter, 0 refuser) | Réponse de l'éditeur. En cas de refus, `offer` doit être présent mais vide (sinon erreur 1542). En cas d'acceptation, `offer` contient l'offre SDP WebRTC. |
| `streamsignaling` | `id`, `clid` (destinataire), `json` | Relaie une offre, une réponse ou un candidat ICE. Le serveur ne l'interprète pas. |
| `removeclientfromstream` | | Existe côté serveur, non utilisé par Relai. |

Codes d'erreur utiles : 5637 `NotStreamer`, 5638 `AlreadyJoined`, 5639 `JoinRequestNotFound`, 5640 `SfuFailedToStart`, 521 `ClientTooManyClonesConnected`, 519 validation d'identité.

## 4. Notifications serveur vers clients

Les notifications sont reçues après `servernotifyregister`.

| Notification | Champs principaux | Moment |
|---|---|---|
| `notifystreamstarted` | `session_id`, `name`, attributs du flux | Un flux commence dans le canal, ou réponse corrélée à `setupstream` |
| `notifystreamupdated` | `session_id`, `name`, ... | Attributs modifiés par `updatestream` |
| `notifystreamstopped` | `session_id`, `reason` | Flux terminé (arrêt, déconnexion) |
| `notifystreaminfo` | `return_code`, `session_id`, `name`, ... | Réponse à `requeststreaminfo` |
| `notifystreamclientjoined` | `session_id`, ... | Un spectateur rejoint le flux |
| `notifystreamclientleft` | `session_id`, ... | Un spectateur quitte le flux |
| `notifyjoinstreamrequest` | `session_id`, `clid` du spectateur, `msg`, ... | L'éditeur reçoit une demande de visionnage |
| `notifyrespondjoinstreamrequest` | `session_id`, `clid` de l'éditeur, `decision`, `offer`, `msg` | Le spectateur reçoit la décision ; si acceptée, `offer` contient le SDP de l'éditeur |
| `notifystreamsignaling` | `session_id`, `clid` émetteur, `json` | Message de signalisation relayé |

## 5. Signalisation WebRTC

Le champ `json` de `streamsignaling` et `notifystreamsignaling` contient un objet JSON :

```json
{"cmd":"offer","args":{"offer":"v=0...SDP..."}}
{"cmd":"answer","args":{"answer":"v=0...SDP..."}}
{"cmd":"iceCandidate","args":{"sdp":"candidate:...","mid":"0","mLine":0}}
```

- `offer` : SDP de l'éditeur, envoyé dans `respondjoinstreamrequest(decision=1, offer=...)` puis relayé dans `notifyrespondjoinstreamrequest`. Les renégociations passent ensuite par `streamsignaling`.
- `answer` : SDP du spectateur, renvoyé via `streamsignaling`.
- `iceCandidate` : candidat ICE ; `mid` et `mLine` identifient la section média. Les candidats circulent dans les deux sens.
- Tout autre `cmd` est remonté brut. L'ordre des clés (`cmd` puis `args`) est conservé.

## 6. Déroulement d'une session

### Publication

1. L'éditeur envoie `setupstream(name, type, bitrate, accessibility, mode=1, viewer_limit, audio)`.
2. Le serveur répond avec un `return_code` et notifie le canal par `notifystreamstarted`. Il positionne `client_is_streaming` sur l'éditeur.
3. Les autres clients du canal voient le drapeau et interrogent `requeststreaminfo(clid)` pour obtenir les détails (`notifystreaminfo`).
4. À la connexion, le serveur annonce les clients déjà présents via `notifycliententerview`, parfois sous forme de lignes groupées par `|`. Chaque enregistrement porte son propre `client_is_streaming` et hérite des champs omis du précédent. Un client déjà en train de diffuser est découvert par `requeststreaminfo(clid)`.

### Demande de visionnage

1. Le spectateur envoie `joinstreamrequest(id, clid_editeur, msg, is_remove=0)`.
2. Le serveur relaie la demande à l'éditeur avec `notifyjoinstreamrequest`. Tous les clients du canal la reçoivent, mais seul l'éditeur décide.
3. L'éditeur crée une `RTCPeerConnection` par spectateur, ajoute sa piste vidéo et toujours une section audio, produit une offre SDP puis répond `respondjoinstreamrequest(id, clid_spectateur, msg, offer, decision=1)`, ou `decision=0` avec `offer` vide pour refuser.
4. Le spectateur reçoit `notifyrespondjoinstreamrequest(decision, offer)`. S'il accepte, il applique l'offre, crée sa réponse et l'envoie via `streamsignaling` (`cmd=answer`).
5. Les candidats ICE circulent via `streamsignaling` (`cmd=iceCandidate`). Les candidats reçus avant l'application de l'offre ou de la réponse sont mis en file.
6. Le média RTP/RTCP (DTLS-SRTP) circule directement entre les pairs, en UDP, via STUN/TURN si nécessaire.

### Refus, départ et arrêt

- Refus : `respondjoinstreamrequest(decision=0, offer="")`, puis `notifyrespondjoinstreamrequest(decision=0, msg=raison)` côté spectateur.
- Annulation ou départ : `joinstreamrequest(id, clid_editeur, is_remove=1)`. Une demande en attente est retirée ; si le spectateur regardait, l'éditeur reçoit `notifystreamclientleft` ou la fermeture du pair.
- Arrêt : `stopstream(id, reason)` puis `notifystreamstopped(session_id, reason)` à tous ; les pairs ferment.
- Un flux survit à un changement de canal de l'éditeur ; il se termine à l'arrêt explicite ou à la déconnexion de l'éditeur. Un spectateur qui change de canal quitte le flux qu'il regarde.

## 7. Interopérabilité avec le client TeamSpeak 6

Ces contraintes sont reprises des bibliothèques `teamspeak-go` et `teamspeak-js` et appliquées par Relai :

- **Toujours offrir une section `m=audio`** : le client TeamSpeak 6 n'accepte pas une offre sans `m=audio` (il affiche une image de secours et le bouton de visionnage reste inactif). Une piste audio `sendonly` vide suffit.
- **Limiter les codecs vidéo** : offrir VP8 et H.264 pour garder l'offre SDP sous la limite de ligne d'environ 9,2 Ko.
- **Accepter chaque demande** : le client TeamSpeak 6 reste en attente tant que l'éditeur n'a pas répondu ; une annulation suivie d'une nouvelle demande crée une nouvelle requête.
- **Un pair par spectateur** : l'éditeur crée une connexion WebRTC par spectateur ; plusieurs spectateurs simultanés fonctionnent.
- Côté client TeamSpeak 6, WebRTC est natif (ICE/STUN/TURN/DTLS/SRTP, VP8/VP9/AV1/H.264/Opus).

Une session qui s'annonce `3.6.2 [Build: 1695203293]` reçoit `STREAM_P2P` et peut publier, découvrir un flux, demander à le regarder, recevoir l'offre SDP et répondre. L'interopérabilité complète avec le client TeamSpeak 6 officiel n'est pas vérifiée dans ce dépôt, car son onboarding demande une connexion myTeamSpeak.

## 8. Ce que le serveur ne fait pas

- Pas de relais média en mode P2P : le plugin utilise des serveurs STUN publics par défaut et accepte des serveurs TURN via `iceServers` dans `config.json`.
- Pas d'autorisation par le serveur : `viewer_limit`, `accessibility` et le refus des demandes sont gérés par l'éditeur.
- Pas de SFU utilisable sur un serveur stock.
- Pas de contrôle d'ownership sur `stopstream`.

## 9. Références

- `github.com/honeybbq/teamspeak-go` : implémentation de référence du protocole client et de la signalisation (`stream/wire.go`, `publish.go`, `watch.go`, `session.go`).
- `github.com/honeybbq/teamspeak-js` : même protocole en TypeScript.
- Implémentation Relai : `helper/internal/native/` (`wire.go`, `app.go`, `events.go`), `helper/internal/protocol/` et `helper/internal/media/`.
