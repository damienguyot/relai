#include "toolbar_actions.h"

#include <windows.h>

#include <QAction>
#include <QApplication>
#include <QIcon>
#include <QMetaObject>
#include <QPainter>
#include <QPalette>
#include <QPixmap>
#include <QToolBar>
#include <QVariant>

#include <cstring>

#include "i18n.h"
#include "qt_contract_generated.h"
#include "qt_shared.h"
#include "stream_actions.h"

namespace {

using ToolbarMap = QHash<int, QObject*>;

const Ts3CompatProfile* g_ts3Compat = nullptr;
bool g_prologueWarned = false;
bool g_resolveWarned = false;

QIcon paintIcon(const QString& kind, const QColor& color) {
    auto paint = [&](int size) {
        QPixmap pm(size, size);
        pm.fill(Qt::transparent);
        QPainter p(&pm);
        p.setRenderHint(QPainter::Antialiasing, true);
        p.scale(size / 16.0, size / 16.0);
        p.setPen(QPen(color, 1.5, Qt::SolidLine, Qt::RoundCap, Qt::RoundJoin));
        p.setBrush(Qt::NoBrush);
        if (kind == QLatin1String("start") || kind == QLatin1String("resume")) {
            p.drawRoundedRect(QRectF(2, 2, 12, 12), 3, 3);
            p.setPen(Qt::NoPen);
            p.setBrush(color);
            QPolygonF play;
            play << QPointF(6.4, 4.9) << QPointF(11.1, 8.0) << QPointF(6.4, 11.1);
            p.drawPolygon(play);
        } else if (kind == QLatin1String("stop")) {
            p.drawRoundedRect(QRectF(2, 2, 12, 12), 3, 3);
            p.setPen(Qt::NoPen);
            p.setBrush(color);
            p.drawRoundedRect(QRectF(5, 5, 6, 6), 1, 1);
        } else if (kind == QLatin1String("pause")) {
            p.setPen(Qt::NoPen);
            p.setBrush(color);
            p.drawRoundedRect(QRectF(4.2, 3.2, 2.6, 9.6), 1.1, 1.1);
            p.drawRoundedRect(QRectF(9.2, 3.2, 2.6, 9.6), 1.1, 1.1);
        } else {
            p.drawLine(QPointF(2.8, 4.2), QPointF(13.2, 4.2));
            p.drawLine(QPointF(2.8, 8.0), QPointF(13.2, 8.0));
            p.drawLine(QPointF(2.8, 11.8), QPointF(13.2, 11.8));
            p.setPen(Qt::NoPen);
            p.setBrush(color);
            p.drawRoundedRect(QRectF(4.6, 2.6, 2.4, 3.2), 0.9, 0.9);
            p.drawRoundedRect(QRectF(9.0, 6.4, 2.4, 3.2), 0.9, 0.9);
            p.drawRoundedRect(QRectF(5.8, 10.2, 2.4, 3.2), 0.9, 0.9);
        }
        p.end();
        return pm;
    };
    QIcon icon;
    icon.addPixmap(paint(16));
    icon.addPixmap(paint(32));
    return icon;
}

QColor defaultIconColor() {
    if (!qApp)
        return QColor(Qt::white);
    const QPalette pal = qApp->palette();
    QColor c = pal.color(QPalette::ButtonText);
    if (!c.isValid() || c.alpha() == 0)
        c = pal.color(QPalette::WindowText);
    return c.isValid() ? c : QColor(Qt::white);
}

bool ts3ModuleMatches() {
    const Ts3CompatProfile* profile = g_ts3Compat;
    if (!profile)
        return false;
    HMODULE exe = GetModuleHandleW(nullptr);
    if (!exe)
        return false;
    wchar_t path[MAX_PATH] = {};
    const DWORD len = GetModuleFileNameW(nullptr, path, MAX_PATH);
    if (len == 0 || len >= MAX_PATH)
        return false;
    const wchar_t* fileName = path;
    for (const wchar_t* p = path; *p; ++p) {
        if (*p == L'\\' || *p == L'/')
            fileName = p + 1;
    }
    if (_wcsicmp(fileName, L"ts3client_win64.exe") != 0)
        return false;
    const auto* prologue =
        reinterpret_cast<const unsigned char*>(reinterpret_cast<quintptr>(exe) + profile->toolbar.rebuild_rva);
    MEMORY_BASIC_INFORMATION mbi{};
    if (VirtualQuery(prologue, &mbi, sizeof(mbi)) == 0 || mbi.State != MEM_COMMIT ||
        (mbi.Protect & (PAGE_EXECUTE_READ | PAGE_EXECUTE_READWRITE | PAGE_READONLY)) == 0)
        return false;
    return std::memcmp(prologue, profile->toolbar.rebuild_prologue, profile->toolbar.rebuild_prologue_len) == 0;
}

void callRebuildToolbar(QWidget* mainWindow) {
    const Ts3CompatProfile* profile = g_ts3Compat;
    if (!mainWindow || !profile || !ts3ModuleMatches())
        return;
    using RebuildFn = void (*)(void*);
    HMODULE exe = GetModuleHandleW(nullptr);
    auto fn = reinterpret_cast<RebuildFn>(reinterpret_cast<quintptr>(exe) + profile->toolbar.rebuild_rva);
    fn(mainWindow);
}

bool resolveMainWindow(QWidget* widget, QToolBar*& toolbar, ToolbarMap*& map) {
    const Ts3CompatProfile* profile = g_ts3Compat;
    if (!profile || !widget || !widget->metaObject())
        return false;
    if (QLatin1String(widget->metaObject()->className()) != QLatin1String("MainWindow"))
        return false;
    const auto* base = reinterpret_cast<const char*>(widget);
    auto* toolbarObj = *reinterpret_cast<QObject* const*>(base + profile->toolbar.main_window_toolbar_offset);
    toolbar = qobject_cast<QToolBar*>(toolbarObj);
    if (!toolbar)
        return false;
    map = reinterpret_cast<ToolbarMap*>(const_cast<char*>(base + profile->toolbar.main_window_action_map_offset));
    // Les boutons Away/Speaker sont enregistres par TS3 lors de la premiere
    // construction de la barre : leur presence garantit que la table d'actions
    // et le QToolBar sont prets.
    return map->contains(profile->toolbar.default_away_button_id) &&
           map->contains(profile->toolbar.default_speaker_button_id);
}

QPointer<QWidget> g_mainWindow;
ToolbarActions* g_actions = nullptr;
QJsonObject g_state;

#ifdef RELAI_TOOLBAR_TEST
using TestHostHooks = ::relai_toolbar_test::HostHooks;
TestHostHooks g_testHooks{};
bool g_testHooksActive = false;
#endif

bool hostResolveMainWindow(QWidget* widget, QToolBar*& toolbar, ToolbarMap*& map) {
#ifdef RELAI_TOOLBAR_TEST
    if (g_testHooksActive)
        return g_testHooks.resolve(widget, toolbar, map);
#endif
    return resolveMainWindow(widget, toolbar, map);
}

bool hostModuleMatches() {
#ifdef RELAI_TOOLBAR_TEST
    if (g_testHooksActive)
        return g_testHooks.moduleMatches();
#endif
    return ts3ModuleMatches();
}

void hostRebuildToolbar(QWidget* mainWindow) {
#ifdef RELAI_TOOLBAR_TEST
    if (g_testHooksActive) {
        g_testHooks.rebuild(mainWindow);
        return;
    }
#endif
    callRebuildToolbar(mainWindow);
}

void detachController(bool rebuild) {
    if (!g_actions)
        return;
    QWidget* oldWindow = g_mainWindow.data();
    if (oldWindow) {
        QToolBar* toolbar = nullptr;
        ToolbarMap* map = nullptr;
        if (hostResolveMainWindow(oldWindow, toolbar, map)) {
            unregisterToolbarActions(*map, *g_actions);
            if (rebuild && hostModuleMatches()) {
                hostRebuildToolbar(oldWindow);
            }
        }
    }
    if (rebuild) {
        for (QAction* action : g_actions->actions()) {
            const QList<QWidget*> associated = action->associatedWidgets();
            for (QWidget* w : associated) {
                if (w)
                    w->removeAction(action);
            }
        }
    }
    delete g_actions;
    g_actions = nullptr;
    g_mainWindow.clear();
}

} // namespace

