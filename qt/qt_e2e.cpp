#include "qt_e2e.h"

#include <QAbstractButton>
#include <QApplication>
#include <QCheckBox>
#include <QComboBox>
#include <QCoreApplication>
#include <QDialog>
#include <QDir>
#include <QFile>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLabel>
#include <QLineEdit>
#include <QListWidget>
#include <QPointer>
#include <QTabBar>
#include <QTimer>
#include <QWidget>

#include "qt_contract_generated.h"
#include "qt_diagnostics.h"
#include "qt_panels.h"
#include "qt_shared.h"
#include "widgets.h"

namespace {

QPointer<QTimer> g_timer;

QString e2eDir() {
    return qtDataDir() + QStringLiteral("/e2e");
}

QString requestPath() {
    return e2eDir() + QStringLiteral("/request.json");
}

QString responsePath() {
    return e2eDir() + QStringLiteral("/response.json");
}

QWidget* findTarget(const QString& target) {
    if (target.isEmpty())
        return nullptr;
    QWidget* fallback = nullptr;
    const QList<QWidget*> widgets = QApplication::allWidgets();
    for (QWidget* w : widgets) {
        if (!w)
            continue;
        bool match = w->objectName() == target;
        if (!match) {
            if (auto* button = qobject_cast<QAbstractButton*>(w)) {
                QString text = button->text();
                text.remove(QLatin1Char('&'));
                match = text == target;
            } else if (auto* label = qobject_cast<QLabel*>(w)) {
                match = label->text() == target;
            }
        }
        if (!match)
            continue;
        if (w->isVisible())
            return w;
        if (!fallback)
            fallback = w;
    }
    return fallback;
}

QJsonObject tabsSnapshot() {
    QJsonObject result;
    for (QWidget* w : QApplication::allWidgets()) {
        auto* tabs = qobject_cast<QTabBar*>(w);
        if (!tabs || tabs->objectName() != QLatin1String("relaiTabBar"))
            continue;
        QJsonArray entries;
        for (int i = 0; i < tabs->count(); ++i) {
            QJsonObject entry;
            entry[QStringLiteral("text")] = tabs->tabText(i);
            const QColor color = tabs->tabTextColor(i);
            entry[QStringLiteral("color")] = color.isValid() ? color.name(QColor::HexArgb) : QString();
            entries.append(entry);
        }
        result[QStringLiteral("tabs")] = entries;
        result[QStringLiteral("currentIndex")] = tabs->currentIndex();
        result[QStringLiteral("visible")] = tabs->isVisible();
        break;
    }
    return result;
}

QJsonArray streamTabsSnapshot() {
    QJsonArray entries;
    for (QWidget* w : QApplication::allWidgets()) {
        auto* tabs = qobject_cast<QTabBar*>(w);
        if (!tabs || tabs->objectName() != QLatin1String("relaiStreamTabBar"))
            continue;
        for (int i = 0; i < tabs->count(); ++i) {
            QJsonObject entry;
            entry[QStringLiteral("text")] = tabs->tabText(i);
            entry[QStringLiteral("current")] = i == tabs->currentIndex();
            entries.append(entry);
        }
        break;
    }
    return entries;
}

QJsonArray videosSnapshot() {
    QJsonArray entries;
    for (QWidget* w : QApplication::allWidgets()) {
        if (!w || w->objectName() != QLatin1String("relaiVideoWidget"))
            continue;
        auto* video = static_cast<VideoWidget*>(w);
        const QSize size = video->frameSize();
        QJsonObject entry;
        entry[QStringLiteral("visible")] = video->isVisible();
        entry[QStringLiteral("hasFrame")] = video->hasFrame();
        entry[QStringLiteral("width")] = size.width();
        entry[QStringLiteral("height")] = size.height();
        entries.append(entry);
    }
    return entries;
}

QJsonObject snapshot() {
    QJsonObject data = tabsSnapshot();
    data[QStringLiteral("streamTabs")] = streamTabsSnapshot();
    data[QStringLiteral("videos")] = videosSnapshot();
    QJsonArray dialogs;
    for (QWidget* w : QApplication::topLevelWidgets()) {
        if (!w || !w->isVisible())
            continue;
        if (auto* dlg = qobject_cast<QDialog*>(w))
            dialogs.append(dlg->windowTitle());
    }
    data[QStringLiteral("dialogs")] = dialogs;

    QJsonArray buttons;
    QJsonArray checks;
    QJsonArray labels;
    QJsonArray lists;
    for (QWidget* w : QApplication::allWidgets()) {
        if (!w)
            continue;
        if (auto* button = qobject_cast<QAbstractButton*>(w)) {
            if (!button->isVisible())
                continue;
            QJsonObject entry;
            entry[QLatin1String(qt_contract::kName)] = button->objectName();
            entry[QStringLiteral("text")] = button->text();
            entry[QStringLiteral("enabled")] = button->isEnabled();
            if (auto* check = qobject_cast<QCheckBox*>(button))
                entry[QStringLiteral("checked")] = check->isChecked();
            buttons.append(entry);
            if (qobject_cast<QCheckBox*>(button))
                checks.append(entry);
        } else if (auto* label = qobject_cast<QLabel*>(w)) {
            if (!label->isVisible())
                continue;
            QJsonObject entry;
            entry[QLatin1String(qt_contract::kName)] = label->objectName();
            entry[QStringLiteral("text")] = label->text();
            labels.append(entry);
        } else if (auto* list = qobject_cast<QListWidget*>(w)) {
            if (!list->isVisible())
                continue;
            QJsonObject entry;
            entry[QLatin1String(qt_contract::kName)] = list->objectName();
            entry[QStringLiteral("count")] = list->count();
            lists.append(entry);
        }
    }
    data[QStringLiteral("buttons")] = buttons;
    data[QStringLiteral("checks")] = checks;
    data[QStringLiteral("labels")] = labels;
    data[QStringLiteral("lists")] = lists;
    return data;
}

QJsonObject handleCommand(const QString& action, const QString& target, const QJsonObject& request) {
    QJsonObject response;
    if (action == QLatin1String("ping")) {
        response[QStringLiteral("ok")] = true;
        response[QStringLiteral("data")] = QJsonObject{{QLatin1String(qt_contract::kActive), true}};
        return response;
    }
    if (action == QLatin1String("snapshot")) {
        response[QStringLiteral("ok")] = true;
        response[QStringLiteral("data")] = snapshot();
        return response;
    }
    if (action == QLatin1String("show_tab")) {
        qtShowPanelTab(target);
        response[QStringLiteral("ok")] = true;
        return response;
    }
    if (action == QLatin1String("tabs")) {
        response[QStringLiteral("ok")] = true;
        response[QStringLiteral("data")] = tabsSnapshot();
        return response;
    }
    if (action == QLatin1String("click")) {
        QWidget* w = findTarget(target);
        auto* button = qobject_cast<QAbstractButton*>(w);
        if (!button) {
            response[QStringLiteral("ok")] = false;
            response[QStringLiteral("error")] = QStringLiteral("bouton introuvable: ") + target;
            return response;
        }
        QPointer<QAbstractButton> guard(button);
        QTimer::singleShot(0, button, [guard]() {
            if (guard && guard->isEnabled())
                guard->click();
        });
        response[QStringLiteral("ok")] = true;
        return response;
    }
    if (action == QLatin1String("check")) {
        auto* check = qobject_cast<QCheckBox*>(findTarget(target));
        if (!check) {
            response[QStringLiteral("ok")] = false;
            response[QStringLiteral("error")] = QStringLiteral("case introuvable: ") + target;
            return response;
        }
        check->setChecked(request.value(QStringLiteral("value")).toBool());
        response[QStringLiteral("ok")] = true;
        return response;
    }
    if (action == QLatin1String("select")) {
        auto* combo = qobject_cast<QComboBox*>(findTarget(target));
        if (!combo) {
            response[QStringLiteral("ok")] = false;
            response[QStringLiteral("error")] = QStringLiteral("liste deroulante introuvable: ") + target;
            return response;
        }
        const QVariant rawValue = request.value(QStringLiteral("value")).toVariant();
        const QString value = rawValue.toString();
        int index = combo->findData(rawValue);
        if (index < 0)
            index = combo->findData(value);
        if (index < 0)
            index = combo->findText(value);
        if (index < 0) {
            response[QStringLiteral("ok")] = false;
            response[QStringLiteral("error")] = QStringLiteral("valeur introuvable: ") + value;
            return response;
        }
        combo->setCurrentIndex(index);
        response[QStringLiteral("ok")] = true;
        return response;
    }
    if (action == QLatin1String("set_text")) {
        auto* edit = qobject_cast<QLineEdit*>(findTarget(target));
        if (!edit) {
            response[QStringLiteral("ok")] = false;
            response[QStringLiteral("error")] = QStringLiteral("champ introuvable: ") + target;
            return response;
        }
        edit->setText(request.value(QStringLiteral("value")).toString());
        response[QStringLiteral("ok")] = true;
        return response;
    }
    if (action == QLatin1String("select_row")) {
        auto* list = qobject_cast<QListWidget*>(findTarget(target));
        if (!list) {
            response[QStringLiteral("ok")] = false;
            response[QStringLiteral("error")] = QStringLiteral("liste introuvable: ") + target;
            return response;
        }
        const int row = request.value(QStringLiteral("row")).toInt(0);
        if (row < 0 || row >= list->count()) {
            response[QStringLiteral("ok")] = false;
            response[QStringLiteral("error")] = QStringLiteral("ligne invalide");
            return response;
        }
        list->setCurrentRow(row);
        response[QStringLiteral("ok")] = true;
        return response;
    }
    if (action == QLatin1String("screenshot")) {
        QWidget* window = QApplication::activeModalWidget();
        if (!window)
            window = qtFindMainWindow();
        if (!window) {
            response[QStringLiteral("ok")] = false;
            response[QStringLiteral("error")] = QStringLiteral("fenetre introuvable");
            return response;
        }
        const QString path = e2eDir() + QStringLiteral("/capture.png");
        if (!window->grab().save(path)) {
            response[QStringLiteral("ok")] = false;
            response[QStringLiteral("error")] = QStringLiteral("capture impossible");
            return response;
        }
        response[QStringLiteral("ok")] = true;
        response[QStringLiteral("data")] = QJsonObject{{QStringLiteral("path"), path}};
        return response;
    }
    if (action == QLatin1String("tree")) {
        const QString path = e2eDir() + QStringLiteral("/tree.txt");
        qtDumpTreeTo(path);
        response[QStringLiteral("ok")] = true;
        response[QStringLiteral("data")] = QJsonObject{{QStringLiteral("path"), path}};
        return response;
    }
    response[QStringLiteral("ok")] = false;
    response[QStringLiteral("error")] = QStringLiteral("action inconnue: ") + action;
    return response;
}

void writeResponse(const QJsonObject& response) {
    const QByteArray payload = QJsonDocument(response).toJson(QJsonDocument::Compact);
    const QString path = responsePath();
    QFile::remove(path);
    QFile file(path);
    if (file.open(QIODevice::WriteOnly | QIODevice::Truncate)) {
        file.write(payload);
        file.close();
    }
}

void pollRequest() {
    QFile file(requestPath());
    if (!file.exists())
        return;
    if (!file.open(QIODevice::ReadOnly))
        return;
    const QByteArray payload = file.readAll();
    file.close();
    QFile::remove(requestPath());
    QJsonParseError err{};
    const QJsonDocument doc = QJsonDocument::fromJson(payload, &err);
    QJsonObject response;
    if (err.error != QJsonParseError::NoError || !doc.isObject()) {
        response[QStringLiteral("ok")] = false;
        response[QStringLiteral("error")] = QStringLiteral("requete JSON invalide");
        writeResponse(response);
        return;
    }
    const QJsonObject request = doc.object();
    const QString id = request.value(QLatin1String(qt_contract::kId)).toString();
    response = handleCommand(request.value(QStringLiteral("action")).toString(),
                             request.value(QStringLiteral("target")).toString(), request);
    response[QLatin1String(qt_contract::kId)] = id;
    writeResponse(response);
}

} // namespace

void qtE2eStart() {
    if (!qtDebugMarker(QStringLiteral("test_e2e")))
        return;
    if (qtDataDir().isEmpty())
        return;
    QDir().mkpath(e2eDir());
    QFile::remove(requestPath());
    QFile::remove(responsePath());
    if (!g_timer) {
        g_timer = new QTimer(QCoreApplication::instance());
        g_timer->setInterval(80);
        QObject::connect(g_timer.data(), &QTimer::timeout, []() { pollRequest(); });
        g_timer->start();
        qtLog(QStringLiteral("pont E2E actif"));
    }
}

void qtE2eStop() {
    if (g_timer) {
        g_timer->stop();
        delete g_timer.data();
        g_timer.clear();
    }
}

void qtE2eForgetAfterAppDestroyed() {
    g_timer.clear();
}
