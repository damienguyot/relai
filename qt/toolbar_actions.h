#pragma once

#include <QColor>
#include <QHash>
#include <QJsonObject>
#include <QList>
#include <QObject>
#include <QPair>
#include <QPointer>
#include <QString>

class QAction;
class QToolBar;
class QWidget;
class QIcon;

// Contrat interne TS3 3.6.2 build 1695203293 utilise pour enregistrer les
// actions personnalisees dans le selecteur "Personnaliser la barre d'outils".
// L'identifiant 32 bits encode le type dans l'octet haut (0x03 = QAction),
// la categorie dans l'octet 16..23 (0x05 = Status) et un index dans les
// 16 bits bas. MainWindow stocke un QHash<int, QObject*> a +0x3a0.
namespace relai_toolbar {

inline constexpr int kStartStreamId = 0x0305F001;
inline constexpr int kStopStreamId = 0x0305F002;
inline constexpr int kPauseResumeStreamId = 0x0305F003;
inline constexpr int kSettingsId = 0x0305F004;
inline constexpr int kActionHighByte = 0x03;
inline constexpr int kStatusCategory = 0x05;
inline constexpr int kDefaultAwayButtonId = 0x01050006;
inline constexpr int kDefaultSpeakerButtonId = 0x0105000A;
inline constexpr quintptr kMainWindowToolBarOffset = 0x38;
inline constexpr quintptr kMainWindowActionMapOffset = 0x3a0;
inline constexpr quintptr kRebuildToolbarRva = 0x2335F0;
// Prologue exact de 0x2335f0 (TS3 3.6.2 build 1695203293) : push rbp avec
// prefixe REX 0x40, pushes callee-saved, mov rbp/rsp, sub rsp,0x40, mov rbx,rcx.
inline constexpr unsigned char kRebuildToolbarPrologue[] = {0x40, 0x55, 0x53, 0x56, 0x57, 0x41, 0x54,
                                                            0x41, 0x55, 0x41, 0x56, 0x48, 0x8B, 0xEC,
                                                            0x48, 0x83, 0xEC, 0x40, 0x48, 0x8B, 0xD9};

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