#ifdef RELAI_TOOLBAR_TEST
namespace relai_toolbar_test {
void setHostHooks(const HostHooks* hooks) {
    if (hooks) {
        g_testHooks = *hooks;
        g_testHooksActive = true;
    } else {
        g_testHooks = HostHooks{};
        g_testHooksActive = false;
    }
}
} // namespace relai_toolbar_test
#endif

void qtToolbarSetTs3Version(const char* version) {
    g_ts3Compat = ts3_compat_find_version(version);
    g_prologueWarned = false;
    g_resolveWarned = false;
}

const Ts3CompatProfile* qtToolbarCompatProfile() {
    return g_ts3Compat;
}

ToolbarActions::ToolbarActions(QWidget* dialogParent, QObject* parent)
    : QObject(parent), dialogParent_(dialogParent), iconColor_(defaultIconColor()) {
    language_ = i18n::activeLanguage();
    start_ = new QAction(this);
    stop_ = new QAction(this);
    pause_ = new QAction(this);
    settings_ = new QAction(this);
    retranslate();
    refreshIcons();
    connect(start_, &QAction::triggered, this, [this]() {
        if (start_ && start_->isEnabled())
            runShareFlow(dialogParent_.data(), state_);
    });
    connect(stop_, &QAction::triggered, this, [this]() {
        if (stop_ && stop_->isEnabled())
            qtCommand(QLatin1String(qt_contract::kCmdStopShare));
    });
    connect(pause_, &QAction::triggered, this, [this]() {
        if (pause_ && pause_->isEnabled())
            qtCommand(QLatin1String(qt_contract::kCmdTogglePause));
    });
    connect(settings_, &QAction::triggered, this, [this]() { runOptionsFlow(dialogParent_.data(), state_); });
    applyState(QJsonObject());
}

