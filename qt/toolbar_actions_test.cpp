// Test headless des quatre actions personnalisees de la barre d'outils TS3 :
// libelles traduits, icones, etats, envoi des commandes et contrat de la table
// d'actions TS3 (IDs + QHash<int, QObject*>).
#include "i18n.h"
#include "toolbar_actions.h"

#include <QAction>
#include <QApplication>
#include <QHash>
#include <QJsonObject>
#include <QMetaObject>
#include <QStringList>
#include <QToolBar>
#include <QWidget>

#include <cstdio>
#include <cstring>

QStringList g_commands;
QList<QJsonObject> g_payloads;
bool g_shareAccept = false;
bool g_optionsAccept = false;
QString g_optionsLanguage = QStringLiteral("en");
QString g_testDataDir;

QString qtCommand(const QString& cmd, const QJsonObject& payload) {
    g_commands.append(cmd);
    g_payloads.append(payload);
    return QStringLiteral("{}");
}
QString qtDataDir() {
    return g_testDataDir;
}
void qtLog(const QString&) {}
bool qtDebugMarker(const QString&) {
    return false;
}
bool runShareDialog(QWidget*, const QJsonObject&, const QJsonObject&, QJsonObject* outPayload) {
    if (!g_shareAccept)
        return false;
    *outPayload = QJsonObject{{QStringLiteral("name"), QStringLiteral("Flux barre")},
                              {QStringLiteral("resolution"), QStringLiteral("1080p")}};
    return true;
}
bool runOptionsDialog(QWidget*, const QJsonObject&, bool* outShareAudio, bool* outExclude,
                      bool* outPlayStreamStartSound, bool* outPlayStreamStopSound, QString* outStreamStartSoundFile,
                      QString* outStreamStopSoundFile, QString* outLanguage, bool* outShowUpdateAlert) {
    if (!g_optionsAccept)
        return false;
    *outShareAudio = true;
    *outExclude = false;
    *outPlayStreamStartSound = false;
    *outPlayStreamStopSound = true;
    *outStreamStartSoundFile = QStringLiteral("start.mp3");
    *outStreamStopSoundFile = QStringLiteral("stop.mp3");
    *outLanguage = g_optionsLanguage;
    *outShowUpdateAlert = true;
    return true;
}

