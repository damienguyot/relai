#include "qt_diagnostics.h"

#include <QAbstractButton>
#include <QApplication>
#include <QCoreApplication>
#include <QFile>
#include <QLabel>
#include <QLayout>
#include <QStackedWidget>
#include <QTextStream>
#include <QTimer>
#include <QWidget>

#include "qt_shared.h"

namespace {
bool g_shotTaken = false;
}

QString qtClassName(QObject* o) {
    if (!o || !o->metaObject())
        return QStringLiteral("?");
    return QString::fromLatin1(o->metaObject()->className());
}

QWidget* qtFindMainWindow() {
    for (QWidget* w : QApplication::topLevelWidgets()) {
        if (w && qtClassName(w) == QLatin1String("MainWindow"))
            return w;
    }
    return QApplication::activeWindow();
}

static void dumpWidget(QTextStream& out, QWidget* w, int depth) {
    if (!w)
        return;
    const QString indent(depth * 2, ' ');
    out << indent << qtClassName(w);
    if (!w->objectName().isEmpty())
        out << " #" << w->objectName();
    const QRect r = w->geometry();
    out << " geo=" << r.x() << "," << r.y() << " " << r.width() << "x" << r.height();
    out << " visible=" << (w->isVisible() ? 1 : 0);
    if (!w->windowTitle().isEmpty())
        out << " title=\"" << w->windowTitle() << "\"";
    if (auto* lbl = qobject_cast<QLabel*>(w)) {
        const QString t = lbl->text();
        if (!t.isEmpty())
            out << " text=\"" << QString(t).replace('\n', ' ').left(120) << "\"";
    } else if (auto* btn = qobject_cast<QAbstractButton*>(w)) {
        const QString t = btn->text();
        if (!t.isEmpty())
            out << " text=\"" << QString(t).replace('\n', ' ').left(80) << "\"";
    } else if (QLayout* lay = w->layout()) {
        out << " layout=" << qtClassName(lay) << " items=" << lay->count();
    }
    if (depth <= 2) {
        out << " bases=";
        const QMetaObject* sup = w->metaObject() ? w->metaObject()->superClass() : nullptr;
        bool first = true;
        int guard = 0;
        while (sup && guard++ < 8) {
            if (!first)
                out << ">";
            out << sup->className();
            first = false;
            sup = sup->superClass();
        }
    }
    out << "\n";
    for (QObject* c : w->children()) {
        if (c && c->isWidgetType())
            dumpWidget(out, static_cast<QWidget*>(c), depth + 1);
    }
}

void qtDumpTreeTo(const QString& path) {
    QFile f(path);
    if (!f.open(QIODevice::WriteOnly | QIODevice::Truncate))
        return;
    QTextStream ts(&f);
    ts.setCodec("UTF-8");
    ts << "Qt " << qVersion() << "\n";
    const QWidgetList tops = QApplication::topLevelWidgets();
    ts << "topLevelCount=" << tops.size() << "\n";
    for (QWidget* w : tops)
        dumpWidget(ts, w, 0);
    ts.flush();
    f.close();
}

void qtScheduleDiagnosticCaptures(QWidget* pane, QStackedWidget* stack) {
    QTimer::singleShot(1800, pane, [pane, stack]() {
        if (qtDataDir().isEmpty())
            return;
        const QString path = qtDataDir() + "/qt_pane.png";
        if (pane && pane->grab().save(path))
            qtLog(QStringLiteral("capture panneau: ") + path);
        if (stack && stack->count() > 1) {
            const int cur = stack->currentIndex();
            stack->setCurrentIndex(1);
            QCoreApplication::processEvents();
            if (stack->grab().save(qtDataDir() + "/qt_stream.png"))
                qtLog(QStringLiteral("capture flux: ") + qtDataDir() + "/qt_stream.png");
            stack->setCurrentIndex(cur);
        }
    });
    QTimer::singleShot(2200, pane, []() {
        if (g_shotTaken)
            return;
        g_shotTaken = true;
        if (QWidget* mainWin = qtFindMainWindow()) {
            if (!qtDataDir().isEmpty()) {
                const QString path = qtDataDir() + "/qt_main.png";
                if (mainWin->grab().save(path))
                    qtLog(QStringLiteral("capture fenetre: ") + path);
            }
        }
    });
}

void qtResetDiagnosticsAfterShutdown() {
    g_shotTaken = false;
}