QList<QAction*> ToolbarActions::actions() const {
    return {start_, stop_, pause_, settings_};
}

QList<QPair<int, QAction*>> ToolbarActions::actionEntries() const {
    return {
        {relai_toolbar::kStartStreamId, start_},
        {relai_toolbar::kStopStreamId, stop_},
        {relai_toolbar::kPauseResumeStreamId, pause_},
        {relai_toolbar::kSettingsId, settings_},
    };
}

void ToolbarActions::setIconColor(const QColor& color) {
    if (!color.isValid() || color == iconColor_)
        return;
    iconColor_ = color;
    refreshIcons();
}

void ToolbarActions::retranslate() {
    start_->setText(trText("Commencer un stream"));
    stop_->setText(trText("Arrêter le stream"));
    pause_->setText(trText("Pause/Reprendre le stream"));
    settings_->setText(trText("Réglages"));
    start_->setToolTip(start_->text());
    stop_->setToolTip(stop_->text());
    settings_->setToolTip(settings_->text());
    refreshPausePresentation();
}

void ToolbarActions::refreshPausePresentation() {
    const bool paused = state_.value(QLatin1String(qt_contract::kPublishPaused)).toBool();
    const QString tip = paused ? trText("Reprendre le stream") : trText("Mettre le stream en pause");
    if (pause_) {
        pause_->setToolTip(tip);
        pause_->setStatusTip(tip);
    }
}