namespace {

int failures = 0;

void check(bool cond, const char* label) {
    if (cond) {
        std::printf("OK %s\n", label);
    } else {
        std::printf("FAIL %s\n", label);
        ++failures;
    }
    std::fflush(stdout);
}

QJsonObject streamState(bool connected, bool active, bool paused) {
    QJsonObject state;
    state[QStringLiteral("connected")] = connected;
    state[QStringLiteral("publishActive")] = active;
    state[QStringLiteral("publishPaused")] = paused;
    state[QStringLiteral("shareAudioDefault")] = false;
    state[QStringLiteral("excludeTeamSpeak")] = false;
    state[QStringLiteral("language")] = QStringLiteral("auto");
    return state;
}

void clearCommands() {
    g_commands.clear();
    g_payloads.clear();
}

void testToolbarActions(ToolbarActions& actions) {
    check(actions.actions().size() == 4, "quatre actions exposees");
    check(actions.startAction()->text() == QStringLiteral("Commencer un stream") &&
              actions.stopAction()->text() == QStringLiteral("Arrêter le stream") &&
              actions.pauseAction()->text() == QStringLiteral("Pause/Reprendre le stream") &&
              actions.settingsAction()->text() == QStringLiteral("Réglages"),
          "libelles francais des quatre actions");
    check(!actions.startAction()->icon().isNull() && !actions.stopAction()->icon().isNull() &&
              !actions.pauseAction()->icon().isNull() && !actions.settingsAction()->icon().isNull(),
          "les quatre actions ont une icone");
    check(!actions.startAction()->isEnabled() && !actions.stopAction()->isEnabled() &&
              !actions.pauseAction()->isEnabled() && actions.settingsAction()->isEnabled(),
          "etat initial : seule Reglages active");
    check(actions.pauseAction()->toolTip() == QStringLiteral("Mettre le stream en pause"),
          "infobulle Pause par defaut");

    actions.applyState(streamState(true, false, false));
    check(actions.startAction()->isEnabled() && !actions.stopAction()->isEnabled() &&
              !actions.pauseAction()->isEnabled() && actions.settingsAction()->isEnabled(),
          "connecte hors publication : Commencer actif, Pause/Arreter inactifs");
    clearCommands();
    g_shareAccept = false;
    actions.startAction()->trigger();
    check(g_commands.size() == 1 && g_commands.first() == QStringLiteral("list_sources"),
          "Commencer ouvre le dialogue apres list_sources");
    clearCommands();
    g_shareAccept = true;
    actions.startAction()->trigger();
    check(g_commands.size() == 2 && g_commands.at(0) == QStringLiteral("list_sources") &&
              g_commands.at(1) == QStringLiteral("share") && !g_payloads.isEmpty() &&
              g_payloads.last().value(QStringLiteral("name")).toString() == QStringLiteral("Flux barre"),
          "Commencer envoie share avec le payload du dialogue");

    actions.applyState(streamState(true, true, false));
    check(!actions.startAction()->isEnabled() && actions.stopAction()->isEnabled() &&
              actions.pauseAction()->isEnabled() && actions.settingsAction()->isEnabled(),
          "en publication : Commencer inactif, Pause/Arreter actifs");
    const qint64 pauseIconActive = actions.pauseAction()->icon().cacheKey();
    clearCommands();
    actions.pauseAction()->trigger();
    check(g_commands.size() == 1 && g_commands.first() == QStringLiteral("toggle_pause"),
          "Pause/Reprendre envoie toggle_pause");
    clearCommands();
    actions.stopAction()->trigger();
    check(g_commands.size() == 1 && g_commands.first() == QStringLiteral("stop_share"), "Arreter envoie stop_share");

    actions.applyState(streamState(true, true, true));
    check(actions.pauseAction()->toolTip() == QStringLiteral("Reprendre le stream"),
          "infobulle Pause devient Reprendre si publie en pause");
    check(actions.pauseAction()->icon().cacheKey() != pauseIconActive, "icone Pause remplacee par l'icone Reprendre");
    check(actions.pauseAction()->text() == QStringLiteral("Pause/Reprendre le stream"),
          "texte Pause/Reprendre stable dans le selecteur");

    clearCommands();
    g_optionsAccept = true;
    g_optionsLanguage = QStringLiteral("en");
    actions.settingsAction()->trigger();
    check(g_commands.size() == 1 && g_commands.first() == QStringLiteral("set_options") &&
              g_payloads.last().value(QStringLiteral("shareAudio")).toBool() &&
              !g_payloads.last().value(QStringLiteral("excludeTeamSpeak")).toBool() &&
              !g_payloads.last().value(QStringLiteral("playStreamStartSound")).toBool() &&
              g_payloads.last().value(QStringLiteral("playStreamStopSound")).toBool() &&
              g_payloads.last().value(QStringLiteral("streamStartSoundFile")).toString() ==
                  QStringLiteral("start.mp3") &&
              g_payloads.last().value(QStringLiteral("language")).toString() == QStringLiteral("en") &&
              g_payloads.last().value(QStringLiteral("showUpdateAlert")).toBool(),
          "Reglages envoie set_options avec les valeurs du dialogue");
    check(i18n::preference() == QStringLiteral("en"), "Reglages applique la langue choisie");

    actions.applyState(streamState(true, true, true));
    check(actions.startAction()->text() == QStringLiteral("Start a stream") &&
              actions.stopAction()->text() == QStringLiteral("Stop stream") &&
              actions.pauseAction()->text() == QStringLiteral("Pause/Resume stream") &&
              actions.settingsAction()->text() == QStringLiteral("Settings"),
          "retraduction anglaise des quatre actions");
    check(actions.pauseAction()->toolTip() == QStringLiteral("Resume stream"), "infobulle anglaise reprise");

    const struct {
        const char* code;
        const char* pause;
        const char* settings;
    } translations[] = {
        {"fr", "Pause/Reprendre le stream", "Réglages"},
        {"en", "Pause/Resume stream", "Settings"},
        {"es", "Pausar/Reanudar el stream", "Ajustes"},
        {"ru", "Пауза/Возобновить стрим", "Настройки"},
        {"zh", "暂停/恢复直播", "设置"},
    };
    bool allTranslated = true;
    for (const auto& tr : translations) {
        i18n::setPreference(QString::fromLatin1(tr.code));
        actions.applyState(streamState(true, false, false));
        allTranslated = allTranslated && actions.pauseAction()->text() == QString::fromUtf8(tr.pause) &&
                        actions.settingsAction()->text() == QString::fromUtf8(tr.settings);
    }
    check(allTranslated, "textes traduits dans les cinq langues");
    i18n::setPreference(QStringLiteral("fr"));
    actions.applyState(streamState(true, false, false));
}

bool testCompatProfile(const Ts3CompatProfile*& profile) {
    profile = ts3_compat_find_version("3.6.2 [Build: 1695203293]");
    check(profile != nullptr, "profil de compatibilite TS3 3.6.2 present");
    if (!profile)
        return false;
    check(std::strcmp(profile->version, "3.6.2") == 0 && std::strcmp(profile->build, "1695203293") == 0 &&
              std::strcmp(profile->stable_version, "3.6.2 [Stable]") == 0 &&
              std::strcmp(profile->lib_version, "3.6.2 [Build: 1695203293]") == 0,
          "profil TS3 3.6.2 identifie par version et build");
    check(profile->toolbar.main_window_toolbar_offset == 0x38 &&
              profile->toolbar.main_window_action_map_offset == 0x3a0 && profile->toolbar.rebuild_rva == 0x2335F0,
          "offsets et RVA TS3 3.6.2 verrouilles dans la table");
    {
        static constexpr unsigned char expected[] = {0x40, 0x55, 0x53, 0x56, 0x57, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56,
                                                     0x48, 0x8B, 0xEC, 0x48, 0x83, 0xEC, 0x40, 0x48, 0x8B, 0xD9};
        bool same = profile->toolbar.rebuild_prologue_len == sizeof(expected);
        for (size_t i = 0; same && i < sizeof(expected); ++i)
            same = expected[i] == profile->toolbar.rebuild_prologue[i];
        check(same, "prologue RVA 0x2335f0 exact dans la table (21 octets, prefixe REX 0x40)");
    }
    check(ts3_compat_count() == 1 && ts3_compat_find_version("3.6.2 [Stable]") == profile,
          "table TS3 limitee a 3.6.2 stable");
    check(ts3_compat_find_version("3.6.3 [Build: 1695203293]") == nullptr &&
              ts3_compat_find_version("3.6.2 [Build: 1695203292]") == nullptr &&
              ts3_compat_find_version("3.6.2") == nullptr,
          "versions TS3 hors table refusees");
    qtToolbarSetTs3Version("3.6.2 [Build: 1695203293]");
    check(qtToolbarCompatProfile() == profile, "profil TS3 3.6.2 selectionne pour la barre d'outils");
    qtToolbarSetTs3Version("3.6.3 [Build: 1695203293]");
    check(qtToolbarCompatProfile() == nullptr, "version TS3 inconnue sans profil barre d'outils");
    qtToolbarSetTs3Version("3.6.2 [Build: 1695203293]");
    return true;
}

void testActionMap(ToolbarActions& actions, const Ts3CompatProfile* profile) {
    const auto entries = actions.actionEntries();
    bool idsValid = entries.size() == 4;
    QHash<int, bool> seenIds;
    for (const auto& entry : entries) {
        const int id = entry.first;
        idsValid = idsValid && id > 0 && ((id >> 24) & 0xFF) == relai_toolbar::kActionHighByte &&
                   ((id >> 16) & 0xFF) == relai_toolbar::kStatusCategory && (id & 0xFFFF) != 0 &&
                   !seenIds.contains(id) && entry.second != nullptr;
        seenIds.insert(id, true);
    }
    check(idsValid, "IDs 32 bits QAction categorie Status uniques");
    check(relai_toolbar::kStartStreamId == 0x0305F001 && relai_toolbar::kStopStreamId == 0x0305F002 &&
              relai_toolbar::kPauseResumeStreamId == 0x0305F003 && relai_toolbar::kSettingsId == 0x0305F004,
          "IDs personnalises stables");
    check(sizeof(QHash<int, QObject*>) == sizeof(void*), "QHash TS3 = un pointeur QHashData");

    QHash<int, QObject*> actionMap;
    QAction nativeAway;
    QAction nativeSpeaker;
    const int awayId = profile->toolbar.default_away_button_id;
    const int speakerId = profile->toolbar.default_speaker_button_id;
    actionMap.insert(awayId, &nativeAway);
    actionMap.insert(speakerId, &nativeSpeaker);
    registerToolbarActions(actionMap, actions);
    check(actionMap.size() == 6 && actionMap.value(awayId) == &nativeAway &&
              actionMap.value(speakerId) == &nativeSpeaker,
          "enregistrement preserve les actions natives");
    bool mapValid = true;
    for (const auto& entry : entries) {
        QObject* obj = actionMap.value(entry.first);
        mapValid = mapValid && obj == entry.second && QAction::staticMetaObject.cast(obj) == entry.second;
    }
    check(mapValid, "la table TS3 retrouve chaque QAction par son ID");
    registerToolbarActions(actionMap, actions);
    check(actionMap.size() == 6, "double enregistrement idempotent");
    unregisterToolbarActions(actionMap, actions);
    check(actionMap.size() == 2 && actionMap.contains(awayId) && actionMap.contains(speakerId),
          "desenregistrement retire uniquement les actions Relai");
    QAction foreign;
    actionMap.insert(relai_toolbar::kStartStreamId, &foreign);
    unregisterToolbarActions(actionMap, actions);
    check(actionMap.contains(relai_toolbar::kStartStreamId) &&
              actionMap.value(relai_toolbar::kStartStreamId) == &foreign,
          "desenregistrement ne touche pas une action etrangere");
}

#ifdef RELAI_TOOLBAR_TEST
void testToolbarLifecycle() {
    static QToolBar* s_toolbar = nullptr;
    static QHash<int, QObject*>* s_map = nullptr;
    static int s_rebuildCalls = 0;
    auto resolve = [](QWidget*, QToolBar*& toolbar, QHash<int, QObject*>*& map) {
        toolbar = s_toolbar;
        map = s_map;
        return s_toolbar != nullptr && s_map != nullptr;
    };
    auto moduleMatches = []() { return true; };
    auto rebuild = [](QWidget*) { ++s_rebuildCalls; };
    QToolBar fakeToolbar;
    QHash<int, QObject*> fakeMap;
    s_toolbar = &fakeToolbar;
    s_map = &fakeMap;
    s_rebuildCalls = 0;
    const relai_toolbar_test::HostHooks hooks{resolve, moduleMatches, rebuild};
    relai_toolbar_test::setHostHooks(&hooks);
    QWidget fakeMain;
    check(qtToolbarEnsure(&fakeMain), "controleur attache sur hote simule");
    check(s_rebuildCalls == 1, "reconstruction TS3 demandee a l'installation");
    check(fakeMap.contains(relai_toolbar::kStartStreamId), "actions enregistrees dans la table simulee");
    const int installRebuilds = s_rebuildCalls;
    qtToolbarShutdown();
    check(s_rebuildCalls == installRebuilds, "arret ne reconstruit pas la barre TS3 pendant la fermeture");
    check(fakeMap.isEmpty(), "actions Relai retirees de la table TS3 a l'arret");
    relai_toolbar_test::setHostHooks(nullptr);
}
#endif

} // namespace

int main(int argc, char** argv) {
    qputenv("QT_QPA_PLATFORM", "offscreen");
    QApplication app(argc, argv);
    i18n::setPreference(QStringLiteral("fr"));

    QWidget host;
    ToolbarActions actions(&host);
    testToolbarActions(actions);
    const Ts3CompatProfile* profile = nullptr;
    if (!testCompatProfile(profile)) {
        std::printf("RESULT failures=%d\n", failures);
        return 1;
    }
    testActionMap(actions, profile);
#ifdef RELAI_TOOLBAR_TEST
    testToolbarLifecycle();
#endif

    std::printf("RESULT failures=%d\n", failures);
    return failures == 0 ? 0 : 1;
}
