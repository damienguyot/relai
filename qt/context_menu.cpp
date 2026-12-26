#include "context_menu.h"
#include "qt_contract_generated.h"
#include "i18n.h"

#include <QAction>
#include <QApplication>
#include <QContextMenuEvent>
#include <QJsonArray>
#include <QMenu>
#include <QModelIndex>
#include <QMouseEvent>
#include <QTimer>
#include <QTreeView>
#include <QVariant>

#include "qt_shared.h"

namespace {

QJsonObject streamAtClickedIndex(QTreeView* view, const QPoint& viewportPos, const QJsonObject& state) {
    if (!view)
        return QJsonObject();
    const QModelIndex idx = view->indexAt(viewportPos);
    if (!idx.isValid())
        return QJsonObject();
    if (idx.data(Qt::UserRole).toInt() != 2)
        return QJsonObject(); // 2 = client TreeModel TS3
    const quint64 clid = idx.data(Qt::UserRole + 1).toULongLong();
    return StreamContextMenu::streamForClient(state, clid, idx.data(Qt::DisplayRole).toString());
}

} // namespace

StreamContextMenu::StreamContextMenu(QTreeView* view, QObject* parent) : QObject(parent), view_(view) {
    if (!view_)
        return;
    view_->installEventFilter(this);
    if (QWidget* vp = view_->viewport())
        vp->installEventFilter(this);
}

StreamContextMenu::~StreamContextMenu() {
    if (!view_)
        return;
    view_->removeEventFilter(this);
    if (QWidget* vp = view_->viewport())
        vp->removeEventFilter(this);
}

void StreamContextMenu::setState(const QJsonObject& state) {
    state_ = state;
}

QJsonObject StreamContextMenu::streamForClient(const QJsonObject& state, quint64 clientId, const QString& displayName) {
    const QString viewingId = state.value(QLatin1String(qt_contract::kViewingId)).toString();
    QJsonObject fallback;
    for (const QJsonValue& v : state.value(QLatin1String(qt_contract::kStreams)).toArray()) {
        const QJsonObject stream = v.toObject();
        const QString id = stream.value(QLatin1String(qt_contract::kId)).toString();
        if (id.isEmpty())
            continue;
        bool match = false;
        const quint64 sid = stream.value(QLatin1String(qt_contract::kClientId)).toVariant().toULongLong();
        if (clientId != 0 && sid == clientId) {
            match = true;
        } else if (!displayName.isEmpty()) {
            const QString streamer = stream.value(QLatin1String(qt_contract::kStreamer)).toString();
            match = !streamer.isEmpty() && streamer == displayName;
        }
        if (!match)
            continue;
        if (id == viewingId)
            return stream;
        if (fallback.isEmpty())
            fallback = stream;
    }
    return fallback;
}

QString StreamContextMenu::actionLabel(const QJsonObject& state, const QJsonObject& stream) {
    const QString id = stream.value(QLatin1String(qt_contract::kId)).toString();
    if (id.isEmpty())
        return QString();
    if (state.value(QLatin1String(qt_contract::kViewingId)).toString() == id) {
        return trText("Arrêter de regarder le stream");
    }
    const int accessibility = stream.value(QLatin1String(qt_contract::kAccessibility)).toInt(0);
    if (accessibility == 1)
        return trText("Regarder le stream");
    return trText("Demander pour regarder le stream");
}

void StreamContextMenu::addActionsToMenu(QMenu* menu, const QJsonObject& state, const QJsonObject& stream) {
    if (!menu)
        return;
    // Retire une eventuelle injection precedente (menu TS3 reutilise).
    const QList<QAction*> existing = menu->actions();
    for (QAction* a : existing) {
        if (a && a->property("relaiStreamContext").toBool()) {
            menu->removeAction(a);
            a->deleteLater();
        }
    }
    const QString label = actionLabel(state, stream);
    const QString streamId = stream.value(QLatin1String(qt_contract::kId)).toString();
    if (label.isEmpty() || streamId.isEmpty())
        return;
    const bool stop = state.value(QLatin1String(qt_contract::kViewingId)).toString() == streamId;

    auto* action = new QAction(label, menu);
    action->setProperty("relaiStreamContext", true);
    QObject::connect(action, &QAction::triggered, menu, [streamId, stop]() {
        if (stop) {
            qtCommand(QLatin1String(qt_contract::kCmdLeave), QJsonObject());
            qtCloseStreamTab(streamId);
        } else {
            qtCommand(QLatin1String(qt_contract::kCmdWatch), QJsonObject{{QLatin1String(qt_contract::kId), streamId}});
            qtFocusStreamViewer();
        }
    });
    QAction* first = menu->actions().isEmpty() ? nullptr : menu->actions().first();
    if (first) {
        menu->insertAction(first, action);
        QAction* sep = menu->insertSeparator(first);
        if (sep)
            sep->setProperty("relaiStreamContext", true);
    } else {
        menu->addAction(action);
    }
}

void StreamContextMenu::scheduleInjectToActiveMenu() {
    const quint64 seq = ++requestSeq_;
    retries_ = 0;
    QTimer::singleShot(0, this, [this, seq]() {
        if (seq == requestSeq_)
            injectToActiveMenu();
    });
}

void StreamContextMenu::injectToActiveMenu() {
    const QString id = pendingStream_.value(QLatin1String(qt_contract::kId)).toString();
    if (id.isEmpty())
        return;
    QMenu* menu = qobject_cast<QMenu*>(QApplication::activePopupWidget());
    if (!menu) {
        for (QWidget* w : QApplication::topLevelWidgets()) {
            auto* candidate = qobject_cast<QMenu*>(w);
            if (candidate && candidate->isVisible()) {
                menu = candidate;
                break;
            }
        }
    }
    if (!menu) {
        if (retries_++ < 4) {
            const quint64 seq = requestSeq_;
            QTimer::singleShot(15, this, [this, seq]() {
                if (seq == requestSeq_)
                    injectToActiveMenu();
            });
            return;
        }
        pendingStream_ = QJsonObject();
        return;
    }
    addActionsToMenu(menu, state_, pendingStream_);
    pendingStream_ = QJsonObject();
}

bool StreamContextMenu::eventFilter(QObject* watched, QEvent* event) {
    if (!view_)
        return false;
    if (event->type() != QEvent::ContextMenu && event->type() != QEvent::MouseButtonRelease) {
        return false;
    }
    QPoint pos;
    if (event->type() == QEvent::ContextMenu) {
        auto* ce = static_cast<QContextMenuEvent*>(event);
        auto* source = qobject_cast<QWidget*>(watched);
        pos = source ? view_->viewport()->mapFrom(source, ce->pos()) : ce->pos();
    } else {
        auto* me = static_cast<QMouseEvent*>(event);
        if (me->button() != Qt::RightButton)
            return false;
        auto* source = qobject_cast<QWidget*>(watched);
        pos = source ? view_->viewport()->mapFrom(source, me->pos()) : me->pos();
    }
    const QJsonObject stream = streamAtClickedIndex(view_, pos, state_);
    if (stream.value(QLatin1String(qt_contract::kId)).toString().isEmpty()) {
        pendingStream_ = QJsonObject();
        ++requestSeq_;
        return false;
    }
    pendingStream_ = stream;
    scheduleInjectToActiveMenu();
    return false;
}