void ToolbarActions::refreshIcons() {
    start_->setIcon(paintIcon(QStringLiteral("start"), iconColor_));
    stop_->setIcon(paintIcon(QStringLiteral("stop"), iconColor_));
    pause_->setIcon(paintIcon(pausedShown_ ? QStringLiteral("resume") : QStringLiteral("pause"), iconColor_));
    settings_->setIcon(paintIcon(QStringLiteral("settings"), iconColor_));
}

void ToolbarActions::applyState(const QJsonObject& state) {
    const QString lang = i18n::activeLanguage();
    if (lang != language_) {
        language_ = lang;
        retranslate();
    }
    state_ = state;
    const bool connected = state.value(QLatin1String(qt_contract::kConnected)).toBool();
    const bool publishActive = state.value(QLatin1String(qt_contract::kPublishActive)).toBool();
    const bool publishPaused = state.value(QLatin1String(qt_contract::kPublishPaused)).toBool();
    start_->setEnabled(connected && !publishActive);
    stop_->setEnabled(publishActive);
    pause_->setEnabled(publishActive);
    settings_->setEnabled(true);
    refreshPausePresentation();
    if (pausedShown_ != publishPaused) {
        pausedShown_ = publishPaused;
        pause_->setIcon(paintIcon(pausedShown_ ? QStringLiteral("resume") : QStringLiteral("pause"), iconColor_));
    }
}

void registerToolbarActions(QHash<int, QObject*>& actionMap, const ToolbarActions& actions) {
    for (const auto& entry : actions.actionEntries())
        actionMap.insert(entry.first, entry.second);
}

void unregisterToolbarActions(QHash<int, QObject*>& actionMap, const ToolbarActions& actions) {
    for (const auto& entry : actions.actionEntries()) {
        auto it = actionMap.find(entry.first);
        if (it != actionMap.end() && it.value() == entry.second)
            actionMap.erase(it);
    }
}

bool qtToolbarEnsure(QWidget* mainWindow) {
    if (!mainWindow)
        return false;
    if (g_actions && g_mainWindow.data() == mainWindow)
        return true;
    QToolBar* toolbar = nullptr;
    ToolbarMap* map = nullptr;
    if (!hostResolveMainWindow(mainWindow, toolbar, map)) {
        if (!g_resolveWarned && mainWindow->metaObject() &&
            QLatin1String(mainWindow->metaObject()->className()) == QLatin1String("MainWindow")) {
            g_resolveWarned = true;
            qtLog(QStringLiteral("barre d'outils TS3 : MainWindow non prete ou offsets invalides"));
        }
        return false;
    }
    if (!hostModuleMatches()) {
        if (!g_prologueWarned) {
            g_prologueWarned = true;
            qtLog(QStringLiteral("barre d'outils TS3 : binaire non reconnu, actions ignorees"));
        }
        return false;
    }
    if (g_actions)
        detachController(true);
    auto* actions = new ToolbarActions(mainWindow);
    actions->setIconColor(toolbar->palette().color(QPalette::ButtonText));
    actions->applyState(g_state);
    registerToolbarActions(*map, *actions);
    g_actions = actions;
    g_mainWindow = mainWindow;
    qtLog(QStringLiteral("barre d'outils TS3 : 4 actions personnalisees enregistrees"));
    hostRebuildToolbar(mainWindow);
    return true;
}

void qtToolbarSetState(const QJsonObject& state) {
    g_state = state;
    if (g_actions)
        g_actions->applyState(state);
}

void qtToolbarShutdown() {
    // Ne jamais demander a TS3 de reconstruire sa barre d'outils pendant son
    // propre arret : RebuildToolbar dereference un etat deja libere et fait
    // planter ts3client (0xc0000005 dans ts3client_win64). On retire seulement
    // les actions Relai de la table et on libere le controleur.
    detachController(false);
    g_state = QJsonObject();
}

void qtToolbarForgetAfterAppDestroyed() {
    g_actions = nullptr;
    g_mainWindow.clear();
    g_state = QJsonObject();
}
