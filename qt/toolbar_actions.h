#pragma once

#include <QColor>
#include <QHash>
#include <QJsonObject>
#include <QList>
#include <QObject>
#include <QPair>
#include <QPointer>
#include <QString>

#include "ts3_compat.h"

class QAction;
class QToolBar;
class QWidget;
class QIcon;

// Identifiants des actions personnalisees Relai exposees dans le selecteur de
// barre d'outils TS3. L'identifiant 32 bits encode le type dans l'octet haut
// (0x03 = QAction), la categorie dans l'octet 16..23 (0x05 = Status) et un
// index dans les 16 bits bas. Les offsets du MainWindow, les IDs natifs et la
// RVA de reconstruction vivent dans la table ts3_compat (profil par version).
namespace relai_toolbar {

inline constexpr int kStartStreamId = 0x0305F001;
inline constexpr int kStopStreamId = 0x0305F002;
inline constexpr int kPauseResumeStreamId = 0x0305F003;
inline constexpr int kSettingsId = 0x0305F004;
inline constexpr int kActionHighByte = 0x03;
inline constexpr int kStatusCategory = 0x05;

} // namespace relai_toolbar

// Quatre actions personnalisees exposees dans le selecteur de barre d'outils
// TS3 et synchronisees avec l'etat Stream pousse par Go.
class ToolbarActions : public QObject {
public:
    explicit ToolbarActions(QWidget* dialogParent, QObject* parent = nullptr);

    QAction* startAction() const {
        return start_;
    }
    QAction* stopAction() const {
        return stop_;
    }
    QAction* pauseAction() const {
        return pause_;
    }
    QAction* settingsAction() const {
        return settings_;
    }
    QList<QAction*> actions() const;
    QList<QPair<int, QAction*>> actionEntries() const;

    void setIconColor(const QColor& color);
    void applyState(const QJsonObject& state);

private:
    void retranslate();
    void refreshPausePresentation();
    void refreshIcons();

    QPointer<QWidget> dialogParent_;
    QJsonObject state_;
    QString language_;
    QColor iconColor_;
    bool pausedShown_ = false;
    QAction* start_ = nullptr;
    QAction* stop_ = nullptr;
    QAction* pause_ = nullptr;
    QAction* settings_ = nullptr;
};

// Insertion/retrait dans la table d'actions TS3 (expose pour les tests
// headless avec une QHash simulee).
void registerToolbarActions(QHash<int, QObject*>& actionMap, const ToolbarActions& actions);
void unregisterToolbarActions(QHash<int, QObject*>& actionMap, const ToolbarActions& actions);

// Cycle de vie dans le processus TS3 (thread GUI uniquement).
void qtToolbarSetTs3Version(const char* version);
const Ts3CompatProfile* qtToolbarCompatProfile();
bool qtToolbarEnsure(QWidget* mainWindow);
void qtToolbarSetState(const QJsonObject& state);
void qtToolbarShutdown();
void qtToolbarForgetAfterAppDestroyed();

#ifdef RELAI_TOOLBAR_TEST
// Hooks headless pour tester le cycle de vie sans binaire TeamSpeak 3.
namespace relai_toolbar_test {
struct HostHooks {
    bool (*resolve)(QWidget*, QToolBar*&, QHash<int, QObject*>*&);
    bool (*moduleMatches)();
    void (*rebuild)(QWidget*);
};
void setHostHooks(const HostHooks* hooks);
} // namespace relai_toolbar_test
#endif
