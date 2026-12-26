# FFmpeg et pipeline vidéo natif

## Pourquoi un build FFmpeg minimal

Relai embarque `ffmpeg.exe` et `relai-video.dll` dans l'archive de release. Un build minimal réduit la taille du paquet et le temps de démarrage du processus tout en conservant les codecs utilisés par l'application et l'encodage matériel NVIDIA.

L'archive `assets/ffmpeg-9.1-relai-win64.zip` contient `ffmpeg.exe` (21 068 288 octets) et `relai-video.dll` (19 222 528 octets). Elle est vérifiée par SHA256 dans `scripts/fetch-deps.bat` avant extraction dans `helper/bin/`.

| Élément | Valeur |
|---|---|
| Archive | 14 081 438 octets, SHA256 `7FD143C004A7BF96C85F1DC786BBF661726B560592963B8EB0A4E59689A0CB7B` |
| `ffmpeg.exe` | 21 068 288 octets, SHA256 `FDD6583A3D838E6764FDD97D413579B29265266E7681D14385EA5F6BF3B9667D` |
| `relai-video.dll` | SHA256 `ED3F801F49F4915039844393AA8B6402F442D64758183FDC03029114C091B0E5` |

## Contenu embarqué

- Encodeurs : `libx264`, `libvpx` (VP8), `libvpx-vp9`, `libaom-av1` (mode realtime uniquement), `libopus`, `h264_nvenc`, `av1_nvenc`, `bmp`, `pcm_s16le`.
- Décodeurs : `h264`, `vp8`, `vp9`, `libdav1d` (AV1 logiciel), `opus`, `bmp`, `pcm_s16le`, `wrapped_avframe`.
- Entrées : `gdigrab` (repli), `dshow` (caméras DirectShow), `lavfi` (`gfxcapture` Windows Graphics Capture, `ddagrab` DXGI Desktop Duplication, `testsrc2`), `d3d11va`.
- Conteneurs : IVF, H.264 Annex-B, Ogg, `image2pipe`, PCM `s16le`.
- Filtres : `scale`, `scale_d3d11`, `format`, `aresample`, `testsrc2`, `gfxcapture`, `ddagrab`, `hwdownload`, `showinfo` (mode debug), `fps` (cadence des caméras).
- Filtres de bitstream : `h264_metadata`, `dump_extra`.
- Protocoles : `pipe`, `file`.

Pour les écrans, la cadence est fournie par la source (`ddagrab` avec `dup_frames=1`, `gdigrab -framerate`, `gfxcapture max_framerate`) et FFmpeg reçoit `-fps_mode passthrough`. Le filtre `fps` sert aux caméras (`dshow` puis `fps=<N>`).

Limites par rapport à un build complet :

