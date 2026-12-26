#pragma once

// Les listes et constantes d'options de publication sont generees depuis
// internal/streamspec vers stream_options_generated.h (scripts\relai.bat contracts).
#include "stream_options_generated.h"

#include <QComboBox>
#include <QSignalBlocker>
#include <QString>

// Conversions uniques debit video affiche (kbps) <-> protocole/persistance (bps).
inline int streamBitrateBpsToKbps(int bps) {
    return (bps + 500) / 1000;
}
inline int streamBitrateKbpsToBps(int kbps) {
    return kbps * 1000;
}

// Plafond de cadence du codec, genere depuis internal/streamspec.
inline int streamMaxFpsForCodec(const QString& codec) {
    const QString id = codec.trimmed().toLower();
    for (const StreamCodecFpsLimit& limit : kStreamCodecFpsLimits) {
        if (id == QLatin1String(limit.codec))
            return limit.maxFps;
    }
    return kStreamMaxFps;
}

// Filtre le selecteur FPS sur les cadences autorisees pour le codec. Conserve
// desiredFps s'il reste valide, sinon plafonne a la cadence maximale du codec
// (ou retombe sur la cadence par defaut si la valeur n'est pas un choix).
inline void streamPopulateFpsCombo(QComboBox* fps, const QString& codec, int desiredFps) {
    if (!fps)
        return;
    const int maxFps = streamMaxFpsForCodec(codec);
    const QSignalBlocker blocker(fps);
    if (fps->count() == 0 || fps->property("streamMaxFps").toInt() != maxFps) {
        fps->clear();
        for (const StreamIntOption& opt : kStreamFpsOptions) {
            if (opt.value <= maxFps)
                fps->addItem(QString::fromLatin1(opt.label), opt.value);
        }
        fps->setProperty("streamMaxFps", maxFps);
    }
    int idx = fps->findData(desiredFps);
    if (idx < 0) {
        if (desiredFps > maxFps)
            idx = fps->count() - 1;
        else
            idx = fps->findData(kStreamDefaultFps);
        if (idx < 0)
            idx = 0;
    }
    if (fps->currentIndex() != idx)
        fps->setCurrentIndex(idx);
}
