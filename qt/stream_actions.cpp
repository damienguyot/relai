#include "stream_actions.h"

#include <QJsonDocument>

#include "i18n.h"
#include "qt_contract_generated.h"
#include "qt_shared.h"

bool runShareFlow(QWidget* parent, const QJsonObject& state) {
    QJsonObject sources;
    const QString resp = qtCommand(QLatin1String(qt_contract::kCmdListSources));
    if (!resp.isEmpty())
        sources = QJsonDocument::fromJson(resp.toUtf8()).object();
    QJsonObject payload;
    if (!runShareDialog(parent, state, sources, &payload))
        return false;
    qtCommand(QLatin1String(qt_contract::kCmdShare), payload);
    return true;
}

bool runOptionsFlow(QWidget* parent, const QJsonObject& state) {
    bool shareAudio = state.value(QLatin1String(qt_contract::kShareAudioDefault)).toBool();
    bool exclude = state.value(QLatin1String(qt_contract::kExcludeTeamSpeak)).toBool();
    bool playStartSound = state.value(QLatin1String(qt_contract::kPlayStreamStartSound)).toBool(true);
    bool playStopSound = state.value(QLatin1String(qt_contract::kPlayStreamStopSound)).toBool(true);
    QString startSoundFile = state.value(QLatin1String(qt_contract::kStreamStartSoundFile)).toString();
    QString stopSoundFile = state.value(QLatin1String(qt_contract::kStreamStopSoundFile)).toString();
    QString language = state.value(QLatin1String(qt_contract::kLanguage)).toString(QStringLiteral("auto"));
    bool showUpdateAlert = state.value(QLatin1String(qt_contract::kShowUpdateAlert)).toBool(true);
    if (!runOptionsDialog(parent, state, &shareAudio, &exclude, &playStartSound, &playStopSound, &startSoundFile,
                          &stopSoundFile, &language, &showUpdateAlert))
        return false;
    i18n::setPreference(language);
    qtCommand(QLatin1String(qt_contract::kCmdSetOptions),
              QJsonObject{
                  {QLatin1String(qt_contract::kShareAudio), shareAudio},
                  {QLatin1String(qt_contract::kExcludeTeamSpeak), exclude},
                  {QLatin1String(qt_contract::kPlayStreamStartSound), playStartSound},
                  {QLatin1String(qt_contract::kPlayStreamStopSound), playStopSound},
                  {QLatin1String(qt_contract::kStreamStartSoundFile), startSoundFile},
                  {QLatin1String(qt_contract::kStreamStopSoundFile), stopSoundFile},
                  {QLatin1String(qt_contract::kLanguage), language},
                  {QLatin1String(qt_contract::kShowUpdateAlert), showUpdateAlert},
              });
    return true;
}