- encodeurs matériels : NVENC uniquement (`h264_qsv`, `av1_qsv`, `vp9_qsv`, `h264_amf`, `av1_amf` retirés ; Relai retombe sur l'encodeur logiciel si NVENC est absent) ;
- pas de décodeurs matériels, pas de réseau, pas de formats ou filtres inutilisés ;
- `libaom` compilé avec `CONFIG_REALTIME_ONLY=1`, `CONFIG_AV1_DECODER=0`, `CONFIG_AV1_HIGHBITDEPTH=0` ;
- FFmpeg 9.1 ne fournit plus de décodeur AV1 logiciel natif : `libdav1d` est requis pour le visionnage et les tests AV1 logiciels.

## Sources épinglées

| Source | Version / commit | SHA256 de l'archive |
|---|---|---|
| FFmpeg | 9.1 (`ffmpeg-9.1.tar.xz`) | `1A4D394AE63D190A526CD052EB4415C156B5C5E2DF37EFAB41A7DE0B8FDE2433` |
| x264 | commit `c24e06c2e184345ceb33eb20a15d1024d9fd3497` | `090D730E867FC63631782A1287974635D1237D0FA7C6FD1D09FD543620A56689` |
| libvpx | 1.15.2 (`v1.15.2.tar.gz`) | `26FCD3DB88045DEE380E581862A6EF106F49B74B6396EE95C2993A260B4636AA` |
| libaom | 3.13.1 (`v3.13.1.tar.gz`) | `FE4AD32523FF6EE0BB45D6B10B4D64494146D0E5129A3EBB35A3DD2FA558FFAE` |
| dav1d | 1.5.5 (`1.5.5.tar.gz`) | `76AD07AB121D68407B64A6F50F540C90CA0B066D178BDC9ADBEA14ACF4CE25A9` |
| Opus | 1.5.2 (`opus-1.5.2.tar.gz`) | `65C1D2F78B9F2FB20082C38CBE47C951AD5839345876E46941612EE87F9A7CE1` |
| nv-codec-headers | 13.1.15.0 | `52532CEADE3D5C1AF62624986F13CF01B63C910576B08C0C278756C5E4B41AD0` |
| nasm | 2.16.03 (`nasm-2.16.03-win64.zip`) | `3EE4782247BCB874378D02F7EAB4E294A84D3D15F3F6EE2DE2F47A46AA7226E6` |
| meson | 1.13.1 (PyPI) | n/a |
| ninja | 1.13.2 (PyPI) | n/a |

## Recette de compilation

Toolchain : w64devkit 2.12.1 (GCC 16.2.0), nasm, meson et ninja. Chaque bibliothèque est compilée en statique avec `-O2 -ffunction-sections -fdata-sections` et `--disable-shared --enable-static --disable-doc`.

- **x264** : `--host=x86_64-w64-mingw32 --disable-cli --disable-opencl --disable-interlaced --bit-depth=8 --chroma-format=420 --disable-avs --disable-swscale --disable-lavf --disable-ffms --disable-gpac --disable-lsmash`.
- **libvpx** : `--target=x86_64-win64-gcc --disable-examples --disable-tools --disable-docs --disable-unit-tests --disable-install-bins --disable-install-srcs --disable-postproc --disable-webm-io --disable-libyuv --disable-vp9-highbitdepth` (`nasm` et un `diff` GNU dans le `PATH`).
- **libaom** : CMake avec `BUILD_SHARED_LIBS=0`, `ENABLE_TESTS=0`, `ENABLE_EXAMPLES=0`, `ENABLE_TOOLS=0`, `ENABLE_DOCS=0`, `CONFIG_AV1_DECODER=0`, `CONFIG_AV1_ENCODER=1`, `CONFIG_AV1_HIGHBITDEPTH=0`, `CONFIG_REALTIME_ONLY=1` (`perl` requis).
- **dav1d** : `meson setup --buildtype=release --default-library=static -Denable_asm=true -Denable_tools=false -Denable_tests=false -Denable_examples=false`, puis `ninja install` avec `nasm` dans le `PATH`.
- **Opus** : `--foundation=x86_64-w64-mingw32 --host=x86_64-w64-mingw32 --disable-extra-programs`.
- **nv-codec-headers** : `make install` (en-têtes et `ffnvcodec.pc` seulement).

Si `cmake --install` de libaom omet `aom.pc`, copier `libaom.a` et les en-têtes puis créer `prefix/lib/pkgconfig/aom.pc` (`Libs: -L${libdir} -laom`, `Cflags: -I${includedir}`).

### FFmpeg

```sh
PKG_CONFIG_PATH=.../prefix/lib/pkgconfig ./configure --prefix=... \
  --target-os=mingw32 --arch=x86_64 \
  --cc=gcc --cxx=g++ --ar=ar --ranlib=ranlib --strip=strip --pkg-config=pkg-config \
  --disable-shared --enable-static --disable-debug --disable-doc \
  --disable-network --disable-autodetect --disable-everything --enable-gpl \
  --enable-ffmpeg --disable-ffplay --disable-ffprobe \
  --enable-avcodec --enable-avformat --enable-avfilter --enable-avdevice \
  --enable-swscale --enable-swresample \
  --enable-protocol=pipe,file --enable-indev=gdigrab,lavfi \
  --enable-demuxer=h264,ivf,ogg,pcm_s16le \
  --enable-muxer=h264,ivf,ogg,image2pipe,pcm_s16le \
  --enable-decoder=h264,vp8,vp9,libdav1d,opus,pcm_s16le,bmp,wrapped_avframe \
  --enable-encoder=bmp,libx264,libvpx_vp8,libvpx_vp9,libaom_av1,libopus,h264_nvenc,av1_nvenc,pcm_s16le \
  --enable-parser=h264,vp8,vp9,av1,opus \
  --enable-bsf=h264_metadata,dump_extradata \
  --enable-filter=scale,scale_d3d11,format,testsrc2,aresample,gfxcapture,ddagrab,hwdownload,showinfo,fps \
  --enable-d3d11va \
  --enable-libx264 --enable-libvpx --enable-libaom --enable-libopus --enable-libdav1d \
  --enable-ffnvcodec --enable-nvenc --disable-nvdec --disable-cuvid \
  --extra-cflags="-I.../prefix/include -O2 -ffunction-sections -fdata-sections" \
  --extra-ldflags="-L.../prefix/lib -Wl,--gc-sections"
make -j4 && strip -s ffmpeg.exe
```

Le binaire obtenu et `relai-video.dll` sont empaquetés dans `assets/ffmpeg-9.1-relai-win64.zip`.

## Modifications locales de FFmpeg 9.1

### `scale_d3d11`

Le filtre crée un pool dynamique de textures NV12/P010 uniques (`initial_pool_size = 0`) au lieu d'un tableau de textures (`ArraySize = 10`) que les pilotes refusent en NV12 (`CreateTexture2D` renvoie `E_INVALIDARG`). La conversion D3D11 Video Processor configure explicitement RGB plein vers YCbCr BT.709 limité et les trames de sortie portent `colorspace=bt709`, `range=tv`, `primaries=bt709`, `trc=bt709`, requis par `av1_nvenc` avec des trames D3D11.

Le filtre reste compilé mais Relai utilise actuellement le chemin CPU (`hwdownload,format=bgra` + `scale` + `-pix_fmt yuv420p` pour tous les encodeurs, y compris NVENC) afin de ne pas partager le device D3D11 de capture avec le Video Processor et NVENC.

### `vsrc_ddagrab.c`

Le filtre est modifié pour que `dup_frames=1` ne bloque pas dans `IDXGIOutputDuplication::AcquireNextFrame` :

- sonde non bloquante (`timeout_ms=0`) quand `dup_frames=1` ;
- resynchronisation de `time_frame` sur l'horloge courante au lieu d'accumuler une rafale après une période perdue ;
- waitable timer haute résolution (`CreateWaitableTimerExW` + `CREATE_WAITABLE_TIMER_HIGH_RESOLUTION`) pour le pacing, avec repli `timeBeginPeriod(1)` + `Sleep` ;
- `av_usleep` évité car il passe par le `nanosleep` de winpthreads.

Le filtre lance un thread de capture dédié qui appelle `AcquireNextFrame(0)`, copie la texture D3D11 et dessine le curseur dans un double tampon. L'option `cpu_output=1` effectue tout le travail D3D11 dans ce thread puis publie une trame CPU ; `ddagrab_request_frame` se contente de copier ou dupliquer la dernière trame disponible. Relai utilise `ddagrab=...:dup_frames=1:cpu_output=1` sans `hwdownload` pour que le thread principal FFmpeg ne partage pas le device D3D11 avec la capture.

### `gfxcapture`

Le filtre `gfxcapture` (Windows Graphics Capture) est compilé avec w64devkit 2.12.1 et les en-têtes WinRT/D3D11 mingw-w64. Il accepte `hmonitor=<handle>:width=...:height=...:resize_mode=scale` pour un moniteur et `hwnd=<handle>` pour une fenêtre, en complément de `ddagrab` et `gdigrab`.

## Support caméra

La liste des caméras est obtenue via `ffmpeg -f dshow -list_devices true -i dummy` (lignes `(video)` et `(video, audio)`, noms alternatifs et périphériques audio ignorés). La publication utilise `-f dshow -i video="<nom>"` puis un filtre `fps=<FPS>` avant `scale=W:H` si nécessaire, afin de garder une cadence constante dans le SDP même si la caméra expose une cadence variable.

## Pipeline vidéo natif (`relai-video.dll`)

`relai-video.dll` est compilé par `scripts\relai.bat build-video` avec w64devkit contre les bibliothèques statiques FFmpeg (`libavcodec`, `libavutil`, `libswscale`) et archivé avec `ffmpeg.exe`. Le code source est dans `native/video/` (`capture_dxgi.c`, `encoder_nvenc.c`, `pipeline.c`).

Pour la publication moniteur/écran avec `av1_nvenc`, le plugin Go charge cette DLL dans le processus TeamSpeak 3 :

- capture DXGI Desktop Duplication dans un thread dédié, avec ring de 6 buffers CPU BGRA ;
- scheduler par waitable timer haute résolution ;
- file encodeur bornée à 4 trames avec drop-oldest ;
- thread encodeur `sws_scale` BGRA vers NV12, `hw_frames_ctx` CUDA et `av1_nvenc` (preset p6, tune ll, rc cbr, zerolatency, delay 0, forced-idr, multipass qres, spatial-aq, temporal-aq, aq-strength 9, lookahead_level 0, GOP = FPS) ;
- paquets AV1 OBU lus par Go via `rv_read_frame` puis envoyés dans la piste Pion.

`ffmpeg.exe` reste utilisé pour le visionnage, l'audio et le repli de publication (fenêtres, codecs logiciels, sources sans index DXGI).

## Vérification

Les tests média couvrent les round-trips H.264, VP8, VP9, AV1 et Opus ainsi que les budgets et latences FFmpeg. Les commandes utiles sont `scripts\relai.bat test-go`, `scripts\relai.bat test-real` et `scripts\relai.bat perf-tail`.
